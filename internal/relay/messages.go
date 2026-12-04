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
	"evergate/internal/store"
)

const (
	messagesProtocol        = "messages"
	messagesNativeKey       = "evergate.messages_native"
	messagesOriginalBodyKey = "evergate.messages_original_body"
	messagesCountTokensKey  = "evergate.messages_count_tokens"
	// defaultAnthropicVersion 在客户端未携带 anthropic-version 时使用官方稳定版本头。
	defaultAnthropicVersion = "2023-06-01"
)

// messagesUpstreamPath 返回原生 Messages 的上游路径：渠道显式配置且合法（以 / 开头、无 query / fragment）时用之，
// 否则回退 Anthropic 官方的 /v1/messages。管理台写入时已校验，这里是转发层最后一道防线。
func messagesUpstreamPath(ch *store.Channel) string {
	p := strings.TrimSpace(ch.MessagesPath)
	if p == "" || !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "?#") {
		return "/v1/messages"
	}
	return p
}

// HandleMessages 处理 Anthropic Messages 原生入口：声明能力的渠道 M→M 透传，
// 其余渠道在 dispatch 阶段回落到 Chat Completions 桥接。
func (r *Relay) HandleMessages(c *gin.Context) {
	r.handleMessages(c, false)
}

// HandleMessagesCountTokens 处理 Anthropic count_tokens；只有原生渠道能提供准确计数。
func (r *Relay) HandleMessagesCountTokens(c *gin.Context) {
	r.handleMessages(c, true)
}

func (r *Relay) handleMessages(c *gin.Context, countTokens bool) {
	start := r.opt.Now()
	hit := &hitRecord{}
	req := r.beginRequest(c, "messages")
	defer req.end()
	c.Set("evergate.protocol", messagesProtocol)
	if countTokens {
		c.Set(messagesCountTokensKey, true)
	}

	body, err := readRelayRequestBody(c)
	if err != nil {
		status, errType, message := requestBodyReadError(err)
		r.recordRequestMetrics(c, status, errType)
		writeOpenAIError(c, status, errType, errType, message)
		req.setResult(nil, status, errType, message)
		return
	}
	if _, _, ok := parseChatRequest(body); !ok {
		r.recordRequestMetrics(c, http.StatusBadRequest, "invalid_request_error")
		const msg = "request body must be a JSON object with a model field"
		writeOpenAIError(c, http.StatusBadRequest, "invalid_request_error", "invalid_request_error", msg)
		req.setResult(nil, http.StatusBadRequest, "invalid_request_error", msg)
		return
	}
	_ = c.Request.Body.Close()
	c.Request.Body = io.NopCloser(bytes.NewReader(body))
	setMessagesOriginalBody(c, body)

	trace, status, errType, errMsg := r.dispatch(c, hit)
	r.finishRequest(c, start, hit, trace, status, errType, errMsg)
	req.setResult(trace, status, errType, errMsg)
}

func setMessagesOriginalBody(c *gin.Context, body []byte) {
	c.Set(messagesOriginalBodyKey, body)
}

func messagesOriginalBody(c *gin.Context) []byte {
	value, _ := c.Get(messagesOriginalBodyKey)
	body, _ := value.([]byte)
	return body
}

func isMessagesRequest(c *gin.Context) bool {
	value, _ := c.Get("evergate.protocol")
	protocol, _ := value.(string)
	return protocol == messagesProtocol
}

func isMessagesNative(c *gin.Context) bool {
	value, _ := c.Get(messagesNativeKey)
	native, _ := value.(bool)
	return native
}

func isMessagesCountTokens(c *gin.Context) bool {
	value, _ := c.Get(messagesCountTokensKey)
	count, _ := value.(bool)
	return count
}

func filterAnthropicNative(candidates []router.Candidate) []router.Candidate {
	out := make([]router.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Channel.SupportsAnthropic {
			out = append(out, candidate)
		}
	}
	return out
}

// isJSONNull 判断 RawMessage 是否为 JSON null。
func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}

// chatMessageText 读取 Chat 响应 message.content 的文本：字符串直接返回，数组只取 text / output_text part。
func chatMessageText(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || isJSONNull(raw) {
		return "", nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, nil
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err != nil {
		return "", fmt.Errorf("unsupported upstream response content format")
	}
	var sb strings.Builder
	for _, part := range parts {
		if part.Type != "text" && part.Type != "output_text" {
			continue
		}
		sb.WriteString(part.Text)
	}
	return sb.String(), nil
}

// writeMessagesUpstreamError 把 Anthropic 错误体转换为 EverGate 统一的 OpenAI 错误格式。
func writeMessagesUpstreamError(c *gin.Context, status int, body []byte, secret string) {
	var wire struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &wire)
	message := strings.TrimSpace(redactCredentials(wire.Error.Message, secret))
	if message == "" {
		message = upstreamErrorMessage(status, body, secret)
	}
	code := redactCredentials(wire.Error.Type, secret)
	if code == "" {
		code = "upstream_error"
	}
	kind := "invalid_request_error"
	if status >= http.StatusInternalServerError {
		kind = "server_error"
	}
	writeOpenAIError(c, status, kind, code, message)
}
