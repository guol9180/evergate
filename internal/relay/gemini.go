package relay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"evergate/internal/router"
)

const (
	geminiProtocol        = "gemini"
	geminiNativeKey       = "evergate.gemini_native"
	geminiOriginalBodyKey = "evergate.gemini_original_body"
	geminiMethodKey       = "evergate.gemini_method"

	geminiMethodGenerate = "generateContent"
	geminiMethodStream   = "streamGenerateContent"
	geminiMethodCount    = "countTokens"
)

// RejectQueryKey 禁止 Gemini 的 ?key= 鉴权，避免下游 key 进入访问日志。
func RejectQueryKey() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Query("key") != "" {
			writeOpenAIError(c, http.StatusBadRequest, "invalid_request_error", "api_key_in_query",
				"Gemini API key must be sent via x-goog-api-key; query parameter key is not allowed")
			c.Abort()
			return
		}
		c.Next()
	}
}

// HandleGemini 处理 Gemini 原生入口；模型来自路径，body 不携带 model。
func (r *Relay) HandleGemini(c *gin.Context) {
	start := r.opt.Now()
	hit := &hitRecord{}
	req := r.beginRequest(c, "gemini")
	defer req.end()
	c.Set("evergate.protocol", geminiProtocol)

	model, method, err := parseGeminiAction(c.Param("action"))
	if err != nil {
		r.recordRequestMetrics(c, http.StatusBadRequest, "invalid_request_error")
		const msg = "invalid Gemini request path"
		writeOpenAIError(c, http.StatusBadRequest, "invalid_request_error", "invalid_gemini_path", msg)
		req.setResult(nil, http.StatusBadRequest, "invalid_request_error", msg)
		return
	}
	c.Set(geminiMethodKey, method)

	body, err := readRelayRequestBody(c)
	if err != nil {
		status, errType, message := requestBodyReadError(err)
		r.recordRequestMetrics(c, status, errType)
		writeOpenAIError(c, status, errType, errType, message)
		req.setResult(nil, status, errType, message)
		return
	}
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(body, &wire); err != nil {
		r.recordRequestMetrics(c, http.StatusBadRequest, "invalid_request_error")
		const msg = "request body must be a valid JSON object"
		writeOpenAIError(c, http.StatusBadRequest, "invalid_request_error", "invalid_request_error", msg)
		req.setResult(nil, http.StatusBadRequest, "invalid_request_error", msg)
		return
	}
	setGeminiOriginalBody(c, body)

	dispatchBody, err := geminiDispatchBody(body, model, method)
	if err != nil {
		r.recordRequestMetrics(c, http.StatusBadRequest, "invalid_request_error")
		r.logInternalError("rebuild gemini request body failed", err)
		const msg = "failed to rebuild Gemini request body"
		writeOpenAIError(c, http.StatusBadRequest, "invalid_request_error", "invalid_request_body", msg)
		req.setResult(nil, http.StatusBadRequest, "invalid_request_error", msg)
		return
	}
	_ = c.Request.Body.Close()
	c.Request.Body = io.NopCloser(bytes.NewReader(dispatchBody))

	trace, status, errType, errMsg := r.dispatch(c, hit)
	r.finishRequest(c, start, hit, trace, status, errType, errMsg)
	req.setResult(trace, status, errType, errMsg)
}

func geminiDispatchBody(body []byte, model, method string) ([]byte, error) {
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, err
	}
	modelJSON, _ := json.Marshal(model)
	streamJSON, _ := json.Marshal(method == geminiMethodStream)
	wire["model"] = modelJSON
	wire["stream"] = streamJSON
	return json.Marshal(wire)
}

func parseGeminiAction(action string) (model, method string, err error) {
	path := strings.TrimPrefix(action, "/")
	index := strings.LastIndex(path, ":")
	if index <= 0 || index == len(path)-1 {
		return "", "", fmt.Errorf("path must look like /v1beta/models/{model}:generateContent")
	}
	model = strings.TrimPrefix(path[:index], "models/")
	method = path[index+1:]
	switch method {
	case geminiMethodGenerate, geminiMethodStream, geminiMethodCount:
		return model, method, nil
	default:
		return "", "", fmt.Errorf("unsupported Gemini method %q", method)
	}
}

type geminiUsage struct {
	PromptTokenCount          int64 `json:"promptTokenCount,omitempty"`
	CandidatesTokenCount      int64 `json:"candidatesTokenCount,omitempty"`
	ThoughtsTokenCount        int64 `json:"thoughtsTokenCount,omitempty"`
	ToolUsePromptTokenCount   int64 `json:"toolUsePromptTokenCount,omitempty"`
	TotalTokenCount           int64 `json:"totalTokenCount,omitempty"`
	CachedContentTokenCount   int64 `json:"cachedContentTokenCount,omitempty"`
	PromptTokenCountSnake     int64 `json:"prompt_token_count,omitempty"`
	CandidatesTokenCountSnake int64 `json:"candidates_token_count,omitempty"`
	ThoughtsTokenCountSnake   int64 `json:"thoughts_token_count,omitempty"`
	ToolUsePromptTokenSnake   int64 `json:"tool_use_prompt_token_count,omitempty"`
	TotalTokenCountSnake      int64 `json:"total_token_count,omitempty"`
	CachedContentTokenSnake   int64 `json:"cached_content_token_count,omitempty"`
}

// normalize 输出归一化用量。Gemini 的 promptTokenCount 已含 cachedContentTokenCount（缓存部分是输入的子集）。
func (u geminiUsage) normalize() normalizedUsage {
	prompt := firstPositive(u.PromptTokenCount, u.PromptTokenCountSnake) +
		firstPositive(u.ToolUsePromptTokenCount, u.ToolUsePromptTokenSnake)
	completion := firstPositive(u.CandidatesTokenCount, u.CandidatesTokenCountSnake) +
		firstPositive(u.ThoughtsTokenCount, u.ThoughtsTokenCountSnake)
	total := firstPositive(u.TotalTokenCount, u.TotalTokenCountSnake)
	cached := firstPositive(u.CachedContentTokenCount, u.CachedContentTokenSnake)
	return normalizedUsage{Prompt: prompt, CacheRead: cached, Completion: completion, Total: total}
}

func parseGeminiUsage(data []byte, hit *hitRecord) {
	var wire struct {
		UsageMetadata      *geminiUsage `json:"usageMetadata"`
		UsageMetadataSnake *geminiUsage `json:"usage_metadata"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return
	}
	usage := wire.UsageMetadata
	if usage == nil {
		usage = wire.UsageMetadataSnake
	}
	if usage == nil {
		return
	}
	mergeUsage(usage.normalize(), hit)
}

func setGeminiOriginalBody(c *gin.Context, body []byte) {
	c.Set(geminiOriginalBodyKey, body)
}

func geminiOriginalBody(c *gin.Context) []byte {
	value, _ := c.Get(geminiOriginalBodyKey)
	body, _ := value.([]byte)
	return body
}

func isGeminiRequest(c *gin.Context) bool {
	value, _ := c.Get("evergate.protocol")
	protocol, _ := value.(string)
	return protocol == geminiProtocol
}

func isGeminiNative(c *gin.Context) bool {
	value, _ := c.Get(geminiNativeKey)
	native, _ := value.(bool)
	return native
}

func geminiMethod(c *gin.Context) string {
	value, _ := c.Get(geminiMethodKey)
	method, _ := value.(string)
	return method
}

func isGeminiCountTokens(c *gin.Context) bool {
	return geminiMethod(c) == geminiMethodCount
}

func filterGeminiNative(candidates []router.Candidate) []router.Candidate {
	out := make([]router.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Channel.SupportsGemini {
			out = append(out, candidate)
		}
	}
	return out
}

// writeGeminiUpstreamError 把 Gemini 错误体转换为 EverGate 统一的 OpenAI 错误格式。
func writeGeminiUpstreamError(c *gin.Context, status int, body []byte, secret string) {
	var wire struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &wire)
	message := strings.TrimSpace(redactCredentials(wire.Error.Message, secret))
	if message == "" {
		message = upstreamErrorMessage(status, body, secret)
	}
	code := redactCredentials(wire.Error.Status, secret)
	if code == "" {
		code = "upstream_error"
	}
	kind := "invalid_request_error"
	if status >= http.StatusInternalServerError {
		kind = "server_error"
	}
	writeOpenAIError(c, status, kind, code, message)
}

// geminiUpstreamPath 返回原生上游路径；模型位于路径而非 body。
func geminiUpstreamPath(channelBase, upstreamModel string) string {
	return strings.TrimSuffix(channelBase, "/") + "/v1beta/models/" + upstreamModel + ":"
}

func geminiRequestURL(channelBase, upstreamModel, method string) string {
	base := geminiUpstreamPath(channelBase, upstreamModel) + method
	if method == geminiMethodStream {
		return base + "?alt=sse"
	}
	return base
}

func geminiErrorFrame(message string) []byte {
	payload, _ := json.Marshal(map[string]any{
		"error": map[string]any{
			"code":    http.StatusBadGateway,
			"message": message,
			"status":  "INTERNAL",
		},
	})
	return append(append([]byte("data: "), payload...), '\n', '\n')
}
