package relay

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"evergate/internal/router"
	"evergate/internal/store"
)

const (
	messagesProtocol        = "messages"
	messagesNativeKey       = "evergate.messages_native"
	messagesOriginalBodyKey = "evergate.messages_original_body"
	messagesBridgeBodyKey   = "evergate.messages_bridge_body"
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

type messagesMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type messagesBlock struct {
	Type         string          `json:"type"`
	Text         string          `json:"text,omitempty"`
	ID           string          `json:"id,omitempty"`
	Name         string          `json:"name,omitempty"`
	Title        string          `json:"title,omitempty"`
	URL          string          `json:"url,omitempty"`
	Input        json.RawMessage `json:"input,omitempty"`
	ToolUseID    string          `json:"tool_use_id,omitempty"`
	Content      json.RawMessage `json:"content,omitempty"`
	IsError      bool            `json:"is_error,omitempty"`
	CacheControl json.RawMessage `json:"cache_control,omitempty"`
	Thinking     string          `json:"thinking,omitempty"`
	Signature    string          `json:"signature,omitempty"`
	Source       json.RawMessage `json:"source,omitempty"`
}

type messagesTool struct {
	Name         string          `json:"name"`
	Description  string          `json:"description,omitempty"`
	InputSchema  map[string]any  `json:"input_schema"`
	CacheControl json.RawMessage `json:"cache_control,omitempty"`
}

// messagesToChat 把 Messages 请求桥接为 Chat Completions。
// 策略与 R→CC 一致：改变语义的字段（thinking 启用 / cache_control）显式 400，
// 无 Chat 等价物但不损失语义的字段静默跳过，有等价物的字段映射。
func messagesToChat(body []byte) ([]byte, error) {
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, fmt.Errorf("request body must be valid JSON: %w", err)
	}
	// 只有「静默跳过会改变模型行为」的字段才显式拒绝。
	for _, key := range []string{"mcp_servers", "context_management"} {
		if raw, ok := wire[key]; ok && !isJSONNull(raw) && strings.TrimSpace(string(raw)) != "[]" {
			return nil, fmt.Errorf("messages request field %q cannot be bridged to Chat Completions; route this model to a channel with native Anthropic support", key)
		}
	}
	if raw, ok := wire["thinking"]; ok && !isJSONNull(raw) {
		var thinking struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &thinking); err != nil {
			return nil, fmt.Errorf("thinking must be an object")
		}
		// type=disabled 等价于不启用，没有语义损失；enabled / adaptive 才是无法等价表达的推理模式。
		if thinking.Type != "disabled" {
			return nil, fmt.Errorf("messages thinking.type=%q cannot be bridged to Chat Completions; route this model to a channel with native Anthropic support", thinking.Type)
		}
	}

	var req struct {
		Model         string            `json:"model"`
		MaxTokens     *int              `json:"max_tokens"`
		OutputFormat  json.RawMessage   `json:"output_format"`
		System        json.RawMessage   `json:"system"`
		Messages      []messagesMessage `json:"messages"`
		Tools         []messagesTool    `json:"tools"`
		ToolChoice    json.RawMessage   `json:"tool_choice"`
		Temperature   *float64          `json:"temperature"`
		TopP          *float64          `json:"top_p"`
		StopSequences []string          `json:"stop_sequences"`
		Stream        bool              `json:"stream"`
		Metadata      struct {
			UserID string `json:"user_id"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("request body must be valid JSON: %w", err)
	}
	if len(req.Messages) == 0 {
		return nil, fmt.Errorf("messages must not be empty")
	}

	out := map[string]any{"model": req.Model, "stream": req.Stream}
	if len(req.OutputFormat) > 0 && !isJSONNull(req.OutputFormat) {
		format, err := messagesOutputFormatToChat(req.OutputFormat)
		if err != nil {
			return nil, err
		}
		out["response_format"] = format
	}
	if req.MaxTokens != nil {
		out["max_tokens"] = *req.MaxTokens
	}
	if req.Temperature != nil {
		out["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		out["top_p"] = *req.TopP
	}
	if len(req.StopSequences) > 0 {
		out["stop"] = req.StopSequences
	}
	if req.Metadata.UserID != "" {
		out["user"] = req.Metadata.UserID
	}

	converted := make([]chatMessage, 0, len(req.Messages)+1)
	if len(req.System) > 0 && !isJSONNull(req.System) {
		text, err := messagesSystemText(req.System)
		if err != nil {
			return nil, fmt.Errorf("system: %w", err)
		}
		if text != "" {
			converted = append(converted, chatMessage{Role: "system", Content: text})
		}
	}
	for i, msg := range req.Messages {
		items, err := bridgeMessagesMessage(msg)
		if err != nil {
			return nil, fmt.Errorf("messages[%d]: %w", i, err)
		}
		converted = append(converted, items...)
	}
	out["messages"] = normalizeChatToolMessages(converted)

	if len(req.Tools) > 0 {
		tools := make([]chatTool, 0, len(req.Tools))
		for i, tool := range req.Tools {
			if hasCacheControl(tool.CacheControl) {
				return nil, fmt.Errorf("tools[%d]: cache_control cannot be bridged to Chat Completions", i)
			}
			if tool.Name == "" {
				return nil, fmt.Errorf("tools[%d]: name must not be empty", i)
			}
			parameters := tool.InputSchema
			if parameters == nil {
				parameters = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			tools = append(tools, chatTool{Type: "function", Function: chatFunction{
				Name: tool.Name, Description: tool.Description, Parameters: parameters,
			}})
		}
		out["tools"] = tools
	}
	if len(req.ToolChoice) > 0 && !isJSONNull(req.ToolChoice) {
		choice, parallel, err := messagesToolChoice(req.ToolChoice)
		if err != nil {
			return nil, err
		}
		out["tool_choice"] = choice
		if parallel != nil {
			out["parallel_tool_calls"] = *parallel
		}
	}
	return json.Marshal(out)
}

func messagesSystemText(raw json.RawMessage) (string, error) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, nil
	}
	var blocks []messagesBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return "", fmt.Errorf("must be a string or an array of content blocks")
	}
	var sb strings.Builder
	for _, block := range blocks {
		if hasCacheControl(block.CacheControl) {
			return "", fmt.Errorf("cache_control cannot be bridged to Chat Completions")
		}
		if block.Type != "text" {
			return "", fmt.Errorf("unsupported content block type %q", block.Type)
		}
		if sb.Len() > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(block.Text)
	}
	return sb.String(), nil
}

func bridgeMessagesMessage(msg messagesMessage) ([]chatMessage, error) {
	if msg.Role != "user" && msg.Role != "assistant" {
		return nil, fmt.Errorf("unsupported role %q", msg.Role)
	}
	var text string
	if json.Unmarshal(msg.Content, &text) == nil {
		return []chatMessage{{Role: msg.Role, Content: text}}, nil
	}
	var blocks []messagesBlock
	if err := json.Unmarshal(msg.Content, &blocks); err != nil {
		return nil, fmt.Errorf("content must be a string or an array of content blocks")
	}

	var parts []chatContentPart
	var calls []chatToolCall
	var toolMessages []chatMessage
	for _, block := range blocks {
		if hasCacheControl(block.CacheControl) {
			return nil, fmt.Errorf("cache_control cannot be bridged to Chat Completions")
		}
		switch block.Type {
		case "text":
			parts = append(parts, textPart(block.Text))
		case "tool_use":
			if msg.Role != "assistant" {
				return nil, fmt.Errorf("tool_use can only appear in assistant messages")
			}
			arguments := "{}"
			if len(block.Input) > 0 && !isJSONNull(block.Input) {
				arguments = string(block.Input)
			}
			calls = append(calls, chatToolCall{ID: block.ID, Type: "function", Function: chatCallFunc{
				Name: block.Name, Arguments: arguments,
			}})
		case "tool_result":
			if msg.Role != "user" {
				return nil, fmt.Errorf("tool_result can only appear in user messages")
			}
			content, err := messagesToolResultText(block.Content)
			if err != nil {
				return nil, err
			}
			if block.IsError {
				// Chat 的 tool 消息没有 is_error 标志：加显式前缀，避免模型把失败结果当成功。
				content = "[tool error] " + content
			}
			toolMessages = append(toolMessages, chatMessage{Role: "tool", ToolCallID: block.ToolUseID, Content: content})
		case "server_tool_use":
			if msg.Role != "assistant" {
				return nil, fmt.Errorf("server_tool_use can only appear in assistant messages")
			}
			// Anthropic 服务端工具（web_search 等）的调用记录：模型侧等价于一次工具调用，
			// 执行方在服务端；桥接为普通 tool_call，让后续 tool_result 能按 id 配对。
			arguments := "{}"
			if len(block.Input) > 0 && !isJSONNull(block.Input) {
				arguments = string(block.Input)
			}
			calls = append(calls, chatToolCall{ID: block.ID, Type: "function", Function: chatCallFunc{
				Name: block.Name, Arguments: arguments,
			}})
		case "web_search_tool_result", "search_result":
			if msg.Role != "user" {
				return nil, fmt.Errorf("%s can only appear in user messages", block.Type)
			}
			// 服务端工具的执行结果：按 tool_result 同样处理（有 tool_use_id 时配对，否则作为 user 文本）。
			content, err := messagesServerToolResultText(block)
			if err != nil {
				return nil, err
			}
			if block.ToolUseID != "" {
				toolMessages = append(toolMessages, chatMessage{Role: "tool", ToolCallID: block.ToolUseID, Content: content})
			} else {
				parts = append(parts, textPart(content))
			}
		case "thinking", "redacted_thinking":
			return nil, fmt.Errorf("thinking content block cannot be bridged to Chat Completions")
		case "image":
			if msg.Role != "user" {
				return nil, fmt.Errorf("image content block can only appear in user messages")
			}
			url, err := messagesImageURL(block.Source)
			if err != nil {
				return nil, err
			}
			parts = append(parts, imagePart(url))
		default:
			return nil, fmt.Errorf("messages content block type %q cannot be bridged to Chat Completions; route this model to a channel with native Anthropic support", block.Type)
		}
	}
	content := joinParts(parts)
	joined, _ := content.(string)
	if msg.Role == "assistant" {
		if len(calls) == 0 && joined == "" {
			return []chatMessage{{Role: "assistant", Content: ""}}, nil
		}
		content := any(nil)
		if joined != "" {
			content = joined
		}
		return []chatMessage{{Role: "assistant", Content: content, ToolCalls: calls}}, nil
	}
	out := append([]chatMessage(nil), toolMessages...)
	if joined != "" || len(out) == 0 {
		out = append(out, chatMessage{Role: "user", Content: content})
	}
	return out, nil
}

// messagesImageURL 把 Anthropic image block 的 source 转为 Chat 的 image_url.url：
// base64 → data URL，url → 直取；其他 source.type（如 file_id）Chat Completions 无对应形态。
func messagesImageURL(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || isJSONNull(raw) {
		return "", fmt.Errorf("image block requires source")
	}
	var source struct {
		Type      string `json:"type"`
		MediaType string `json:"media_type"`
		Data      string `json:"data"`
		URL       string `json:"url"`
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		return "", fmt.Errorf("image block source must be an object")
	}
	switch source.Type {
	case "base64":
		if source.MediaType == "" || source.Data == "" {
			return "", fmt.Errorf("image block base64 source requires media_type and data")
		}
		return "data:" + source.MediaType + ";base64," + source.Data, nil
	case "url":
		if source.URL == "" {
			return "", fmt.Errorf("image block url source requires url")
		}
		return source.URL, nil
	default:
		return "", fmt.Errorf("image block source.type %q cannot be bridged to Chat Completions", source.Type)
	}
}

func messagesToolResultText(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || isJSONNull(raw) {
		return "", nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, nil
	}
	var blocks []messagesBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return "", fmt.Errorf("tool_result.content must be a string or an array of content blocks")
	}
	var sb strings.Builder
	for _, block := range blocks {
		if hasCacheControl(block.CacheControl) {
			return "", fmt.Errorf("cache_control cannot be bridged to Chat Completions")
		}
		if block.Type != "text" {
			return "", fmt.Errorf("tool_result contains an unsupported content block type %q", block.Type)
		}
		sb.WriteString(block.Text)
	}
	return sb.String(), nil
}

// messagesServerToolResultText 把 Anthropic 服务端工具结果块文本化：
// web_search_tool_result.content 是 web_search_result_block 数组（title / url / encrypted_content）；
// search_result 块自身携带 title / url / source。Chat 没有对应形态，压缩成可读文本让模型仍能看到结果。
func messagesServerToolResultText(block messagesBlock) (string, error) {
	if block.Type == "search_result" {
		title, url := block.Title, block.URL
		if title != "" && url != "" {
			return title + "\n" + url, nil
		}
		if url != "" {
			return url, nil
		}
		if title != "" {
			return title, nil
		}
		return "", nil
	}
	if len(block.Content) == 0 || isJSONNull(block.Content) {
		return "", nil
	}
	var text string
	if json.Unmarshal(block.Content, &text) == nil {
		return text, nil
	}
	var results []struct {
		Type             string `json:"type"`
		Title            string `json:"title"`
		URL              string `json:"url"`
		EncryptedContent string `json:"encrypted_content"`
		Text             string `json:"text"`
	}
	if err := json.Unmarshal(block.Content, &results); err != nil {
		var single struct {
			Type             string `json:"type"`
			Title            string `json:"title"`
			URL              string `json:"url"`
			EncryptedContent string `json:"encrypted_content"`
		}
		if err2 := json.Unmarshal(block.Content, &single); err2 != nil {
			return "", fmt.Errorf("%s.content must be an object or an array of result blocks", block.Type)
		}
		results = append(results, struct {
			Type             string `json:"type"`
			Title            string `json:"title"`
			URL              string `json:"url"`
			EncryptedContent string `json:"encrypted_content"`
			Text             string `json:"text"`
		}{single.Type, single.Title, single.URL, single.EncryptedContent, ""})
	}
	var sb strings.Builder
	for _, r := range results {
		if r.Title != "" {
			sb.WriteString(r.Title)
			sb.WriteString("\n")
		}
		if r.URL != "" {
			sb.WriteString(r.URL)
			sb.WriteString("\n")
		}
		if r.Text != "" {
			sb.WriteString(r.Text)
			sb.WriteString("\n")
		}
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// messagesOutputFormatToChat 把 Anthropic output_format 映射为 Chat response_format。
func messagesOutputFormatToChat(raw json.RawMessage) (any, error) {
	var format struct {
		Type   string          `json:"type"`
		Schema json.RawMessage `json:"schema"`
	}
	if err := json.Unmarshal(raw, &format); err != nil {
		return nil, fmt.Errorf("output_format must be an object")
	}
	switch format.Type {
	case "json_schema":
		var schema any
		if len(format.Schema) == 0 || isJSONNull(format.Schema) {
			return nil, fmt.Errorf("output_format of type json_schema requires a schema")
		}
		if err := json.Unmarshal(format.Schema, &schema); err != nil {
			return nil, fmt.Errorf("output_format.schema must be a JSON object: %w", err)
		}
		return map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name": "response", "strict": true, "schema": schema,
			},
		}, nil
	case "json_object":
		return map[string]any{"type": "json_object"}, nil
	case "", "text":
		return nil, nil
	default:
		return nil, fmt.Errorf("unsupported Messages output_format.type %q", format.Type)
	}
}

func messagesToolChoice(raw json.RawMessage) (any, *bool, error) {
	var choice struct {
		Type                   string `json:"type"`
		Name                   string `json:"name"`
		DisableParallelToolUse *bool  `json:"disable_parallel_tool_use"`
	}
	if err := json.Unmarshal(raw, &choice); err != nil {
		return nil, nil, fmt.Errorf("tool_choice must be an object")
	}
	var parallel *bool
	if choice.DisableParallelToolUse != nil {
		value := !*choice.DisableParallelToolUse
		parallel = &value
	}
	switch choice.Type {
	case "auto":
		return "auto", parallel, nil
	case "any":
		return "required", parallel, nil
	case "none":
		return "none", parallel, nil
	case "tool":
		if choice.Name == "" {
			return nil, nil, fmt.Errorf("tool_choice.name must not be empty")
		}
		return map[string]any{"type": "function", "function": map[string]any{"name": choice.Name}}, parallel, nil
	default:
		return nil, nil, fmt.Errorf("unsupported tool_choice.type %q", choice.Type)
	}
}

// convertChatCompletionToMessages 把 Chat Completions 非流式响应桥接为 Messages 响应。
func convertChatCompletionToMessages(body []byte, model string, now time.Time) ([]byte, error) {
	var wire struct {
		Choices []struct {
			Message struct {
				Content   json.RawMessage `json:"content"`
				Refusal   json.RawMessage `json:"refusal"`
				ToolCalls []chatToolCall  `json:"tool_calls"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage *usageWire `json:"usage"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, fmt.Errorf("failed to parse upstream response: %w", err)
	}
	if len(wire.Choices) == 0 {
		return nil, fmt.Errorf("upstream response is missing choices")
	}
	choice := wire.Choices[0]
	text, err := chatMessageText(choice.Message.Content)
	if err != nil {
		return nil, err
	}
	refusal := responsesRefusalText(choice.Message.Refusal)
	blocks := make([]map[string]any, 0, 1+len(choice.Message.ToolCalls))
	if strings.TrimSpace(text) != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": text})
	}
	if refusal != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": refusal})
	}
	for i, call := range choice.Message.ToolCalls {
		id := call.ID
		if id == "" {
			id = fmt.Sprintf("toolu_eg_%d", i+1)
		}
		blocks = append(blocks, map[string]any{
			"type": "tool_use", "id": id, "name": call.Function.Name,
			"input": messagesToolInput(call.Function.Arguments),
		})
	}
	// 回写给 Anthropic 客户端的 usage 遵循 Anthropic 口径：input_tokens 不含缓存读写。
	usage := map[string]int64{"input_tokens": 0, "output_tokens": 0}
	if wire.Usage != nil {
		n := wire.Usage.normalize()
		usage["input_tokens"] = n.regularInput()
		usage["output_tokens"] = n.Completion
		if n.CacheRead > 0 {
			usage["cache_read_input_tokens"] = n.CacheRead
		}
	}
	response := map[string]any{
		"id": anthropicMessageID(now), "type": "message", "role": "assistant",
		"model": model, "content": blocks,
		"stop_reason": messagesStopReasonWithRefusal(choice.FinishReason, refusal != ""), "stop_sequence": nil,
		"usage": usage,
	}
	return json.Marshal(response)
}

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
		// 与流式桥接口径一致：只取文本，非文本 part（图片等）跳过而不是让整请求失败
		if part.Type != "text" && part.Type != "output_text" {
			continue
		}
		sb.WriteString(part.Text)
	}
	return sb.String(), nil
}

func messagesToolInput(arguments string) any {
	if strings.TrimSpace(arguments) == "" {
		return map[string]any{}
	}
	var input any
	if err := json.Unmarshal([]byte(arguments), &input); err == nil && input != nil {
		return input
	}
	return map[string]any{"raw_arguments": arguments}
}

func messagesStopReason(reason string) string {
	switch reason {
	case "length":
		return "max_tokens"
	case "tool_calls", "function_call":
		return "tool_use"
	default:
		return "end_turn"
	}
}

// messagesStopReasonWithRefusal：上游给出 refusal 时 Anthropic 的口径是 stop_reason=refusal。
func messagesStopReasonWithRefusal(reason string, refused bool) string {
	if refused {
		return "refusal"
	}
	return messagesStopReason(reason)
}

func anthropicMessageID(now time.Time) string {
	var buf [12]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return "msg_" + hex.EncodeToString(buf[:])
	}
	return fmt.Sprintf("msg_%x", now.UnixNano())
}

func hasCacheControl(raw json.RawMessage) bool {
	return len(raw) > 0 && !isJSONNull(raw)
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}

func setMessagesOriginalBody(c *gin.Context, body []byte) {
	c.Set(messagesOriginalBodyKey, body)
}

func messagesOriginalBody(c *gin.Context) []byte {
	value, _ := c.Get(messagesOriginalBodyKey)
	body, _ := value.([]byte)
	return body
}

func setMessagesBridgeBody(c *gin.Context, body []byte) {
	c.Set(messagesBridgeBodyKey, body)
}

func messagesBridgeBody(c *gin.Context) ([]byte, bool) {
	value, ok := c.Get(messagesBridgeBodyKey)
	if !ok {
		return nil, false
	}
	body, _ := value.([]byte)
	return body, body != nil
}

func clearMessagesBridgeBody(c *gin.Context) {
	c.Set(messagesBridgeBodyKey, []byte(nil))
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

func anyAnthropicNative(candidates []router.Candidate) bool {
	for _, candidate := range candidates {
		if candidate.Channel.SupportsAnthropic {
			return true
		}
	}
	return false
}

func preferAnthropicNative(candidates []router.Candidate) []router.Candidate {
	out := append([]router.Candidate(nil), candidates...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			leftNative, rightNative := out[j-1].Channel.SupportsAnthropic, out[j].Channel.SupportsAnthropic
			if !leftNative && rightNative {
				out[j-1], out[j] = out[j], out[j-1]
			}
		}
	}
	return out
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
