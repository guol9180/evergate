// Package relay 实现 OpenAI 兼容请求的上游转发：调度内核串联、SSE 零缓冲透传、
// 首 token 超时与重试预算（任务书 4.4 / 4.5⑥）。
package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"evergate/internal/affinity"
	"evergate/internal/breaker"
	"evergate/internal/config"
	"evergate/internal/httpproxy"
	"evergate/internal/httpx"
	"evergate/internal/metrics"
	"evergate/internal/pool"
	"evergate/internal/ratelimit"
	"evergate/internal/reqconfig"
	"evergate/internal/retry"
	"evergate/internal/router"
	"evergate/internal/settings"
	"evergate/internal/store"
	"evergate/internal/telemetry"
)

const (
	chatProtocol = "chat"

	// 请求体上限跟随各协议官方值，网关不再用更小的统一阈值提前拒绝合法请求。
	maxOpenAIRequestBody    int64 = 512 << 20
	maxAnthropicRequestBody int64 = 128 << 20
	maxGeminiRequestBody    int64 = 100 << 20
)

var (
	bearerCredentialPattern = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{8,}`)
	prefixedKeyPattern      = regexp.MustCompile(`\b(?:sk|eg)-[A-Za-z0-9._-]{8,}`)
	googleKeyPattern        = regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{20,}`)
)

// Options 是 relay 装配依赖。
type Options struct {
	DB        *gorm.DB
	Router    *router.Router
	Pool      *pool.Manager
	MasterKey string
	Defaults  config.Defaults
	Logger    *slog.Logger
	Now       func() time.Time
	LogWriter *LogWriter // 可为 nil（测试中不落日志）
	Settings  *settings.Manager
	Affinity  *affinity.Table   // 可为 nil：New 时创建默认进程内亲和表
	Metrics   *metrics.Registry // 可为 nil：New 时创建默认注册表
	Tracer    *telemetry.Tracer // 可为 nil：禁用链路导出
	// KeyLimiter 是上游 key 的 RPM 计数器；nil 时 New 创建默认实例。
	KeyLimiter *ratelimit.Limiter
	// Breaker 是渠道×模型熔断器；nil 时不做熔断剔除（测试与独立部署）。
	Breaker *breaker.Manager
	// OnAlert 接收运行事件（key_disabled / token_quota_low / token_quota_exhausted），nil 时不发。
	OnAlert func(event, summary string, details map[string]any)
	// Proxy 是出站代理注册表；nil 时不走代理（测试与独立部署）。
	Proxy *httpproxy.Registry
}

// Relay 转发器。零拷贝流式路径见 stream.go；本文件负责编排与重试。
type Relay struct {
	opt Options

	// cfgMu 保护低频配置快照；写操作由 InvalidateConfig 整体失效。
	cfgMu         sync.RWMutex
	channels      []*store.Channel
	channelsRead  bool
	fallbacks     []store.ModelFallback
	fallbackRead  bool
	aliases       aliasSnapshot
	keysByChannel map[int64][]*store.ChannelKey
	keysRead      bool

	// decryptor 复用 master key 派生的 AES-GCM；自变量为 master key 本身，启动后不变。
	decryptor *store.Decryptor

	// directTransports 缓存无代理注册表时的直连连接池，按连接超时分桶复用。
	transportMu      sync.Mutex
	directTransports map[time.Duration]*http.Transport

	// keyStats 异步合并 key 成功 / 失败统计，避免首 token 路径同步写库。
	keyStats *keyStatsWriter
}

// New 创建 Relay。
func New(opt Options) *Relay {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.Logger == nil {
		opt.Logger = slog.Default()
	}
	if opt.Affinity == nil {
		opt.Affinity = affinity.New(0, 0, opt.Now)
	}
	if opt.Metrics == nil {
		opt.Metrics = metrics.New()
	}
	if opt.Tracer == nil {
		opt.Tracer = telemetry.New(telemetry.Config{}, opt.Logger)
	}
	if opt.KeyLimiter == nil {
		opt.KeyLimiter = ratelimit.New(opt.Now)
	}
	if opt.Breaker == nil {
		opt.Breaker = breaker.NewManager(
			breaker.DefaultFailThreshold, breaker.DefaultBaseCooldown, breaker.DefaultMaxCooldown, opt.Now,
		)
	}
	rel := &Relay{
		opt: opt, directTransports: make(map[time.Duration]*http.Transport),
		decryptor: store.NewDecryptor(opt.MasterKey),
	}
	if opt.DB != nil {
		rel.keyStats = newKeyStatsWriter(opt.DB, opt.Logger, opt.Now)
	}
	return rel
}

// FlushKeyStats 立即把待落库的 key 统计写盘（测试与停机编排使用）。
func (r *Relay) FlushKeyStats() {
	if r.keyStats != nil {
		r.keyStats.Flush()
	}
}

// Close 停止 key 统计的异步刷盘；应在进程退出前调用一次。
func (r *Relay) Close() {
	if r.keyStats != nil {
		r.keyStats.Close()
	}
}

// attemptOutcome 单次尝试的结果，决定下一步走向。
type attemptOutcome int

const (
	outcomeDone        attemptOutcome = iota // 已向客户端写完响应（成功/透传/流结束）
	outcomeNextKey                           // 换下一个 key（同渠道）
	outcomeNextChannel                       // 换下一候选渠道
	// outcomeNextBridge 原生 Responses 上游明确拒绝某个 input item：同渠道改用 Chat 桥接重试。
	outcomeNextBridge
)

// ctxAffinitySession 仅保存规范化后的会话 ID 供请求结束统一更新亲和表；
// 不进入请求日志或下游响应。
const ctxAffinitySession = "evergate.affinity_session"

// ctxConfigSummary 保存脱敏后的请求级覆盖摘要，仅用于请求日志落库。
const ctxConfigSummary = "evergate.config_summary"

// ctxQuotaRemaining 保存请求开始时的令牌剩余额度快照，仅用于预算降级判定。
const ctxQuotaRemaining = "evergate.quota_remaining"

// hitRecord 记录实际命中的渠道/key 与首个 token 延迟（供请求日志）。
type hitRecord struct {
	channelID        int64
	channelName      string
	keyID            int64
	upstreamModel    string
	firstTokenMS     int64
	promptTokens     int64
	completionTokens int64
	totalTokens      int64
	cachedTokens     int64
	cacheWriteTokens int64
	reasoningTokens  int64
	usageSeen        bool
}

// billableTokens 命中记录 → 可计费用量（输入侧含缓存读写），供令牌额度扣减。
func (h *hitRecord) billableTokens() (input, output int64) {
	return h.promptTokens, h.completionTokens
}

// HandleChatCompletions 处理 POST /v1/chat/completions（含 stream:true SSE）。
// 无论成败，结束统一异步落一条请求日志（含重试轨迹）。
func (r *Relay) HandleChatCompletions(c *gin.Context) {
	start := r.opt.Now()
	hit := &hitRecord{}
	req := r.beginRequest(c, chatProtocol)
	defer req.end()
	trace, status, errType, errMsg := r.dispatch(c, hit)
	r.finishRequest(c, start, hit, trace, status, errType, errMsg)
	req.setResult(trace, status, errType, errMsg)
}

// requestSpan 统一维护请求级并发 gauge 与链路 span，避免各入口重复实现。
type requestSpan struct {
	relay   *Relay
	c       *gin.Context
	span    *telemetry.Span
	proto   string
	trace   []store.RetryAttempt
	status  int
	errType string
	errMsg  string
}

func (r *Relay) beginRequest(c *gin.Context, protocol string) *requestSpan {
	r.opt.Metrics.ActiveRequests.Add(1)
	c.Set("evergate.protocol", protocol)
	ctx, span := telemetry.StartSpan(c.Request.Context(), r.opt.Tracer, "relay.request", telemetry.KindInternal)
	c.Request = c.Request.WithContext(ctx)
	return &requestSpan{relay: r, c: c, span: span, proto: protocol}
}

func (rs *requestSpan) setResult(trace []store.RetryAttempt, status int, errType, errMsg string) {
	rs.trace, rs.status, rs.errType, rs.errMsg = trace, status, errType, errMsg
}

// end 在 handler 退出时（含 panic 路径）归还并发计数并结束 span。
func (rs *requestSpan) end() {
	rs.relay.opt.Metrics.ActiveRequests.Add(-1)
	if rs.span == nil {
		return
	}
	model, _ := rs.c.Get("evergate.model")
	if name, ok := model.(string); ok && name != "" {
		rs.span.SetAttr(telemetry.String("gen_ai.request.model", name))
	}
	rs.span.SetAttr(telemetry.String("evergate.protocol", rs.proto))
	rs.span.SetAttr(telemetry.Int("evergate.attempts", int64(len(rs.trace))))
	if rs.status != 0 {
		rs.span.SetAttr(telemetry.Int("http.response.status_code", int64(rs.status)))
	}
	var spanErr error
	if rs.errType != "" {
		spanErr = fmt.Errorf("%s: %s", rs.errType, rs.errMsg)
	} else if rs.status >= http.StatusBadRequest {
		spanErr = fmt.Errorf("http %d", rs.status)
	}
	rs.span.End(spanErr)
}

// dispatch 执行完整编排，返回（重试轨迹, 最终状态码, 错误类型, 错误消息）。
func (r *Relay) dispatch(c *gin.Context, hit *hitRecord) ([]store.RetryAttempt, int, string, string) {
	body, err := readRelayRequestBody(c)
	if err != nil {
		status, errType, message := requestBodyReadError(err)
		writeOpenAIError(c, status, errType, errType, message)
		return nil, status, errType, message
	}
	model, stream, ok := parseChatRequest(body)
	if !ok {
		const msg = "request body must be a JSON object with a model field"
		writeOpenAIError(c, http.StatusBadRequest, "invalid_request_error", "invalid_request_error", msg)
		return nil, http.StatusBadRequest, "invalid_request_error", msg
	}
	if isMessagesCountTokens(c) || isGeminiCountTokens(c) {
		stream = false
	}
	c.Set("evergate.model", model)
	c.Set("evergate.stream", stream)
	c.Set(ctxBodyRewriter, newBodyRewriter(body))
	if status, errType, errMsg, ok := r.enforceTokenGovernance(c, model); !ok {
		errKind := "invalid_request_error"
		if errType == "quota_exceeded" {
			errKind = "insufficient_quota"
		}
		writeOpenAIError(c, status, errKind, errType, errMsg)
		return nil, status, errType, errMsg
	}

	// 请求级覆盖：鉴权与令牌治理之后才解析，任何覆盖都不能绕过权限约束。
	override, cfgErr := reqconfig.Parse(c.GetHeader("X-EverGate-Config"))
	if cfgErr != nil {
		msg := cfgErr.Error()
		writeOpenAIError(c, http.StatusBadRequest, "invalid_request_error", "invalid_request_config", msg)
		return nil, http.StatusBadRequest, "invalid_request_config", msg
	}
	if summary := override.Summary(); summary != "" {
		c.Set(ctxConfigSummary, summary)
	}

	return r.dispatchWithFallbacks(c, hit, body, model, stream, override)
}

// promoteSticky 把粘性渠道提到候选列表最前，但只在最高优先级组内生效：
// 调度层级由 Candidate.Priority 决定（渠道路由 = 渠道优先级，别名路由 = 绑定优先级），
// 亲和不能把流量长期钉到低优先级备用层——否则别名里高绑定优先级恢复后仍会被跳过。
// 粘性渠道不在候选列表（删除/停用/不支持该模型）时原样返回。
func promoteSticky(candidates []router.Candidate, entry affinity.Entry) []router.Candidate {
	if entry.ChannelID == 0 || len(candidates) < 2 {
		return candidates
	}
	minPriority := candidates[0].Priority
	for _, cand := range candidates[1:] {
		if cand.Priority < minPriority {
			minPriority = cand.Priority
		}
	}
	for i, cand := range candidates {
		if cand.Channel.ID != entry.ChannelID {
			continue
		}
		if i == 0 || cand.Priority != minPriority {
			return candidates
		}
		out := make([]router.Candidate, 0, len(candidates))
		out = append(out, cand)
		out = append(out, candidates[:i]...)
		out = append(out, candidates[i+1:]...)
		return out
	}
	return candidates
}

// filterChannels 按请求级渠道白名单过滤候选，并校验每个 id 存在、启用、支持当前模型与协议。
// 任何不合法 id 都返回带 channels[i] 路径的错误，避免静默缩小候选导致难以排查。
func filterChannels(channels []*store.Channel, model string, protocols []string, ids []int64) ([]*store.Channel, error) {
	byID := make(map[int64]*store.Channel, len(channels))
	for _, ch := range channels {
		byID[ch.ID] = ch
	}
	out := make([]*store.Channel, 0, len(ids))
	for i, id := range ids {
		ch, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("channels[%d]: channel %d does not exist or is disabled", i, id)
		}
		if !router.SupportsModel(ch, model) {
			return nil, fmt.Errorf("channels[%d]: channel %d does not support model %q", i, id, model)
		}
		if !router.SupportsAnyProtocol(ch, protocols) {
			return nil, fmt.Errorf("channels[%d]: channel %d does not serve protocol %q", i, id, protocols[0])
		}
		out = append(out, ch)
	}
	return out, nil
}

// modelCatalog 返回对外模型目录：启用别名 ∪ 启用渠道模型，去重；别名在前。
// 只列出能经 protocols 之一路由的模型：Anthropic / Gemini 形态的目录不得混入只有 Chat 绑定的模型。
// 令牌白名单按名字精确匹配：写别名名按别名授权、写旧模型名按旧逻辑。
func (r *Relay) modelCatalog(c *gin.Context, protocols ...string) ([]string, bool) {
	channels, err := r.enabledChannels()
	if err != nil {
		r.logInternalError("load model catalog failed", err)
		writeOpenAIError(c, http.StatusInternalServerError, "server_error", "channels_unavailable", "failed to load enabled channels")
		return nil, false
	}
	aliases, err := r.aliasCatalog(protocols, channels)
	if err != nil {
		r.logInternalError("load model aliases failed", err)
		writeOpenAIError(c, http.StatusInternalServerError, "server_error", "channels_unavailable", "failed to load model aliases")
		return nil, false
	}
	models := router.PublicModelCatalog(channels, protocols...)
	seen := make(map[string]bool, len(aliases)+len(models))
	merged := make([]string, 0, len(aliases)+len(models))
	for _, name := range aliases {
		if !seen[name] {
			seen[name] = true
			merged = append(merged, name)
		}
	}
	for _, name := range models {
		if !seen[name] {
			seen[name] = true
			merged = append(merged, name)
		}
	}
	token := tokenSnapshotFromContext(c)
	if token == nil || len(token.AllowedModels) == 0 {
		return merged, true
	}
	allowed := make(map[string]bool, len(token.AllowedModels))
	for _, model := range token.AllowedModels {
		allowed[model] = true
	}
	filtered := make([]string, 0, len(merged))
	for _, model := range merged {
		if allowed[model] {
			filtered = append(filtered, model)
		}
	}
	return filtered, true
}

// HandleModels 处理 GET /v1/models：启用渠道模型去重排序，按令牌允许模型过滤；
// 携带 anthropic-version 时只列 Messages 原生渠道可路由的模型并返回 Anthropic 结构，其余按 OpenAI 结构（Chat + Responses 可达）返回。
func (r *Relay) HandleModels(c *gin.Context) {
	if c.GetHeader("anthropic-version") != "" {
		models, ok := r.modelCatalog(c, store.ProtocolAnthropic)
		if !ok {
			return
		}
		r.writeAnthropicModels(c, models)
		return
	}
	models, ok := r.modelCatalog(c, store.ProtocolChat, store.ProtocolResponses)
	if !ok {
		return
	}
	data := make([]gin.H, 0, len(models))
	for _, m := range models {
		data = append(data, gin.H{"id": m, "object": "model", "created": 0, "owned_by": "evergate"})
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": data})
}

func (r *Relay) writeAnthropicModels(c *gin.Context, models []string) {
	// 网关不记录模型创建时间，用固定 epoch 占位，避免编造日期
	data := make([]gin.H, 0, len(models))
	for _, m := range models {
		data = append(data, gin.H{"type": "model", "id": m, "display_name": m, "created_at": "1970-01-01T00:00:00Z"})
	}
	payload := gin.H{"data": data, "has_more": false}
	if len(models) > 0 {
		payload["first_id"], payload["last_id"] = models[0], models[len(models)-1]
	}
	c.JSON(http.StatusOK, payload)
}

// HandleGeminiModels 处理 GET /v1beta/models：Gemini 风格模型列表，名称为 models/<对外模型>；只列 Gemini 原生渠道可路由的模型。
func (r *Relay) HandleGeminiModels(c *gin.Context) {
	models, ok := r.modelCatalog(c, store.ProtocolGemini)
	if !ok {
		return
	}
	out := make([]gin.H, 0, len(models))
	for _, m := range models {
		out = append(out, gin.H{
			"name": "models/" + m, "baseModelId": m, "version": "001", "displayName": m,
			"supportedGenerationMethods": []string{"generateContent", "streamGenerateContent"},
		})
	}
	c.JSON(http.StatusOK, gin.H{"models": out})
}

// finishRequest 统一处理额度结算与请求日志，Chat/Responses 两条入口不得各自分叉。
func (r *Relay) finishRequest(c *gin.Context, start time.Time, hit *hitRecord, trace []store.RetryAttempt, status int, errType, errMsg string) {
	r.updateAffinity(c, hit, status, errType)
	r.recordRequestMetrics(c, status, errType)
	if status >= http.StatusOK && status < http.StatusBadRequest && errType == "" && !isMessagesCountTokens(c) && !isGeminiCountTokens(c) {
		usageErrType, usageErrMsg := r.settleTokenUsage(c, hit)
		if usageErrType != "" {
			errType, errMsg = usageErrType, usageErrMsg
		}
	}
	if r.opt.LogWriter == nil {
		return
	}
	tokenID, tokenName := tokenFromContext(c)
	total := r.opt.Now().Sub(start)
	r.opt.LogWriter.Submit(&store.RequestLog{
		TokenID: tokenID, TokenName: tokenName,
		Source:    requestSource(c),
		ChannelID: hit.channelID, ChannelName: hit.channelName, KeyID: hit.keyID,
		Model: firstNonEmpty(hitLoggedModel(c), ""), UpstreamModel: hit.upstreamModel,
		OriginalModel: originalLoggedModel(c),
		Stream:        isStreamRequest(c),
		StatusCode:    status, ErrorType: errType, ErrorMessage: errMsg,
		RetryTrace:   trace,
		FirstTokenMS: hit.firstTokenMS, TotalMS: total.Milliseconds(),
		PromptTokens: hit.promptTokens, CompletionTokens: hit.completionTokens,
		TotalTokens: hit.totalTokens, CachedTokens: hit.cachedTokens, CacheWriteTokens: hit.cacheWriteTokens,
		ReasoningTokens: hit.reasoningTokens,
		IP:              c.ClientIP(), UserAgent: c.Request.UserAgent(),
		ConfigOverride: configSummaryFromContext(c),
	})
}

// recordRequestMetrics 记录入口请求数与终态错误数；错误类型限制基数。
func (r *Relay) recordRequestMetrics(c *gin.Context, status int, errType string) {
	if r.opt.Metrics == nil {
		return
	}
	r.opt.Metrics.Requests.Inc(protocolLabel(c), strconv.Itoa(status))
	switch {
	case errType != "":
		r.opt.Metrics.RequestErrors.Inc(r.opt.Metrics.LowCardinality("error_type", errType))
	case status >= http.StatusBadRequest:
		r.opt.Metrics.RequestErrors.Inc("http_error")
	}
}

// protocolLabel 返回入口协议标签：chat / responses / playground（固定低基数）。
func protocolLabel(c *gin.Context) string {
	if value, ok := c.Get(ctxPlayground); ok {
		if enabled, _ := value.(bool); enabled {
			return "playground"
		}
	}
	if value, ok := c.Get("evergate.protocol"); ok {
		if protocol, _ := value.(string); protocol == responsesProtocol {
			return "responses"
		} else if protocol == messagesProtocol {
			return "messages"
		} else if protocol == geminiProtocol {
			return "gemini"
		}
	}
	return "chat"
}

// requestSource 标记请求来源；Playground 请求没有下游令牌，用于日志区分。
// headerSource：管理台「验证此令牌」由浏览器直接打下游入口，用该头把日志标成 token_verify。
// 只认这一个字面量，其它值忽略；playground 仍只由管理台内部标记，下游无法伪造。
const headerSource = "X-EverGate-Source"

func requestSource(c *gin.Context) string {
	if value, ok := c.Get(ctxPlayground); ok {
		if enabled, _ := value.(bool); enabled {
			return "playground"
		}
	}
	if c.GetHeader(headerSource) == "token_verify" {
		return "token_verify"
	}
	return ""
}

// configSummaryFromContext 返回已脱敏且有界的覆盖摘要；原始 header 永不落库。
func configSummaryFromContext(c *gin.Context) string {
	value, ok := c.Get(ctxConfigSummary)
	if !ok {
		return ""
	}
	summary, _ := value.(string)
	if len(summary) > reqconfig.MaxSummaryBytes {
		return httpx.TruncateRunes(summary, reqconfig.MaxSummaryBytes)
	}
	return summary
}

// updateAffinity 在请求终态统一更新亲和表：仅 2xx 成功写入/刷新，
// 失败（含全部渠道耗尽）删除旧记录，下次请求重新按普通调度选择。
func (r *Relay) updateAffinity(c *gin.Context, hit *hitRecord, status int, errType string) {
	value, ok := c.Get(ctxAffinitySession)
	if !ok {
		return // 未携带合法 session 或治理阶段已拒绝：不读写亲和
	}
	session, _ := value.(string)
	tokenID, _ := tokenFromContext(c)
	model, _ := c.Get("evergate.model")
	modelName, _ := model.(string)
	if session == "" || tokenID == 0 || modelName == "" {
		return
	}
	if status >= http.StatusOK && status < http.StatusMultipleChoices && errType == "" && hit.channelID != 0 {
		r.opt.Affinity.Remember(tokenID, modelName, session, hit.channelID, hit.keyID)
		return
	}
	if status >= http.StatusBadRequest {
		r.opt.Affinity.Forget(tokenID, modelName, session)
	}
}

// enforceTokenGovernance 在调用上游前执行模型白名单与额度预检。
// TokenAuth 已负责身份、停用、过期与 IP 白名单；这里需要请求体中的 model。
// 额度预检只看鉴权快照，不逐请求回查 used_quota：并发下快照可能略旧，
// 真正的上限由 settleTokenUsage 的条件 UPDATE 兜底（越过额度的那次不扣费）。
func (r *Relay) enforceTokenGovernance(c *gin.Context, model string) (int, string, string, bool) {
	token := tokenSnapshotFromContext(c)
	if token == nil {
		return 0, "", "", true
	}
	if len(token.AllowedModels) > 0 && !modelAllowed(model, token.AllowedModels) {
		return http.StatusForbidden, "model_not_allowed", "model is not allowed for this token", false
	}
	if token.Quota > 0 {
		remaining := token.Quota - token.UsedQuota
		c.Set(ctxQuotaRemaining, remaining)
		if remaining <= 0 {
			return http.StatusTooManyRequests, "quota_exceeded", "token quota exceeded", false
		}
	}
	return 0, "", "", true
}

func modelAllowed(model string, allowed []string) bool {
	for _, item := range allowed {
		if strings.TrimSpace(item) == model {
			return true
		}
	}
	return false
}

// settleTokenUsage 仅在客户端收到 2xx 且上游提供正数 usage 后扣减额度。
// 扣减使用条件 UPDATE 保证并发下 used_quota 不会越过 quota；
// 客户端断开、上游失败或 usage 缺失均不扣，并把原因带回请求日志。
func (r *Relay) settleTokenUsage(c *gin.Context, hit *hitRecord) (string, string) {
	token := tokenSnapshotFromContext(c)
	if token == nil || hit == nil {
		return "", ""
	}
	if err := c.Request.Context().Err(); err != nil {
		return "client_disconnected_no_usage_charge", "client disconnected before settlement; quota not charged"
	}
	// 额度按输入 + 输出 token 计，输入侧含缓存读写。
	input, output := hit.billableTokens()
	charged := input + output
	if charged <= 0 {
		if !hit.usageSeen {
			return "usage_missing", "upstream success response did not include usage; quota not charged"
		}
		return "usage_zero", "upstream usage input+output tokens is zero; quota not charged"
	}
	result := r.opt.DB.Model(&store.Token{}).
		Where("id = ? AND (quota = 0 OR used_quota + ? <= quota)", token.ID, charged).
		UpdateColumn("used_quota", gorm.Expr("used_quota + ?", charged))
	if result.Error != nil {
		return "quota_update_failed", "update token quota failed: " + result.Error.Error()
	}
	if result.RowsAffected == 0 {
		return "quota_exceeded", "successful response usage exceeded remaining token quota; quota not charged"
	}
	if r.opt.OnAlert != nil && token.Quota > 0 {
		remaining := quotaRemainingFromContext(c) - charged
		switch {
		case remaining <= 0:
			r.opt.OnAlert("token_quota_exhausted", token.Name, map[string]any{
				"token": token.Name, "quota": token.Quota,
			})
		case remaining*5 <= token.Quota:
			r.opt.OnAlert("token_quota_low", token.Name, map[string]any{
				"token": token.Name, "remaining": remaining, "quota": token.Quota,
			})
		}
	}
	return "", ""
}

// attemptOne 执行一次上游尝试并分类处置。
func (r *Relay) attemptOne(c *gin.Context, cand router.Candidate, key *store.ChannelKey, body []byte, model string, stream bool, trace *[]store.RetryAttempt, hit *hitRecord, timeoutOverride *reqconfig.Timeouts) (out attemptOutcome) {
	ch := cand.Channel
	nativeResponses := isResponsesRequest(c) && isResponsesNative(c)
	nativeMessages := isMessagesRequest(c) && isMessagesNative(c)
	nativeGemini := isGeminiRequest(c) && isGeminiNative(c)
	connect, firstToken, overall := resolveTimeouts(ch, r.currentDefaults())
	connect, firstToken, overall = applyTimeoutOverride(connect, firstToken, overall, timeoutOverride)
	spanCtx, span := telemetry.StartSpan(c.Request.Context(), r.opt.Tracer, "relay.attempt", telemetry.KindClient,
		telemetry.String("evergate.channel_id", strconv.FormatInt(ch.ID, 10)),
		telemetry.String("gen_ai.request.model", cand.UpstreamModel),
	)
	traceLen := len(*trace)
	defer func() {
		result := "success"
		var spanErr error
		if len(*trace) > traceLen {
			last := (*trace)[len(*trace)-1]
			if last.ErrorType != "" {
				result = last.ErrorType
				spanErr = errors.New(last.ErrorType)
			}
		}
		span.SetAttr(telemetry.String("evergate.result", result))
		span.SetAttr(telemetry.String("evergate.outcome", outcomeName(out)))
		span.End(spanErr)
	}()
	appendTrace := func(status int, errType, errMsg string, attemptStart time.Time) {
		*trace = append(*trace, store.RetryAttempt{
			ChannelID: ch.ID, ChannelName: ch.Name, KeyID: key.ID,
			Attempt: len(*trace) + 1, ErrorType: errType, ErrorMessage: errMsg,
			StatusCode: status,
			ElapsedMS:  r.opt.Now().Sub(attemptStart).Milliseconds(),
		})
		r.metricAttempt(ch.ID, cand.UpstreamModel, errType)
	}

	plainKey, err := r.decryptor.Decrypt(key.KeyCipher)
	if err != nil {
		r.reportAttemptFailure(cand, key.ID, retry.Classification{Kind: retry.KindAuth}, "上游 key 解密失败（master_key 不匹配或数据损坏）")
		start := r.opt.Now()
		appendTrace(0, "decrypt", "上游 key 解密失败（master_key 不匹配或数据损坏）", start)
		return outcomeNextKey
	}

	upBody := body
	if !nativeGemini {
		var err error
		upBody, err = bodyRewriterFromContext(c).rewrite(body, cand.UpstreamModel, stream && !nativeMessages && !nativeResponses)
		if err != nil {
			start := r.opt.Now()
			appendTrace(0, "internal", "重构上游请求体失败: "+err.Error(), start)
			return outcomeNextKey
		}
	}
	if stream && !nativeGemini && !nativeMessages && !nativeResponses {
		upBody = applyKtorZAIThinkingPolicy(c.Request.UserAgent(), ch.BaseURL, stream, upBody)
	}

	ctx, cancel := context.WithTimeout(spanCtx, overall)
	defer cancel()

	var url string
	messagesPath := messagesUpstreamPath(ch)
	if nativeGemini || isGeminiCountTokens(c) {
		url = geminiRequestURL(ch.BaseURL, cand.UpstreamModel, geminiMethod(c))
	} else {
		base := strings.TrimSuffix(ch.BaseURL, "/")
		upstreamPath := "/chat/completions"
		switch {
		case isMessagesRequest(c) && isMessagesCountTokens(c):
			base = messagesBaseURL(ch)
			upstreamPath = messagesPath + "/count_tokens"
		case nativeMessages:
			base = messagesBaseURL(ch)
			upstreamPath = messagesPath
		case nativeResponses:
			base = responsesBaseURL(ch)
			upstreamPath = "/responses"
		}
		url = base + upstreamPath
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(upBody))
	if err != nil {
		start := r.opt.Now()
		appendTrace(0, "internal", err.Error(), start)
		return outcomeNextKey
	}
	recordUpstreamRequest(c, http.MethodPost, url, upBody)
	req.Header.Set("Content-Type", "application/json")
	if nativeGemini || isGeminiCountTokens(c) {
		req.Header.Set("x-goog-api-key", plainKey)
	} else if nativeMessages || isMessagesCountTokens(c) {
		req.Header.Set("x-api-key", plainKey)
		// 自定义 Messages 路径意味着第三方兼容端点（如 Command Code），它们按 OpenAI 习惯认 Bearer，两种头都发。
		// Anthropic 官方路径维持只发 x-api-key，不额外带 Authorization。
		if messagesNeedsBearer(ch) {
			req.Header.Set("Authorization", "Bearer "+plainKey)
		}
		version := strings.TrimSpace(c.GetHeader("anthropic-version"))
		if version == "" {
			version = defaultAnthropicVersion
		}
		req.Header.Set("anthropic-version", version)
		if beta := strings.TrimSpace(c.GetHeader("anthropic-beta")); beta != "" {
			req.Header.Set("anthropic-beta", beta)
		}
	} else {
		req.Header.Set("Authorization", "Bearer "+plainKey)
	}
	if stream {
		req.Header.Set("Accept", "text/event-stream")
	}
	if session := openCodeSessionForAttempt(c, ch.BaseURL); session != "" {
		req.Header.Set(openCodeSessionHeader, session)
	}

	client := &http.Client{Transport: r.transport(connect), CheckRedirect: noRedirect}
	start := r.opt.Now()
	resp, err := client.Do(req)
	if err != nil {
		// 网络/连接/超时类错误：瞬时故障——本请求内跳渠道（不浪费同渠道第二把 key），
		// 只累计渠道×模型熔断，不惩罚 key。
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = errors.New("overall timeout")
		}
		r.reportAttemptFailure(cand, key.ID, retry.Classification{Kind: retry.KindTransient}, err.Error())
		appendTrace(0, string(retry.KindTransient), err.Error(), start)
		return outcomeNextChannel
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		if stream {
			if nativeGemini {
				return r.streamNativeGeminiResponse(c, resp, key, cand, firstToken, cancel, trace, hit, start)
			}
			if nativeMessages {
				return r.streamNativeMessagesResponse(c, resp, key, cand, firstToken, cancel, trace, hit, start)
			}
			if nativeResponses {
				return r.streamNativeResponsesResponse(c, resp, key, cand, firstToken, cancel, trace, hit, start)
			}
			return r.streamResponse(c, resp, key, cand, firstToken, cancel, trace, hit, start)
		}
		// 非流式：响应到达即首 token，在窗口内读完整体
		data, rerr := readAllWithFirstTokenTimeout(resp.Body, ctx, cancel, firstToken)
		if rerr != nil {
			cls := retry.Classify(retry.Result{Err: rerr})
			r.reportAttemptFailure(cand, key.ID, cls, rerr.Error())
			appendTrace(0, string(cls.Kind), rerr.Error(), start)
			return outcomeNextChannel
		}
		r.reportAttemptSuccess(cand, key.ID)
		appendTrace(http.StatusOK, "", "", start)
		r.recordHit(c, hit, ch, key, cand.UpstreamModel, r.opt.Now().Sub(start))
		if nativeGemini {
			parseGeminiUsage(data, hit)
		} else {
			parseUsage(data, hit)
		}
		ct := resp.Header.Get("Content-Type")
		if ct == "" {
			ct = "application/json"
		}
		if isResponsesRequest(c) && !nativeResponses {
			converted, cerr := convertChatCompletionToResponses(data, model, r.opt.Now(), responsesToolIdentities(c))
			if cerr != nil {
				appendTrace(0, "internal", "转换 Responses 响应失败: "+cerr.Error(), start)
				r.logInternalError("convert chat completion to responses response failed", cerr)
				writeOpenAIError(c, http.StatusBadGateway, "server_error", "responses_conversion_failed",
					"failed to convert upstream response to the Responses format")
				return outcomeDone
			}
			data = converted
			ct = "application/json"
		}
		c.Data(http.StatusOK, ct, data)
		return outcomeDone
	}

	// 非 200：读错误体分类
	errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	cls := retry.Classify(retry.Result{
		StatusCode:  resp.StatusCode,
		RetryAfter:  retry.ParseRetryAfter(resp.Header.Get("Retry-After"), r.opt.Now()),
		BodySnippet: string(errBody),
	})
	switch cls.Kind {
	case retry.KindRateLimited, retry.KindAuth:
		msg := upstreamErrorMessage(resp.StatusCode, errBody, plainKey)
		r.reportAttemptFailure(cand, key.ID, cls, msg)
		appendTrace(resp.StatusCode, string(cls.Kind), msg, start)
		return outcomeNextKey
	case retry.KindTransient, retry.KindModelUnavailable:
		// 服务器故障 / 渠道缺模型：只累计渠道×模型熔断，不惩罚 key
		msg := upstreamErrorMessage(resp.StatusCode, errBody, plainKey)
		r.reportAttemptFailure(cand, key.ID, cls, msg)
		appendTrace(resp.StatusCode, string(cls.Kind), msg, start)
		return outcomeNextChannel
	default:
		// 不可重试 / 内容策略：直接透传给客户端
		msg := upstreamErrorMessage(resp.StatusCode, errBody, plainKey)
		// 原生 Responses 上游只实现了部分 input item 类型时，会显式返回 unsupported_input_item。
		// 这不是客户端请求错误：同渠道改用 Chat 桥接重试，桥接会丢弃/转换上游不支持的项。
		if nativeResponses && resp.StatusCode == http.StatusBadRequest && isUnsupportedResponsesInput(errBody) &&
			!responsesNeedsNativeBridge(responsesOriginalBody(c)) {
			r.reportAttemptFailure(cand, key.ID, cls, msg)
			appendTrace(resp.StatusCode, "responses_bridge_fallback",
				"native Responses rejected input item; retrying through Chat bridge: "+msg, start)
			c.Set(responsesForceBridgeKey, true)
			return outcomeNextBridge
		}
		r.reportAttemptFailure(cand, key.ID, cls, msg)
		appendTrace(resp.StatusCode, string(cls.Kind), msg, start)
		if isGeminiRequest(c) {
			writeGeminiUpstreamError(c, resp.StatusCode, errBody, plainKey)
			return outcomeDone
		}
		if isMessagesRequest(c) {
			writeMessagesUpstreamError(c, resp.StatusCode, errBody, plainKey)
			return outcomeDone
		}
		ct := resp.Header.Get("Content-Type")
		if ct == "" {
			ct = "application/json"
		}
		// 上游重定向原样透传：不跟随，避免跨域重定向时把 x-api-key 等自定义头带到别处
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			if location := resp.Header.Get("Location"); location != "" {
				c.Header("Location", location)
			}
		}
		c.Data(resp.StatusCode, ct, sanitizeUpstreamBody(errBody, plainKey))
		return outcomeDone
	}
}

// noRedirect 让 http.Client 把 3xx 当普通响应交回：Go 跟随重定向时只剥离 Authorization，
// 不会剥离 x-api-key / x-goog-api-key 这类自定义凭据头。
func noRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func readRelayRequestBody(c *gin.Context) ([]byte, error) {
	limit := relayRequestBodyLimit(c)
	if c.Request.ContentLength > limit {
		return nil, &http.MaxBytesError{Limit: limit}
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	return io.ReadAll(c.Request.Body)
}

func relayRequestBodyLimit(c *gin.Context) int64 {
	switch c.GetString("evergate.protocol") {
	case messagesProtocol:
		return maxAnthropicRequestBody
	case geminiProtocol:
		return maxGeminiRequestBody
	default:
		return maxOpenAIRequestBody
	}
}

func requestBodyReadError(err error) (int, string, string) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return http.StatusRequestEntityTooLarge, "request_too_large",
			fmt.Sprintf("request body exceeds the %d byte limit", maxErr.Limit)
	}
	return http.StatusBadRequest, "invalid_request_error", "failed to read request body"
}

func redactCredentials(text, secret string) string {
	if secret != "" {
		text = strings.ReplaceAll(text, secret, "***")
	}
	text = bearerCredentialPattern.ReplaceAllString(text, "Bearer ***")
	text = prefixedKeyPattern.ReplaceAllString(text, "***")
	return googleKeyPattern.ReplaceAllString(text, "***")
}

func sanitizeUpstreamBody(body []byte, secret string) []byte {
	return []byte(redactCredentials(string(body), secret))
}

func upstreamErrorMessage(status int, body []byte, secret string) string {
	msg := strings.TrimSpace(redactCredentials(string(body), secret))
	if msg == "" {
		msg = fmt.Sprintf("http %d (empty error body)", status)
	}
	if len(msg) > 200 {
		msg = httpx.TruncateRunes(msg, 200)
	}
	return msg
}

func (r *Relay) currentDefaults() config.Defaults {
	if r.opt.Settings != nil {
		return r.opt.Settings.Snapshot().ConfigDefaults()
	}
	return r.opt.Defaults
}

// reportAttemptSuccess 同步驱动 key 与渠道×模型状态机，并持久化请求级成功统计。
func (r *Relay) reportAttemptSuccess(cand router.Candidate, keyID int64) {
	r.opt.Pool.ReportSuccess(keyID)
	r.opt.Breaker.ReportSuccess(cand.Channel.ID, cand.UpstreamModel)
	r.persistKeyAttempt(keyID, true, "")
}

// metricAttempt 记录一次上游尝试结果；渠道/模型标签经基数上限保护。
func (r *Relay) metricAttempt(channelID int64, upstreamModel, errType string) {
	if r.opt.Metrics == nil {
		return
	}
	result := errType
	if result == "" {
		result = "success"
	}
	r.opt.Metrics.UpstreamAttempts.Inc(
		r.opt.Metrics.LowCardinality("channel", strconv.FormatInt(channelID, 10)),
		r.opt.Metrics.LowCardinality("model", upstreamModel),
		r.opt.Metrics.LowCardinality("result", result),
	)
	if errType != "" {
		r.opt.Metrics.UpstreamErrors.Inc(r.opt.Metrics.LowCardinality("upstream_error", errType))
	}
}

func outcomeName(out attemptOutcome) string {
	switch out {
	case outcomeDone:
		return "done"
	case outcomeNextKey:
		return "next_key"
	default:
		return "next_channel"
	}
}

// reportAttemptFailure 按分类拆分归因：凭据 / 限流驱动 key 状态机，
// 瞬时故障 / 模型不可用只驱动渠道×模型熔断，其余类别只记统计。
func (r *Relay) reportAttemptFailure(cand router.Candidate, keyID int64, class retry.Classification, message string) {
	switch class.Kind {
	case retry.KindAuth, retry.KindRateLimited:
		r.opt.Pool.ReportFailure(keyID, class)
	case retry.KindTransient, retry.KindModelUnavailable:
		r.opt.Breaker.ReportFailure(cand.Channel.ID, cand.UpstreamModel)
	}
	r.persistKeyAttempt(keyID, false, message)
	if class.Kind == retry.KindAuth && r.opt.OnAlert != nil {
		r.opt.OnAlert("key_disabled", fmt.Sprintf("upstream key #%d", keyID), map[string]any{
			"key_id": keyID, "reason": message,
		})
	}
}

func (r *Relay) persistKeyAttempt(keyID int64, success bool, message string) {
	if r.keyStats != nil {
		r.keyStats.Add(keyID, success, message)
	}
}

// recordHit 记录成功命中的渠道/key（供请求日志）并观测首 token 延迟。
func (r *Relay) recordHit(c *gin.Context, hit *hitRecord, ch *store.Channel, key *store.ChannelKey, upstreamModel string, firstTokenLatency time.Duration) {
	hit.channelID = ch.ID
	hit.channelName = ch.Name
	hit.keyID = key.ID
	hit.upstreamModel = upstreamModel
	hit.firstTokenMS = firstTokenLatency.Milliseconds()
	if r.opt.Metrics != nil {
		r.opt.Metrics.FirstToken.Observe(firstTokenLatency.Seconds(), protocolLabel(c))
	}
}

const (
	// transportBucket 把渠道自定义的连接超时归并到 5s 档位，相近配置共用连接池，
	// 避免每个不同秒数都占一个 Transport（每个都带独立空闲连接池）。
	transportBucket = 5 * time.Second
)

// transport 按连接超时分桶（渠道可覆盖 connect 超时），实际 Transport 由代理注册表按「代理 + 桶」缓存：
// 代理热更新后旧桶整体失效，relay 无需感知。
func (r *Relay) transport(connect time.Duration) *http.Transport {
	key := connect
	if key <= 0 {
		key = transportBucket
	} else {
		key = (key + transportBucket - 1) / transportBucket * transportBucket
	}
	if r.opt.Proxy != nil {
		t, err := r.opt.Proxy.Transport(key)
		if err == nil {
			return t
		}
		r.opt.Logger.Warn("proxy transport unavailable, falling back to direct", slog.Any("error", err))
	}
	r.transportMu.Lock()
	defer r.transportMu.Unlock()
	if t := r.directTransports[key]; t != nil {
		return t
	}
	t := &http.Transport{
		DialContext:         (&net.Dialer{Timeout: key}).DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     90 * time.Second,
	}
	r.directTransports[key] = t
	return t
}

// resolveTimeouts 渠道级覆盖 > 全局默认。
func resolveTimeouts(ch *store.Channel, d config.Defaults) (connect, firstToken, overall time.Duration) {
	connect = d.ConnectTimeout.Duration
	firstToken = d.FirstTokenTimeout.Duration
	overall = d.OverallTimeout.Duration
	if ch.Timeouts.ConnectSec != nil {
		connect = time.Duration(*ch.Timeouts.ConnectSec) * time.Second
	}
	if ch.Timeouts.FirstTokenSec != nil {
		firstToken = time.Duration(*ch.Timeouts.FirstTokenSec) * time.Second
	}
	if ch.Timeouts.OverallSec != nil {
		overall = time.Duration(*ch.Timeouts.OverallSec) * time.Second
	}
	return
}

// applyTimeoutOverride 以请求级覆盖最高优先级合并超时（渠道级 > 运行时默认）。
func applyTimeoutOverride(connect, firstToken, overall time.Duration, ov *reqconfig.Timeouts) (time.Duration, time.Duration, time.Duration) {
	if ov == nil {
		return connect, firstToken, overall
	}
	if ov.Connect != nil {
		connect = *ov.Connect
	}
	if ov.FirstToken != nil {
		firstToken = *ov.FirstToken
	}
	if ov.Overall != nil {
		overall = *ov.Overall
	}
	return connect, firstToken, overall
}

// parseChatRequest 提取 model 与 stream 标志。
func parseChatRequest(body []byte) (model string, stream bool, ok bool) {
	members, streamValue, err := scanTopLevelFields(body, "model", "stream")
	if err != nil {
		return "", false, false
	}
	span, exists := members["model"]
	if !exists || json.Unmarshal(body[span.start:span.end], &model) != nil || model == "" {
		return "", false, false
	}
	if streamValue != "" {
		_ = json.Unmarshal([]byte(streamValue), &stream)
	}
	return model, stream, true
}

// writeOpenAIError 输出 OpenAI 格式错误体（对外契约）。
func writeOpenAIError(c *gin.Context, status int, typ, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"message": message, "type": typ, "code": code}})
}

// logInternalError 记录内部错误细节；对外响应只给稳定英文文案与 code。
func (r *Relay) logInternalError(msg string, err error) {
	if r.opt.Logger != nil && err != nil {
		r.opt.Logger.Warn(msg, slog.String("error", err.Error()))
	}
}

func firstNonEmpty(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}

// hitLoggedModel 从请求上下文取模型名（dispatch 内解析后写入）。
func hitLoggedModel(c *gin.Context) string {
	v, _ := c.Get("evergate.model")
	s, _ := v.(string)
	return s
}

func originalLoggedModel(c *gin.Context) string {
	v, _ := c.Get("evergate.original_model")
	s, _ := v.(string)
	return s
}

func quotaRemainingFromContext(c *gin.Context) int64 {
	v, _ := c.Get(ctxQuotaRemaining)
	n, _ := v.(int64)
	return n
}

// isStreamRequest 判断请求是否流式（dispatch 内解析后写入）。
func isStreamRequest(c *gin.Context) bool {
	v, _ := c.Get("evergate.stream")
	b, _ := v.(bool)
	return b
}
