package admin

// 渠道：CRUD、启停、连通测试、上游模型预览与目录同步。

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"evergate/internal/config"
	"evergate/internal/health"
	"evergate/internal/router"
	"evergate/internal/store"
)

func (a *API) toChannelDTO(ch *store.Channel, keyCount, availableKeyCount int64, status string) channelDTO {
	return channelDTO{
		ID: ch.ID, Name: ch.Name, Type: ch.Type, Protocol: ch.Protocol, LegacyMultiprotocol: router.IsLegacyMultiprotocol(ch), BaseURL: ch.BaseURL,
		PresetID: ch.PresetID,
		Priority: ch.Priority, Weight: ch.Weight, Models: ch.Models, ModelMapping: ch.ModelMapping,
		Enabled: ch.Enabled, Status: status, SupportsResponses: ch.SupportsResponses,
		SupportsAnthropic: ch.SupportsAnthropic, SupportsGemini: ch.SupportsGemini,
		MessagesPath: ch.MessagesPath, ResponsesBaseURL: ch.ResponsesBaseURL, MessagesBaseURL: ch.MessagesBaseURL,
		AvailableKeyCount: availableKeyCount,
		LastProbeAt:       ch.LastProbeAt, LastProbeResult: ch.LastProbeResult,
		LastProbeStatusCode: ch.LastProbeStatusCode, LastProbeLatencyMS: ch.LastProbeLatencyMS,
		LastProbeErrorType: ch.LastProbeErrorType, LastProbeError: ch.LastProbeError,
		NextProbeAt: ch.NextProbeAt,
		Timeouts:    ch.Timeouts, KeyCount: keyCount, CatalogDiff: ch.CatalogDiff,
		CreatedAt: ch.CreatedAt, UpdatedAt: ch.UpdatedAt,
	}
}

// syncChannelCatalog 立即拉取一次上游目录并返回差异；只更新提示信息，不改写渠道模型列表。
func (a *API) syncChannelCatalog(c *gin.Context) {
	ch, found := a.loadChannel(c)
	if !found {
		return
	}
	if a.opt.Pool == nil {
		fail(c, http.StatusServiceUnavailable, "catalog_sync_unavailable", "目录同步未启用")
		return
	}
	timeout := 10 * time.Second
	if a.opt.Settings != nil {
		timeout = time.Duration(a.opt.Settings.Snapshot().HealthProbeTimeoutMS) * time.Millisecond
	}
	diff, err := health.SyncChannelCatalog(c.Request.Context(), health.CatalogSyncOptions{
		DB: a.opt.DB, MasterKey: a.opt.MasterKey, Pool: a.opt.Pool, Client: a.opt.ModelListClient,
		Now: a.now, Timeout: func() time.Duration { return timeout }, Logger: a.opt.Logger,
	}, ch)
	if err != nil {
		switch {
		case errors.Is(err, health.ErrNoKeyForCatalog):
			fail(c, http.StatusBadRequest, "channel_no_enabled_key", "渠道没有可用的 key，无法拉取目录")
		case errors.Is(err, health.ErrCatalogKeyDecrypt):
			fail(c, http.StatusInternalServerError, "key_decrypt_failed", "解密上游 key 失败")
		case errors.Is(err, context.DeadlineExceeded):
			fail(c, http.StatusGatewayTimeout, "models_fetch_timeout", "拉取模型目录超时")
		default:
			fail(c, http.StatusBadGateway, "models_fetch_failed", "拉取模型目录失败："+err.Error())
		}
		return
	}
	ok(c, gin.H{"catalog_diff": diff})
}

func (a *API) listChannels(c *gin.Context) {
	var channels []*store.Channel
	if err := a.opt.DB.Order("priority asc, id asc").Find(&channels).Error; err != nil {
		fail(c, http.StatusInternalServerError, "query_failed", "查询失败")
		return
	}
	keyTotals, enabledKeys, err := a.channelKeySummary()
	if err != nil {
		fail(c, http.StatusInternalServerError, "query_failed", "查询失败")
		return
	}
	keysByChannel := groupKeysByChannel(enabledKeys)
	out := make([]channelDTO, 0, len(channels))
	for _, ch := range channels {
		enabled := keysByChannel[ch.ID]
		status := a.channelStatus(ch, health.DeriveStatus(ch, enabled, a.opt.Pool.StateMachine().State))
		out = append(out, a.toChannelDTO(ch, keyTotals[ch.ID], int64(health.AvailableKeyCount(enabled, a.opt.Pool.StateMachine().State)), status))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if health.StatusRank(out[i].Status) != health.StatusRank(out[j].Status) {
			return health.StatusRank(out[i].Status) < health.StatusRank(out[j].Status)
		}
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	ok(c, gin.H{"items": out})
}

// channelKeySummary 为渠道列表提供 key 计数：总数走 GROUP BY，可用数只需要启用 key 的 id / enabled
// （状态在内存状态机里），不再把整表密文行读进内存。
func (a *API) channelKeySummary() (totals map[int64]int64, enabled []*store.ChannelKey, err error) {
	var counts []struct {
		ChannelID int64 `gorm:"column:channel_id"`
		Total     int64 `gorm:"column:total"`
	}
	if err = a.opt.DB.Model(&store.ChannelKey{}).Select("channel_id, COUNT(*) AS total").Group("channel_id").Scan(&counts).Error; err != nil {
		return nil, nil, err
	}
	totals = make(map[int64]int64, len(counts))
	for _, row := range counts {
		totals[row.ChannelID] = row.Total
	}
	if err = a.opt.DB.Model(&store.ChannelKey{}).Select("id", "channel_id", "enabled").Where("enabled = ?", true).Order("id asc").Find(&enabled).Error; err != nil {
		return nil, nil, err
	}
	return totals, enabled, nil
}

func groupKeysByChannel(keys []*store.ChannelKey) map[int64][]*store.ChannelKey {
	byChannel := make(map[int64][]*store.ChannelKey, len(keys))
	for _, key := range keys {
		byChannel[key.ChannelID] = append(byChannel[key.ChannelID], key)
	}
	return byChannel
}

func (r *channelReq) normalize() error {
	r.Name = strings.TrimSpace(r.Name)
	r.Type = strings.TrimSpace(r.Type)
	if r.PresetID != nil {
		*r.PresetID = strings.TrimSpace(*r.PresetID)
	}
	r.BaseURL = strings.TrimSpace(strings.TrimSuffix(r.BaseURL, "/"))
	if r.Name == "" || r.Type == "" {
		return errors.New("name 和 type 不能为空")
	}
	parsed, err := url.Parse(r.BaseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New("base_url 必须是 http(s) 地址")
	}
	if priority := derefInt(r.Priority, 0); priority < -1000 || priority > 1000 {
		return errors.New("priority 必须在 -1000-1000")
	}
	if weight := derefInt(r.Weight, 1); weight < 1 || weight > 10000 {
		return errors.New("weight 必须在 1-10000")
	}
	if len(r.Models) > 500 {
		return errors.New("models 最多 500 个")
	}
	models := make([]string, 0, len(r.Models))
	modelSet := make(map[string]bool, len(r.Models))
	for i, model := range r.Models {
		model = strings.TrimSpace(model)
		if model == "" || len(model) > 200 {
			return fmt.Errorf("models[%d] 必须非空且不超过 200 字符", i)
		}
		if modelSet[model] {
			continue
		}
		modelSet[model] = true
		models = append(models, model)
	}
	// 允许空模型列表：保存并导入 key 后再「从上游拉取」模型目录（T89）
	if len(r.ModelMapping) > 500 {
		return errors.New("model_mapping 最多 500 项")
	}
	mapping := make(map[string]string, len(r.ModelMapping))
	for publicModel, upstreamModel := range r.ModelMapping {
		publicModel = strings.TrimSpace(publicModel)
		upstreamModel = strings.TrimSpace(upstreamModel)
		if publicModel == "" || upstreamModel == "" || len(publicModel) > 200 || len(upstreamModel) > 200 {
			return errors.New("model_mapping 的键和值必须非空且不超过 200 字符")
		}
		if !modelSet[publicModel] {
			return fmt.Errorf("model_mapping 的公开模型 %q 不在 models 中", publicModel)
		}
		mapping[publicModel] = upstreamModel
	}
	if err := validateChannelTimeouts(r.Timeouts); err != nil {
		return err
	}
	if r.MessagesPath != nil {
		p := strings.TrimSpace(*r.MessagesPath)
		if p != "" && (!strings.HasPrefix(p, "/") || strings.ContainsAny(p, "?#") || len(p) > 128) {
			return errors.New("messages_path 必须以 / 开头、不含 ? 或 #、不超过 128 字符")
		}
		*r.MessagesPath = p
	}
	for _, field := range []*string{r.ResponsesBaseURL, r.MessagesBaseURL} {
		if field == nil {
			continue
		}
		normalized, err := normalizeProtocolBaseURL(*field)
		if err != nil {
			return err
		}
		*field = normalized
	}
	r.Models = models
	r.ModelMapping = mapping
	protocol, err := r.resolveProtocol()
	if err != nil {
		return err
	}
	r.resolvedProtocol = protocol
	return nil
}

// resolveProtocol 决定渠道绑定的单一协议并以之派生 supports_*（能力开关不再由客户端自由勾选）。
// 请求带 protocol 时以之为准；未带时按 supports_* 推断：全 false → chat，恰一项 → 对应协议；
// 多项同时声明无法映射为单协议，返回 errProtocolAmbiguous 由调用方决定拒绝（管理台）还是保留历史形态（配置导入）。
func (r *channelReq) resolveProtocol() (string, error) {
	if r.Protocol != nil && strings.TrimSpace(*r.Protocol) != "" {
		protocol := strings.TrimSpace(*r.Protocol)
		if !store.ValidProtocol(protocol) {
			return "", errors.New("protocol 必须是 chat / responses / anthropic / gemini 之一")
		}
		r.Protocol = &protocol
		r.applyProtocol(protocol)
		return protocol, nil
	}
	responses, anthropic, gemini := derefBool(r.SupportsResponses, false), derefBool(r.SupportsAnthropic, false), derefBool(r.SupportsGemini, false)
	switch {
	case anthropic && !responses && !gemini:
		r.applyProtocol(store.ProtocolAnthropic)
		return store.ProtocolAnthropic, nil
	case gemini && !responses && !anthropic:
		r.applyProtocol(store.ProtocolGemini)
		return store.ProtocolGemini, nil
	case responses && !anthropic && !gemini:
		r.applyProtocol(store.ProtocolResponses)
		return store.ProtocolResponses, nil
	case !responses && !anthropic && !gemini:
		r.applyProtocol(store.ProtocolChat)
		return store.ProtocolChat, nil
	}
	return "", errProtocolAmbiguous
}

// applyProtocol 按单一协议回写 supports_*，三个开关与 protocol 保持一致。
func (r *channelReq) applyProtocol(protocol string) {
	r.SupportsResponses = boolPtr(protocol == store.ProtocolResponses)
	r.SupportsAnthropic = boolPtr(protocol == store.ProtocolAnthropic)
	r.SupportsGemini = boolPtr(protocol == store.ProtocolGemini)
}

// errProtocolAmbiguous：请求同时声明多个协议能力，无法映射为单协议渠道。
var errProtocolAmbiguous = errors.New("渠道只能绑定一个协议：请按协议拆分为多个渠道（历史多协议渠道在渠道页按协议拆分）")

func boolPtr(v bool) *bool { return &v }

// normalizeProtocolBaseURL 校验协议端点与 Chat 不同根时的基础地址；空值表示沿用 base_url。
func normalizeProtocolBaseURL(raw string) (string, error) {
	value := strings.TrimSpace(strings.TrimSuffix(raw, "/"))
	if value == "" {
		return "", nil
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.RawQuery != "" || parsed.Fragment != "" || len(value) > 512 {
		return "", errors.New("协议基础地址必须是 http(s) 地址，不含 ? 或 #，且不超过 512 字符")
	}
	return value, nil
}

func validateChannelTimeouts(t store.ChannelTimeouts) error {
	connect, first, overall := 0, 0, 0
	if t.ConnectSec != nil {
		connect = *t.ConnectSec
		if connect < 1 || connect > 300 {
			return errors.New("timeout_config.connect_sec 必须在 1-300")
		}
	}
	if t.FirstTokenSec != nil {
		first = *t.FirstTokenSec
		if first < 1 || first > 3600 {
			return errors.New("timeout_config.first_token_sec 必须在 1-3600")
		}
	}
	if t.OverallSec != nil {
		overall = *t.OverallSec
		if overall < 1 || overall > 86400 {
			return errors.New("timeout_config.overall_sec 必须在 1-86400")
		}
		if (connect > 0 && overall < connect) || (first > 0 && overall < first) {
			return errors.New("timeout_config.overall_sec 不能小于 connect_sec/first_token_sec")
		}
	}
	return nil
}

func (a *API) validateEffectiveChannelTimeouts(t store.ChannelTimeouts) error {
	defaults := config.Default().Defaults
	if a.opt.Settings != nil {
		defaults = a.opt.Settings.Snapshot().ConfigDefaults()
	}
	connect := defaults.ConnectTimeout.Duration
	first := defaults.FirstTokenTimeout.Duration
	overall := defaults.OverallTimeout.Duration
	if t.ConnectSec != nil {
		connect = time.Duration(*t.ConnectSec) * time.Second
	}
	if t.FirstTokenSec != nil {
		first = time.Duration(*t.FirstTokenSec) * time.Second
	}
	if t.OverallSec != nil {
		overall = time.Duration(*t.OverallSec) * time.Second
	}
	if overall < connect || overall < first {
		return errors.New("timeout_config.overall_sec 不能小于有效 connect/first_token 超时")
	}
	return nil
}

func (a *API) createChannel(c *gin.Context) {
	var req channelReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", "参数错误："+err.Error())
		return
	}
	if err := req.normalize(); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", err.Error())
		return
	}
	if err := a.validateEffectiveChannelTimeouts(req.Timeouts); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", err.Error())
		return
	}
	ch := &store.Channel{
		Name: req.Name, Type: req.Type, Protocol: req.resolvedProtocol, BaseURL: req.BaseURL,
		PresetID: derefString(req.PresetID, ""),
		Priority: derefInt(req.Priority, 0), Weight: derefInt(req.Weight, 1),
		Models: req.Models, ModelMapping: req.ModelMapping,
		Enabled: true, Status: store.ChannelStatusActive, SupportsResponses: derefBool(req.SupportsResponses, false),
		SupportsAnthropic: derefBool(req.SupportsAnthropic, false),
		SupportsGemini:    derefBool(req.SupportsGemini, false),
		MessagesPath:      derefString(req.MessagesPath, ""),
		ResponsesBaseURL:  derefString(req.ResponsesBaseURL, ""),
		MessagesBaseURL:   derefString(req.MessagesBaseURL, ""),
		Timeouts:          req.Timeouts,
	}
	if err := a.opt.DB.Create(ch).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			fail(c, http.StatusConflict, "channel_name_taken", "渠道名称已被占用")
			return
		}
		fail(c, http.StatusInternalServerError, "channel_create_failed", "创建失败")
		return
	}
	ok(c, a.toChannelDTO(ch, 0, 0, store.ChannelStatusActive))
}

func (a *API) getChannel(c *gin.Context) {
	ch, found := a.loadChannel(c)
	if !found {
		return
	}
	var keys []*store.ChannelKey
	if err := a.opt.DB.Where("channel_id = ?", ch.ID).Order("id asc").Find(&keys).Error; err != nil {
		fail(c, http.StatusInternalServerError, "key_query_failed", "查询 key 失败")
		return
	}
	keyItems := make([]gin.H, 0, len(keys))
	stateFn := a.opt.Pool.StateMachine().State
	for _, k := range keys {
		remaining := a.opt.Pool.StateMachine().CooldownRemaining(k.ID)
		keyItems = append(keyItems, gin.H{
			"id": k.ID, "enabled": k.Enabled, "weight": k.Weight, "state": stateFn(k.ID),
			"consecutive_fails": k.ConsecutiveFails, "level": k.Level,
			"success_count": k.SuccessCount, "fail_count": k.FailCount,
			"last_error": k.LastError, "cooldown_until": k.CooldownUntil,
			"cooldown_remaining_sec": int64(remaining / time.Second),
			"rpm_limit":              k.RPMLimit, "last_used_at": k.LastUsedAt,
			// 红线：绝不返回 key_cipher / 任何明文（验收 #9）
		})
	}
	status := a.channelStatus(ch, health.DeriveStatus(ch, keys, a.opt.Pool.StateMachine().State))
	dto := a.toChannelDTO(ch, int64(len(keys)), int64(health.AvailableKeyCount(keys, a.opt.Pool.StateMachine().State)), status)
	breakerItems := make([]gin.H, 0, len(ch.Models))
	if a.opt.Breaker != nil {
		for _, model := range ch.Models {
			upstream := router.UpstreamModel(ch.ModelMapping, model)
			snap := a.opt.Breaker.State(ch.ID, upstream)
			breakerItems = append(breakerItems, gin.H{
				"model": model, "upstream_model": upstream, "state": snap.State,
				"consecutive_fails": snap.Failures, "level": snap.Level,
				"open_until": snap.OpenUntil, "remaining_sec": snap.RemainingSec,
			})
		}
	}
	ok(c, gin.H{"channel": dto, "keys": keyItems, "breakers": breakerItems})
}

// channelStatus 在 key 健康度之外叠加模型熔断：仅当渠道声明的全部模型
// 都处于开路时才降为 degraded，避免单模型故障把整个渠道标红。
func (a *API) channelStatus(ch *store.Channel, base string) string {
	if a.opt.Breaker == nil || base == store.ChannelStatusDown {
		return base
	}
	upstreams := make([]string, 0, len(ch.Models))
	for _, model := range ch.Models {
		upstreams = append(upstreams, router.UpstreamModel(ch.ModelMapping, model))
	}
	if a.opt.Breaker.AllOpen(ch.ID, upstreams) {
		return store.ChannelStatusDegraded
	}
	return base
}

func (a *API) updateChannel(c *gin.Context) {
	ch, found := a.loadChannel(c)
	if !found {
		return
	}
	var req channelReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", "参数错误："+err.Error())
		return
	}
	if err := req.normalize(); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", err.Error())
		return
	}
	if err := a.validateEffectiveChannelTimeouts(req.Timeouts); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", err.Error())
		return
	}
	// 历史多协议渠道：编辑时必须明确选定一个协议（T170 验收 6）；未带 protocol 的请求无法完成拆分。
	if ch.Protocol == "" && (req.Protocol == nil || strings.TrimSpace(*req.Protocol) == "") {
		fail(c, http.StatusBadRequest, "channel_protocol_required", "该渠道是历史多协议渠道，请先选择一个协议再保存；其他协议请另行创建独立渠道")
		return
	}
	// 只写可编辑列：整行 Save 会把加载时的 last_probe_* / status / catalog_diff 旧值回写，覆盖并发探测的结果。
	// 用结构体 + Select 而不是 map：map 更新不经过 serializer，models / timeout_config 会原样写坏。
	ch.Name, ch.Type, ch.BaseURL = req.Name, req.Type, req.BaseURL
	ch.Protocol = req.resolvedProtocol
	ch.PresetID = derefString(req.PresetID, "")
	ch.Priority, ch.Weight = derefInt(req.Priority, ch.Priority), derefInt(req.Weight, ch.Weight)
	ch.Models, ch.ModelMapping, ch.Timeouts = req.Models, req.ModelMapping, req.Timeouts
	ch.SupportsResponses = derefBool(req.SupportsResponses, ch.SupportsResponses)
	ch.SupportsAnthropic = derefBool(req.SupportsAnthropic, ch.SupportsAnthropic)
	ch.SupportsGemini = derefBool(req.SupportsGemini, ch.SupportsGemini)
	ch.MessagesPath = derefString(req.MessagesPath, ch.MessagesPath)
	ch.ResponsesBaseURL = derefString(req.ResponsesBaseURL, ch.ResponsesBaseURL)
	ch.MessagesBaseURL = derefString(req.MessagesBaseURL, ch.MessagesBaseURL)
	if err := a.opt.DB.Model(ch).Select(channelEditableColumns).Updates(ch).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			fail(c, http.StatusConflict, "channel_name_taken", "渠道名称已被占用")
			return
		}
		fail(c, http.StatusInternalServerError, "update_failed", "更新失败")
		return
	}
	var keys []*store.ChannelKey
	if err := a.opt.DB.Where("channel_id = ?", ch.ID).Find(&keys).Error; err != nil {
		fail(c, http.StatusInternalServerError, "query_failed", "查询失败")
		return
	}
	status := health.DeriveStatus(ch, keys, a.opt.Pool.StateMachine().State)
	ok(c, a.toChannelDTO(ch, int64(len(keys)), int64(health.AvailableKeyCount(keys, a.opt.Pool.StateMachine().State)), status))
}

// channelEditableColumns 渠道表单可写的列；last_probe_* / status / catalog_diff 归后台探测所有。
var channelEditableColumns = []string{
	"name", "type", "protocol", "base_url", "preset_id", "priority", "weight", "models", "model_mapping",
	"supports_responses", "supports_anthropic", "supports_gemini", "timeout_config",
	"messages_path", "responses_base_url", "messages_base_url",
}

func (a *API) deleteChannel(c *gin.Context) {
	ch, found := a.loadChannel(c)
	if !found {
		return
	}
	var keyIDs []int64
	if err := a.opt.DB.Model(&store.ChannelKey{}).Where("channel_id = ?", ch.ID).Pluck("id", &keyIDs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "delete_failed", "删除失败")
		return
	}
	if err := a.opt.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("channel_id = ?", ch.ID).Delete(&store.ChannelKey{}).Error; err != nil {
			return err
		}
		// 别名绑定随渠道一起删：不留悬空行，别名本身保留（可能变成零绑定，用户可再编辑）
		if err := tx.Where("channel_id = ?", ch.ID).Delete(&store.ModelAliasBinding{}).Error; err != nil {
			return err
		}
		return tx.Delete(ch).Error
	}); err != nil {
		fail(c, http.StatusInternalServerError, "delete_failed", "删除失败")
		return
	}
	// 渠道连同 key 一起删除：同步回收状态机里这些 key 的内存条目
	if a.opt.Pool != nil {
		for _, keyID := range keyIDs {
			a.opt.Pool.ForgetKey(keyID)
		}
	}
	a.opt.Breaker.ForgetChannel(ch.ID)
	ok(c, gin.H{"deleted": true})
}

// reorderChannels 按给定顺序重排渠道优先级：列表第 i 个渠道的 priority 写成 (i+1)*10（越小越优先）。
// 只改变相对顺序、不碰其他列；ids 必须恰好覆盖当前全部渠道，防止用截断的列表把没列出的渠道排到末尾。
func (a *API) reorderChannels(c *gin.Context) {
	var req struct {
		IDs []int64 `json:"ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", "参数错误")
		return
	}
	var existing []int64
	if err := a.opt.DB.Model(&store.Channel{}).Order("id asc").Pluck("id", &existing).Error; err != nil {
		fail(c, http.StatusInternalServerError, "reorder_failed", "读取渠道失败")
		return
	}
	if len(existing) != len(req.IDs) {
		fail(c, http.StatusBadRequest, "invalid_param", "渠道列表已变化，请刷新后重试")
		return
	}
	seen := make(map[int64]bool, len(req.IDs))
	priority := make(map[int64]int, len(req.IDs))
	for i, id := range req.IDs {
		if seen[id] {
			fail(c, http.StatusBadRequest, "invalid_param", "渠道 id 重复")
			return
		}
		seen[id] = true
		priority[id] = (i + 1) * 10
	}
	for _, id := range existing {
		if !seen[id] {
			fail(c, http.StatusBadRequest, "invalid_param", "渠道列表已变化，请刷新后重试")
			return
		}
	}
	err := a.opt.DB.Transaction(func(tx *gorm.DB) error {
		for _, id := range req.IDs {
			res := tx.Model(&store.Channel{}).Where("id = ?", id).Updates(map[string]any{"priority": priority[id], "updated_at": time.Now().UTC()})
			if res.Error != nil {
				return res.Error
			}
		}
		return nil
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "reorder_failed", "保存排序失败")
		return
	}
	ok(c, gin.H{"reordered": len(req.IDs)})
}

func (a *API) toggleChannel(c *gin.Context) {
	ch, found := a.loadChannel(c)
	if !found {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", "参数错误")
		return
	}
	ch.Enabled = derefBool(req.Enabled, !ch.Enabled)
	if err := a.opt.DB.Model(ch).Update("enabled", ch.Enabled).Error; err != nil {
		fail(c, http.StatusInternalServerError, "update_failed", "更新失败")
		return
	}
	ok(c, gin.H{"enabled": ch.Enabled})
}

// testChannel 手动连通测试：与后台健康探测共用协议化模型列表 GET，
// 结果同样驱动 half_open/cooldown 状态机并持久化渠道健康摘要。
func (a *API) testChannel(c *gin.Context) {
	ch, found := a.loadChannel(c)
	if !found {
		return
	}
	if a.opt.Health == nil {
		fail(c, http.StatusInternalServerError, "prober_not_ready", "健康探测器未初始化")
		return
	}
	var keys []*store.ChannelKey
	if err := a.opt.DB.Where("channel_id = ? AND enabled = ?", ch.ID, true).Order("id asc").Find(&keys).Error; err != nil {
		fail(c, http.StatusInternalServerError, "query_failed", "查询失败")
		return
	}
	timeout, nextInterval := 10*time.Second, 5*time.Minute
	if a.opt.Settings != nil {
		current := a.opt.Settings.Snapshot()
		timeout = time.Duration(current.HealthProbeTimeoutMS) * time.Millisecond
		nextInterval = time.Duration(current.HealthProbeIntervalMS) * time.Millisecond
	}
	result, err := a.opt.Health.ProbeChannel(
		c.Request.Context(), ch, keys, timeout, nextInterval,
	)
	if err != nil {
		if errors.Is(err, health.ErrNoAvailableKey) {
			fail(c, http.StatusBadRequest, "channel_no_key", "渠道没有可用 key")
			return
		}
		if errors.Is(err, health.ErrChannelDisabled) {
			fail(c, http.StatusBadRequest, "channel_disabled", "渠道已停用")
			return
		}
		if errors.Is(err, context.Canceled) {
			fail(c, http.StatusRequestTimeout, "test_cancelled", "测试请求已取消")
			return
		}
		fail(c, http.StatusInternalServerError, "test_failed", "测试失败")
		return
	}
	ok(c, gin.H{
		"ok": result.Result == health.ProbeResultSuccess, "channel_id": result.ChannelID,
		"key_id": result.KeyID, "result": result.Result, "status": result.Status,
		"status_code": result.StatusCode, "latency_ms": result.LatencyMS,
		"error_type": result.ErrorType, "error": result.Error,
		"probed_at": result.ProbedAt, "next_probe_at": result.NextProbeAt,
	})
}

// previewChannelModels 拉取渠道上游模型目录并按现有映射反查对外别名。
// 与目录同步同一套逐把尝试逻辑（health.FetchCatalog）：只读启用 key，不改变 key 调度状态。
func (a *API) previewChannelModels(c *gin.Context) {
	ch, found := a.loadChannel(c)
	if !found {
		return
	}
	timeout := 10 * time.Second
	if a.opt.Settings != nil {
		timeout = time.Duration(a.opt.Settings.Snapshot().HealthProbeTimeoutMS) * time.Millisecond
	}
	result, err := health.FetchCatalog(c.Request.Context(), health.CatalogSyncOptions{
		DB: a.opt.DB, MasterKey: a.opt.MasterKey, Pool: a.opt.Pool, Client: a.opt.ModelListClient,
		Now: a.now, Timeout: func() time.Duration { return timeout }, Logger: a.opt.Logger,
	}, ch)
	if err != nil {
		switch {
		case errors.Is(err, health.ErrNoKeyForCatalog):
			fail(c, http.StatusBadRequest, "channel_no_enabled_key", "渠道没有启用的 key，请先导入 key")
		case errors.Is(err, health.ErrCatalogKeyDecrypt):
			fail(c, http.StatusInternalServerError, "key_decrypt_failed", "解密上游 key 失败")
		case errors.Is(err, context.DeadlineExceeded):
			fail(c, http.StatusGatewayTimeout, "models_fetch_timeout", "拉取模型目录超时")
		case errors.Is(err, context.Canceled):
			fail(c, http.StatusRequestTimeout, "models_fetch_cancelled", "拉取模型目录已取消")
		default:
			fail(c, http.StatusBadGateway, "models_fetch_failed", "拉取模型目录失败："+err.Error())
		}
		return
	}

	aliasesByUpstream := make(map[string][]string)
	for publicModel, upstreamModel := range ch.ModelMapping {
		if publicModel == "" || upstreamModel == "" {
			continue
		}
		aliasesByUpstream[upstreamModel] = append(aliasesByUpstream[upstreamModel], publicModel)
	}
	items := make([]modelPreviewItem, 0, len(result.Models))
	for _, upstreamModel := range result.Models {
		aliases := aliasesByUpstream[upstreamModel]
		if len(aliases) == 0 {
			items = append(items, modelPreviewItem{PublicModel: upstreamModel, UpstreamModel: upstreamModel})
			continue
		}
		sort.Strings(aliases)
		for _, publicModel := range aliases {
			items = append(items, modelPreviewItem{PublicModel: publicModel, UpstreamModel: upstreamModel})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].PublicModel != items[j].PublicModel {
			return items[i].PublicModel < items[j].PublicModel
		}
		return items[i].UpstreamModel < items[j].UpstreamModel
	})
	ok(c, gin.H{
		"items": items, "protocol": result.Protocol,
		"pages": result.Pages, "truncated": result.Truncated,
	})
}

// modelCatalog 为令牌模型选择器提供「启用别名 + 启用渠道 Models 并集」，顺序与下游 /v1/models 一致：
// 别名在前并带绑定引用，渠道同名模型去重。每项给出可作为候选的请求协议，调试台按所选协议过滤候选。
// 别名绑定到已停用 / 已删除渠道时仍列出引用并标注，便于判断该别名在哪个协议下真的可用。
func (a *API) modelCatalog(c *gin.Context) {
	var channels []*store.Channel
	if err := a.opt.DB.Order("id asc").Find(&channels).Error; err != nil {
		fail(c, http.StatusInternalServerError, "catalog_query_failed", "查询模型目录失败")
		return
	}
	enabled := make([]*store.Channel, 0, len(channels))
	byID := make(map[int64]*store.Channel, len(channels))
	for _, ch := range channels {
		byID[ch.ID] = ch
		if ch.Enabled {
			enabled = append(enabled, ch)
		}
	}
	var aliases []*store.ModelAlias
	if err := a.opt.DB.Where("enabled = ?", true).Order("name asc").Find(&aliases).Error; err != nil {
		fail(c, http.StatusInternalServerError, "catalog_query_failed", "查询模型目录失败")
		return
	}
	var bindings []*store.ModelAliasBinding
	if err := a.opt.DB.Order("priority asc, id asc").Find(&bindings).Error; err != nil {
		fail(c, http.StatusInternalServerError, "catalog_query_failed", "查询模型目录失败")
		return
	}
	byAlias := make(map[int64][]*store.ModelAliasBinding)
	for _, b := range bindings {
		byAlias[b.AliasID] = append(byAlias[b.AliasID], b)
	}
	items := make([]catalogModel, 0)
	seen := make(map[string]bool)
	for _, alias := range aliases {
		refs := make([]catalogChannelRef, 0, len(byAlias[alias.ID]))
		protocols := make(map[string]bool)
		for _, b := range byAlias[alias.ID] {
			ch := byID[b.ChannelID]
			if ch == nil {
				refs = append(refs, catalogChannelRef{ChannelID: b.ChannelID, UpstreamModel: b.UpstreamModel})
				continue
			}
			refs = append(refs, catalogChannelRef{ChannelID: ch.ID, ChannelName: ch.Name, UpstreamModel: b.UpstreamModel, Enabled: ch.Enabled})
			for _, protocol := range router.CandidateProtocols(ch) {
				protocols[protocol] = true
			}
		}
		if len(refs) == 0 {
			continue
		}
		seen[alias.Name] = true
		items = append(items, catalogModel{Model: alias.Name, Channels: refs, Protocols: sortedProtocols(protocols)})
	}
	for _, model := range router.PublicModelCatalog(enabled) {
		if seen[model] {
			continue
		}
		item := catalogModel{Model: model, Channels: []catalogChannelRef{}, Protocols: []string{}}
		protocols := make(map[string]bool)
		for _, ch := range enabled {
			if !router.SupportsModel(ch, model) {
				continue
			}
			item.Channels = append(item.Channels, catalogChannelRef{
				ChannelID: ch.ID, ChannelName: ch.Name, Enabled: true,
				UpstreamModel: router.UpstreamModel(ch.ModelMapping, model),
			})
			for _, protocol := range router.CandidateProtocols(ch) {
				protocols[protocol] = true
			}
		}
		item.Protocols = sortedProtocols(protocols)
		items = append(items, item)
	}
	ok(c, gin.H{"items": items})
}

// sortedProtocols 按可绑定协议的固定顺序输出，保证前端下拉顺序稳定。
func sortedProtocols(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for _, protocol := range router.BindableProtocols {
		if set[protocol] {
			out = append(out, protocol)
		}
	}
	return out
}

func (a *API) loadChannel(c *gin.Context) (*store.Channel, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid_id", "非法 id")
		return nil, false
	}
	var ch store.Channel
	if err := a.opt.DB.First(&ch, id).Error; err != nil {
		fail(c, http.StatusNotFound, "channel_not_found", "渠道不存在")
		return nil, false
	}
	return &ch, true
}

// ---------- 凭据 ----------
