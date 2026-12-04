package relay

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"evergate/internal/router"
	"evergate/internal/store"
)

// bridgeSpec 描述一种非 OpenAI Chat 协议在分派时需要做的桥接动作。
// 协议之间的差异全部收敛在这张表里，dispatchModel 只按表执行，
// 避免每种协议各写一遍结构相同的候选偏好、桥接体缓存与失败分支。
type bridgeSpec struct {
	// match 判断当前请求是否属于该协议；同一请求最多命中一项。
	match func(*gin.Context) bool
	// protocols 列出本次请求可接收的渠道协议（按优先级）：Chat 只收 chat；Responses 先 responses 再 chat 回退。
	protocols []string
	// prepare 在路由前写入协议原始请求体等一次性状态。
	prepare func(c *gin.Context, body []byte)
	// nativeKey 标记本次尝试是否走原生协议，供响应转换阶段读取。
	nativeKey    string
	originalBody func(*gin.Context) []byte

	// 桥接体缓存三件套：进入分派时清空，命中原生渠道时不用，回退到 chat 时写入。
	clearBridge func(*gin.Context)
	bridgeBody  func(*gin.Context) ([]byte, bool)
	setBridge   func(*gin.Context, []byte)

	// convert 把协议原始请求转换为 OpenAI Chat 请求；协议附带的 context 状态由实现自行写入。
	convert func(c *gin.Context, body []byte, model string) ([]byte, error)

	preferNative func([]router.Candidate) []router.Candidate
	anyNative    func([]router.Candidate) bool
	supports     func(*store.Channel) bool

	// countTokens / onlyNative / nativeErr* 约束只能走原生渠道的计次请求。
	countTokens       func(*gin.Context) bool
	onlyNative        func([]router.Candidate) []router.Candidate
	nativeErrType     string
	nativeErrMsg      string
	countTokensErrMsg string
	nativeRequired    func(body []byte) bool
	skipOnConvertFail bool
	convertErrType    string
}

var bridgeSpecs = []bridgeSpec{
	{
		match:        isResponsesRequest,
		protocols:    []string{store.ProtocolResponses, store.ProtocolChat},
		prepare:      setResponsesOriginalBody,
		nativeKey:    responsesNativeKey,
		originalBody: responsesOriginalBody,
		clearBridge:  clearResponsesBridgeBody,
		bridgeBody:   responsesBridgeBody,
		setBridge:    setResponsesBridgeBody,
		convert: func(c *gin.Context, body []byte, _ string) ([]byte, error) {
			converted, registry, err := responsesToChat(body)
			if err != nil {
				return nil, err
			}
			c.Set(responsesToolIdentitiesKey, registry)
			return converted, nil
		},
		preferNative:   preferResponsesNative,
		anyNative:      anyResponsesNative,
		supports:       func(ch *store.Channel) bool { return ch.SupportsResponses },
		nativeRequired: responsesNeedsNativeBridge,
		// Responses 桥接失败只影响当前渠道，其余渠道（含原生渠道）仍可尝试。
		skipOnConvertFail: true,
		convertErrType:    "responses_bridge",
	},
}

func bridgeSpecFor(c *gin.Context) *bridgeSpec {
	for i := range bridgeSpecs {
		if bridgeSpecs[i].match(c) {
			return &bridgeSpecs[i]
		}
	}
	if isMessagesRequest(c) {
		return messagesNativeSpec
	}
	if isGeminiRequest(c) {
		return geminiNativeSpec
	}
	return nil
}

// requestProtocols 返回本次请求可接收的渠道协议；Chat 请求没有 spec，只收 Chat 渠道。
func requestProtocols(c *gin.Context) []string {
	if spec := bridgeSpecFor(c); spec != nil {
		return spec.protocols
	}
	return []string{store.ProtocolChat}
}

// messagesNativeSpec / geminiNativeSpec：Anthropic Messages 与 Gemini 只做原生直连（AGENTS 通用规范 6）。
// 没有 convert 路径：候选只保留声明了对应原生能力的渠道，无候选时返回稳定错误码。
var messagesNativeSpec = &bridgeSpec{
	match:             isMessagesRequest,
	protocols:         []string{store.ProtocolAnthropic},
	nativeKey:         messagesNativeKey,
	originalBody:      messagesOriginalBody,
	clearBridge:       func(*gin.Context) {},
	supports:          func(ch *store.Channel) bool { return ch.SupportsAnthropic },
	onlyNative:        filterAnthropicNative,
	countTokens:       isMessagesCountTokens,
	nativeErrType:     "messages_native_required",
	nativeErrMsg:      "Anthropic Messages requests require a channel with native Messages support; add a Messages profile channel instead of bridging",
	countTokensErrMsg: "count_tokens can only be routed to channels with native Anthropic support",
}

var geminiNativeSpec = &bridgeSpec{
	match:             isGeminiRequest,
	protocols:         []string{store.ProtocolGemini},
	nativeKey:         geminiNativeKey,
	originalBody:      geminiOriginalBody,
	clearBridge:       func(*gin.Context) {},
	supports:          func(ch *store.Channel) bool { return ch.SupportsGemini },
	onlyNative:        filterGeminiNative,
	countTokens:       isGeminiCountTokens,
	nativeErrType:     "gemini_native_required",
	nativeErrMsg:      "Gemini requests require a channel with native Gemini support; add a Gemini profile channel instead of bridging",
	countTokensErrMsg: "countTokens can only be routed to channels with native Gemini support",
}

type bridgePrep struct {
	candidates     []router.Candidate
	bridgeBody     []byte
	nativeRequired bool
	failure        *modelDispatchResult
}

// prepareBridge 把候选渠道调整为优先原生，并在没有原生渠道时预先产出 chat 桥接体。
func (r *Relay) prepareBridge(c *gin.Context, spec *bridgeSpec, candidates []router.Candidate, body []byte, model string) bridgePrep {
	if spec.prepare != nil {
		spec.prepare(c, body)
	}
	spec.clearBridge(c)
	prep := bridgePrep{candidates: candidates}
	if spec.preferNative != nil {
		prep.candidates = spec.preferNative(prep.candidates)
	}
	if spec.onlyNative != nil && spec.convert == nil {
		// 仅原生协议：没有桥接体可退，候选必须全部声明原生能力。
		prep.candidates = spec.onlyNative(prep.candidates)
		if len(prep.candidates) == 0 {
			msg := spec.nativeErrMsg
			if spec.countTokens != nil && spec.countTokens(c) {
				msg = spec.countTokensErrMsg
			}
			prep.failure = &modelDispatchResult{status: http.StatusBadRequest, errType: spec.nativeErrType, errMsg: msg}
		}
		return prep
	}

	if spec.countTokens != nil && spec.countTokens(c) {
		prep.candidates = spec.onlyNative(prep.candidates)
		if len(prep.candidates) == 0 {
			prep.failure = &modelDispatchResult{status: http.StatusBadRequest, errType: spec.nativeErrType, errMsg: spec.nativeErrMsg}
		}
		return prep
	}
	if spec.anyNative(prep.candidates) {
		return prep
	}
	if spec.nativeRequired != nil && spec.nativeRequired(body) {
		prep.nativeRequired = true
		return prep
	}
	converted, err := spec.convert(c, spec.originalBody(c), model)
	if err != nil {
		prep.failure = &modelDispatchResult{status: http.StatusBadRequest, errType: "invalid_request_error", errMsg: err.Error()}
		return prep
	}
	spec.setBridge(c, converted)
	prep.bridgeBody = converted
	return prep
}

// bridgeAttemptBody 选出当前渠道要发送的请求体：原生渠道发协议原始体，其余渠道发 chat 桥接体。
// skip 表示桥接失败应放弃该渠道继续尝试，failure 表示直接终止本次分派。
func (r *Relay) bridgeAttemptBody(c *gin.Context, spec *bridgeSpec, ch *store.Channel, keyID int64, model string, trace *[]store.RetryAttempt) (body []byte, skip bool, failure *modelDispatchResult) {
	if spec.supports(ch) && !forceBridge(c) {
		c.Set(spec.nativeKey, true)
		return spec.originalBody(c), false, nil
	}
	converted, cached := spec.bridgeBody(c)
	if !cached {
		var err error
		converted, err = spec.convert(c, spec.originalBody(c), model)
		if err != nil {
			start := r.opt.Now()
			*trace = append(*trace, store.RetryAttempt{
				ChannelID: ch.ID, ChannelName: ch.Name, KeyID: keyID,
				Attempt: len(*trace) + 1, ErrorType: spec.convertErrType, ErrorMessage: err.Error(),
				ElapsedMS: r.opt.Now().Sub(start).Milliseconds(),
			})
			if spec.skipOnConvertFail {
				return nil, true, nil
			}
			return nil, false, &modelDispatchResult{status: http.StatusBadRequest, errType: "invalid_request_error", errMsg: err.Error()}
		}
		spec.setBridge(c, converted)
	}
	c.Set(spec.nativeKey, false)
	return converted, false, nil
}

// forceBridge 表示本次请求已确认原生 Responses 上游无法处理当前 input item，
// 同渠道后续尝试必须走 Chat 桥接。
func forceBridge(c *gin.Context) bool {
	value, exists := c.Get(responsesForceBridgeKey)
	forced, _ := value.(bool)
	return exists && forced
}
