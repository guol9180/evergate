package relay

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"evergate/internal/affinity"
	"evergate/internal/config"
	"evergate/internal/reqconfig"
	"evergate/internal/retry"
	"evergate/internal/router"
	"evergate/internal/store"
)

const (
	fallbackReasonBudget    = "budget_threshold"
	fallbackReasonExhausted = "channel_exhausted"
	// traceModelBreakerOpen 是重试轨迹里的熔断跳过标记；不向上游发起请求。
	traceModelBreakerOpen = "model_breaker_open"
	// traceNativePreferred 是「原生优先后移」标记：该候选因协议原生优先被原生渠道越过，
	// 只有原生渠道失败或明确不支持时才会尝试；不向上游发起请求、不计失败。
	traceNativePreferred = "native_preferred"
)

type fallbackEntry struct {
	model  string
	reason string
}

type modelDispatchResult struct {
	done            bool
	nativeRequired  bool
	status          int
	errType, errMsg string
}

func (r *Relay) dispatchWithFallbacks(c *gin.Context, hit *hitRecord, body []byte, originalModel string, stream bool, override *reqconfig.Config) ([]store.RetryAttempt, int, string, string) {
	c.Set("evergate.original_model", originalModel)
	entries, err := r.modelSequence(c, originalModel)
	if err != nil {
		r.logInternalError("resolve model fallback sequence failed", err)
		const msg = "failed to resolve model fallback sequence"
		writeOpenAIError(c, http.StatusInternalServerError, "server_error", "model_sequence_failed", msg)
		return nil, http.StatusInternalServerError, "model_sequence_failed", msg
	}

	channels, err := r.enabledChannels()
	if err != nil {
		r.logInternalError("load enabled channels failed", err)
		const msg = "failed to load enabled channels"
		writeOpenAIError(c, http.StatusInternalServerError, "server_error", "channels_unavailable", msg)
		return nil, http.StatusInternalServerError, "channels_unavailable", msg
	}

	d := r.currentDefaults()
	if override.Retry != nil {
		if override.Retry.Channels != nil {
			d.RetryBudget.Channels = *override.Retry.Channels
		}
		if override.Retry.KeysPerChannel != nil {
			d.RetryBudget.KeysPerChannel = *override.Retry.KeysPerChannel
		}
		if override.Retry.Total != nil {
			d.RetryBudget.Total = config.Duration{Duration: *override.Retry.Total}
		}
	}
	deadline := r.opt.Now().Add(d.RetryBudget.Total.Duration)
	if d.RetryBudget.Total.Duration <= 0 {
		deadline = time.Time{}
	}

	trace := make([]store.RetryAttempt, 0, 4)
	nativeRequired := false
	for _, entry := range entries {
		if entry.model != originalModel {
			start := r.opt.Now()
			// 边界只落结构化字段（reason / from / to），展示文案由前端按 reason 本地化，数据层不写中文
			trace = append(trace, store.RetryAttempt{
				Attempt:   len(trace) + 1,
				ErrorType: entry.reason,
				ElapsedMS: r.opt.Now().Sub(start).Milliseconds(),
				Reason:    entry.reason, FromModel: originalModel, ToModel: entry.model,
			})
		}
		c.Set("evergate.model", entry.model)
		result := r.dispatchModel(c, hit, body, originalModel, entry.model, stream, channels, d, deadline, override, &trace)
		if result.done {
			return trace, result.status, result.errType, result.errMsg
		}
		if result.status != 0 {
			writeOpenAIError(c, result.status, errorKind(result.errType), result.errType, result.errMsg)
			return trace, result.status, result.errType, result.errMsg
		}
		nativeRequired = nativeRequired || result.nativeRequired
	}

	if nativeRequired {
		const msg = "request uses native Responses state (previous_response_id/background/store) but no candidate channel supports the Responses API"
		writeOpenAIError(c, http.StatusBadRequest, "invalid_request_error", "responses_native_required", msg)
		return trace, http.StatusBadRequest, "responses_native_required", msg
	}

	msg := "all upstream channels exhausted"
	errType := "server_error"
	if n := len(trace); n > 0 {
		last := trace[n-1]
		if last.ErrorType == traceModelBreakerOpen {
			msg = "model temporarily unavailable: upstream channels are cooling down after repeated failures"
		} else if last.ErrorMessage != "" && !isInternalTraceType(last.ErrorType) {
			msg += ": " + last.ErrorMessage
		}
		if last.ErrorType != "" {
			errType = last.ErrorType
		}
	}
	r.opt.Logger.Warn("relay exhausted", "model", originalModel, "attempts", len(trace))
	writeOpenAIError(c, http.StatusServiceUnavailable, "server_error", "all_channels_exhausted", msg)
	return trace, http.StatusServiceUnavailable, errType, msg
}

// isInternalTraceType 判断重试轨迹里的错误类型是否来自网关内部（解密 / 转换 / 重构），
// 这类文案不得回显给下游；上游返回的错误消息则允许透出。
func isInternalTraceType(errType string) bool {
	switch errType {
	case "internal", "decrypt", "responses_bridge", "responses_bridge_fallback", traceModelBreakerOpen, traceNativePreferred:
		return true
	}
	return false
}

// nativePreferredMarkers 找出因「原生优先」被原生渠道越过的非原生候选，各记一条 native_preferred 过程标记。
// 顺序未变（全原生 / 全桥接）或候选被过滤（仅原生协议）时不产生标记。
func nativePreferredMarkers(before, after []router.Candidate, spec *bridgeSpec, trace []store.RetryAttempt) []store.RetryAttempt {
	if spec == nil || spec.preferNative == nil || len(before) != len(after) {
		return nil
	}
	key := func(cand router.Candidate) string { return fmt.Sprintf("%d|%s", cand.Channel.ID, cand.UpstreamModel) }
	index := make(map[string]int, len(before))
	for i, cand := range before {
		index[key(cand)] = i
	}
	var markers []store.RetryAttempt
	for j, cand := range after {
		if i, ok := index[key(cand)]; ok && j > i && !spec.supports(cand.Channel) {
			markers = append(markers, store.RetryAttempt{
				ChannelID: cand.Channel.ID, ChannelName: cand.Channel.Name,
				Attempt: len(trace) + len(markers) + 1, ErrorType: traceNativePreferred,
			})
		}
	}
	return markers
}

func (r *Relay) modelSequence(c *gin.Context, originalModel string) ([]fallbackEntry, error) {
	token := tokenSnapshotFromContext(c)
	if token == nil || token.DisableFallback || r.opt.DB == nil {
		return []fallbackEntry{{model: originalModel}}, nil
	}
	rule, found, err := r.fallbackRule(originalModel)
	if err != nil {
		return nil, err
	}
	if !found {
		return []fallbackEntry{{model: originalModel}}, nil
	}

	entries := make([]fallbackEntry, 0, len(rule.Fallbacks)+1)
	budgetTrigger := rule.BudgetThreshold > 0 && token.Quota > 0 && quotaRemainingFromContext(c) < rule.BudgetThreshold
	if !budgetTrigger {
		entries = append(entries, fallbackEntry{model: originalModel})
	}
	for _, model := range rule.Fallbacks {
		if len(token.AllowedModels) > 0 && !modelAllowed(model, token.AllowedModels) {
			continue
		}
		reason := fallbackReasonExhausted
		if budgetTrigger && len(entries) == 0 {
			reason = fallbackReasonBudget
		}
		entries = append(entries, fallbackEntry{model: model, reason: reason})
	}
	if len(entries) == 0 {
		entries = append(entries, fallbackEntry{model: originalModel})
	}
	return entries, nil
}

func (r *Relay) dispatchModel(
	c *gin.Context,
	hit *hitRecord, originalBody []byte, originalModel, model string, stream bool,
	channels []*store.Channel, d config.Defaults, deadline time.Time, override *reqconfig.Config,
	trace *[]store.RetryAttempt,
) modelDispatchResult {
	token := tokenSnapshotFromContext(c)
	if token != nil && len(token.AllowedModels) > 0 && !modelAllowed(model, token.AllowedModels) {
		return modelDispatchResult{}
	}

	// 别名优先于渠道自身的同名模型 / mapping：命中启用别名时候选全部来自绑定。
	aliasCandidates, err := r.resolveAliasCandidates(c, model, channels)
	if err != nil {
		return modelDispatchResult{status: http.StatusInternalServerError, errType: "server_error", errMsg: "failed to load model aliases"}
	}
	if len(aliasCandidates) > 0 {
		if len(override.ChannelIDs) > 0 {
			aliasCandidates, err = filterAliasCandidates(aliasCandidates, override.ChannelIDs)
			if err != nil {
				return modelDispatchResult{status: http.StatusBadRequest, errType: "invalid_request_config", errMsg: err.Error()}
			}
		}
		return r.dispatchCandidates(c, hit, originalBody, originalModel, model, stream, channels, d, deadline, override, trace, aliasCandidates)
	}

	modelChannels := channels
	protocols := requestProtocols(c)
	if len(override.ChannelIDs) > 0 {
		if model == originalModel {
			filtered, err := filterChannels(channels, model, protocols, override.ChannelIDs)
			if err != nil {
				return modelDispatchResult{status: http.StatusBadRequest, errType: "invalid_request_config", errMsg: err.Error()}
			}
			modelChannels = filtered
		} else {
			modelChannels = filterChannelsByIDAndModel(channels, model, protocols, override.ChannelIDs)
		}
	}
	candidates := r.opt.Router.Route(model, modelChannels, protocols...)
	return r.dispatchCandidates(c, hit, originalBody, originalModel, model, stream, channels, d, deadline, override, trace, candidates)
}

// filterAliasCandidates 按请求级渠道白名单过滤别名候选；白名单里出现别名未绑定的渠道时显式报错。
func filterAliasCandidates(candidates []router.Candidate, ids []int64) ([]router.Candidate, error) {
	allowed := make(map[int64]bool, len(ids))
	for _, id := range ids {
		allowed[id] = true
	}
	bound := make(map[int64]bool, len(candidates))
	out := make([]router.Candidate, 0, len(candidates))
	for _, cand := range candidates {
		bound[cand.Channel.ID] = true
		if allowed[cand.Channel.ID] {
			out = append(out, cand)
		}
	}
	for _, id := range ids {
		if !bound[id] {
			return nil, fmt.Errorf("channels: channel %d is not bound to this model alias", id)
		}
	}
	return out, nil
}

// dispatchCandidates 在给定候选上执行 key 轮询、熔断剔除与同渠道桥接重试；候选来源（渠道路由或别名绑定）在此无关。
func (r *Relay) dispatchCandidates(
	c *gin.Context,
	hit *hitRecord, originalBody []byte, originalModel, model string, stream bool,
	channels []*store.Channel, d config.Defaults, deadline time.Time, override *reqconfig.Config,
	trace *[]store.RetryAttempt,
	candidates []router.Candidate,
) modelDispatchResult {
	tokenID, _ := tokenFromContext(c)
	session := affinity.NormalizeSession(c.GetHeader("X-Session-Id"))
	var sticky affinity.Entry
	stickyOK := false
	affinityEnabled := override.SessionAffinity == nil || *override.SessionAffinity
	if affinityEnabled && session != "" && tokenID != 0 {
		sticky, stickyOK = r.opt.Affinity.Lookup(tokenID, model, session)
		c.Set(ctxAffinitySession, session)
	}
	if stickyOK {
		candidates = promoteSticky(candidates, sticky)
	}

	bridgeBody := originalBody
	spec := bridgeSpecFor(c)
	if spec != nil {
		prep := r.prepareBridge(c, spec, candidates, originalBody, model)
		if prep.failure != nil {
			return *prep.failure
		}
		if prep.nativeRequired {
			return modelDispatchResult{nativeRequired: true}
		}
		// 原生优先可能把非原生候选（别名里更高绑定优先级的 Chat 绑定、或更高渠道优先级的 Chat 渠道）后移：
		// 先把被越过的候选记进轨迹，用户在日志里能看到「为什么没走优先级更高的那个」。
		if markers := nativePreferredMarkers(candidates, prep.candidates, spec, *trace); len(markers) > 0 {
			*trace = append(*trace, markers...)
		}
		candidates = prep.candidates
		if prep.bridgeBody != nil {
			bridgeBody = prep.bridgeBody
		}
	}

	budget := retry.NewBudget(d.RetryBudget.Channels, d.RetryBudget.KeysPerChannel, d.RetryBudget.Total.Duration, r.opt.Now())
	if !deadline.IsZero() {
		budget.Deadline = deadline
	}

loop:
	for ci, cand := range candidates {
		release, allowed := r.opt.Breaker.Acquire(cand.Channel.ID, cand.UpstreamModel)
		if !allowed {
			*trace = append(*trace, store.RetryAttempt{
				ChannelID: cand.Channel.ID, ChannelName: cand.Channel.Name,
				Attempt: len(*trace) + 1, ErrorType: traceModelBreakerOpen,
			})
			r.metricAttempt(cand.Channel.ID, cand.UpstreamModel, traceModelBreakerOpen)
			continue
		}
		done, stop, result := func() (bool, bool, modelDispatchResult) {
			defer release()
			keysByChannel, err := r.enabledKeys()
			if err != nil {
				r.logInternalError("load enabled channel keys failed", err)
				return false, false, modelDispatchResult{}
			}
			keys := keysByChannel[cand.Channel.ID]
			if len(keys) == 0 {
				return false, false, modelDispatchResult{}
			}
			usedKeys := make(map[int64]bool)
			for ki := 1; ki <= d.RetryBudget.KeysPerChannel; ki++ {
				if !budget.Allow(ci+1, ki, r.opt.Now()) {
					return false, true, modelDispatchResult{}
				}
				preferredKeyID := int64(0)
				if stickyOK && cand.Channel.ID == sticky.ChannelID && ki == 1 {
					preferredKeyID = sticky.KeyID
				}
				key := r.opt.Pool.AcquirePreferred(cand.Channel.ID, keys, preferredKeyID)
				if key == nil || usedKeys[key.ID] {
					return false, false, modelDispatchResult{}
				}
				usedKeys[key.ID] = true
				// 上游 key 的 RPM 上限：该 key 本轮不参与调度，换下一个 key / 渠道。
				if _, ok := r.opt.KeyLimiter.AllowRPM(key.ID, key.RPMLimit); !ok {
					continue
				}
				attemptBody := bridgeBody
				if spec != nil {
					body, skip, failure := r.bridgeAttemptBody(c, spec, cand.Channel, key.ID, model, trace)
					if failure != nil {
						return true, false, *failure
					}
					if skip {
						return false, false, modelDispatchResult{}
					}
					attemptBody = body
				}
				out := r.attemptOne(c, cand, key, attemptBody, model, stream, trace, hit, override.Timeouts)
				if out == outcomeNextBridge && spec != nil {
					// 原生 Responses 上游拒绝了 input item：同渠道改用 Chat 桥接重试一次。
					bridgedBody, skip, failure := r.bridgeAttemptBody(c, spec, cand.Channel, key.ID, model, trace)
					if failure != nil {
						return true, false, *failure
					}
					if skip {
						c.Set(responsesForceBridgeKey, false)
						return false, false, modelDispatchResult{}
					}
					out = r.attemptOne(c, cand, key, bridgedBody, model, stream, trace, hit, override.Timeouts)
					// 只对当前渠道的这一次重试生效；后续候选仍按各自能力选择原生 / 桥接。
					c.Set(responsesForceBridgeKey, false)
				}
				if out == outcomeDone {
					return true, false, modelDispatchResult{done: true, status: c.Writer.Status()}
				}
				if out == outcomeNextChannel {
					return false, false, modelDispatchResult{}
				}
			}
			return false, false, modelDispatchResult{}
		}()
		if done {
			return result
		}
		if stop {
			break loop
		}
	}
	return modelDispatchResult{}
}

func filterChannelsByIDAndModel(channels []*store.Channel, model string, protocols []string, ids []int64) []*store.Channel {
	byID := make(map[int64]*store.Channel, len(channels))
	for _, ch := range channels {
		byID[ch.ID] = ch
	}
	out := make([]*store.Channel, 0, len(ids))
	for _, id := range ids {
		if ch, ok := byID[id]; ok && router.SupportsModel(ch, model) && router.SupportsAnyProtocol(ch, protocols) {
			out = append(out, ch)
		}
	}
	return out
}

func errorKind(errType string) string {
	switch errType {
	case "quota_exceeded":
		return "insufficient_quota"
	case traceModelBreakerOpen:
		return "server_error"
	}
	return "invalid_request_error"
}
