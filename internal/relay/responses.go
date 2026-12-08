package relay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"evergate/internal/router"

	"github.com/gin-gonic/gin"
)

const responsesProtocol = "responses"
const responsesToolIdentitiesKey = "evergate.responses_tool_identities"
const responsesNativeKey = "evergate.responses_native"
const responsesOriginalBodyKey = "evergate.responses_original_body"
const responsesBridgeBodyKey = "evergate.responses_bridge_body"

// responsesForceBridgeKey 在一次请求内记住「原生 Responses 上游拒绝了 input item」，
// 同渠道后续尝试改用 Chat 桥接。
const responsesForceBridgeKey = "evergate.responses_force_bridge"

type responsesToolIdentity struct {
	Name         string
	Namespace    string
	Custom       bool
	UpstreamName string
	// SourceType 是客户端声明的原始工具类型（local_shell / shell / apply_patch），
	// 响应侧据此还原为对应的 Responses item 类型；空表示 function / custom。
	SourceType string
}

type responsesParsedInput struct {
	Items           []responsesInputItem
	AdditionalTools []responsesTool
	ReasoningEffort string
}

type responsesToolRegistry struct {
	byUpstream         map[string]responsesToolIdentity
	upstreamByOriginal map[string]string
	used               map[string]bool
	// echo 是客户端请求里需要在合成响应中原样回显的字段（官方 Response 对象必填）。
	echo responsesEcho
}

// responsesEcho 是官方 Response 对象要求必填、且应与请求一致的顶层字段。
type responsesEcho struct {
	Instructions      string
	Tools             json.RawMessage
	ToolChoice        json.RawMessage
	ParallelToolCalls *bool
	Metadata          json.RawMessage
	Temperature       *float64
	TopP              *float64
	Reasoning         json.RawMessage
}

type responsesInputItem struct {
	Type      string                     `json:"type"`
	ID        string                     `json:"id"`
	Role      string                     `json:"role"`
	CallID    string                     `json:"call_id"`
	Name      string                     `json:"name"`
	Namespace string                     `json:"namespace"`
	Arguments string                     `json:"arguments"`
	Input     string                     `json:"input"`
	Content   json.RawMessage            `json:"content"`
	Output    json.RawMessage            `json:"output"`
	Tools     []responsesTool            `json:"tools"`
	Reasoning map[string]json.RawMessage `json:"reasoning"`
}

type responsesTextPart struct {
	Type     string          `json:"type"`
	Text     string          `json:"text"`
	Refusal  string          `json:"refusal"`
	ImageURL json.RawMessage `json:"image_url"`
	FileID   string          `json:"file_id"`
	Detail   string          `json:"detail"`
}

type responsesTool struct {
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Strict      *bool           `json:"strict"`
	Parameters  map[string]any  `json:"parameters"`
	Tools       []responsesTool `json:"tools"`
	External    *bool           `json:"external_web_access"`
	Async       *bool           `json:"async"`
	Format      json.RawMessage `json:"format"`
	DeferLoad   *bool           `json:"defer_loading"`
	Callers     []string        `json:"allowed_callers"`
}

type responsesRequest struct {
	Model             string                     `json:"model"`
	Instructions      string                     `json:"instructions"`
	Input             json.RawMessage            `json:"input"`
	Tools             []responsesTool            `json:"tools"`
	ToolChoice        any                        `json:"tool_choice"`
	ParallelToolCalls *bool                      `json:"parallel_tool_calls"`
	MaxOutputTokens   *int                       `json:"max_output_tokens"`
	Temperature       *float64                   `json:"temperature"`
	TopP              *float64                   `json:"top_p"`
	Stream            bool                       `json:"stream"`
	Reasoning         map[string]json.RawMessage `json:"reasoning"`
	Store             *bool                      `json:"store"`
	Include           []string                   `json:"include"`
	PromptCacheKey    string                     `json:"prompt_cache_key"`
	// StreamOptions.include_usage 映射为 Chat Completions 的 stream_options（Codex 默认会发）。
	StreamOptions *struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
	Text *struct {
		Verbosity string          `json:"verbosity"`
		Format    json.RawMessage `json:"format"`
	} `json:"text"`
	Metadata       map[string]any    `json:"metadata"`
	ClientMetadata map[string]string `json:"client_metadata"`
}

type chatRequest struct {
	Model             string             `json:"model"`
	Messages          []chatMessage      `json:"messages"`
	Tools             []chatTool         `json:"tools,omitempty"`
	ToolChoice        any                `json:"tool_choice,omitempty"`
	ParallelToolCalls *bool              `json:"parallel_tool_calls,omitempty"`
	MaxTokens         *int               `json:"max_tokens,omitempty"`
	Temperature       *float64           `json:"temperature,omitempty"`
	TopP              *float64           `json:"top_p,omitempty"`
	ResponseFormat    json.RawMessage    `json:"response_format,omitempty"`
	Stream            bool               `json:"stream"`
	StreamOptions     *chatStreamOptions `json:"stream_options,omitempty"`
	ReasoningEffort   string             `json:"reasoning_effort,omitempty"`
	Verbosity         string             `json:"verbosity,omitempty"`
}

type chatStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type chatMessage struct {
	Role       string         `json:"role"`
	Content    any            `json:"content,omitempty"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
	// ToolName 仅用于工具配对修复，不进入上游请求体。
	ToolName string `json:"-"`
}

// chatContentPart 是 Chat Completions 的多模态 content 数组元素；三条入站桥接共用，
// 中间格式只认 OpenAI 形态：文本与 image_url（data URL / http(s) / file_id: 前缀）。
type chatContentPart struct {
	Type     string        `json:"type"`
	Text     string        `json:"text,omitempty"`
	ImageURL *chatImageURL `json:"image_url,omitempty"`
}

type chatImageURL struct {
	URL    string `json:"url"`
	Detail string `json:"detail,omitempty"`
}

func textPart(text string) chatContentPart {
	return chatContentPart{Type: "text", Text: text}
}

// joinParts 全文本时退回 string（与改前输出形态字节级一致），否则给 content 数组。
func joinParts(parts []chatContentPart) any {
	for i := range parts {
		if parts[i].Type != "text" {
			return parts
		}
	}
	var sb strings.Builder
	for _, part := range parts {
		sb.WriteString(part.Text)
	}
	return sb.String()
}

type chatTool struct {
	Type     string       `json:"type"`
	Function chatFunction `json:"function"`
}

type chatFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Strict      *bool          `json:"strict,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type chatToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function chatCallFunc `json:"function"`
}

type chatCallFunc struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// HandleResponses 处理 OpenAI Responses API：Responses 能力渠道原生透传，
// 其余渠道在 dispatch 阶段回落到 Chat Completions 桥接。
func (r *Relay) HandleResponses(c *gin.Context) {
	start := r.opt.Now()
	hit := &hitRecord{}
	req := r.beginRequest(c, "responses")
	defer req.end()
	c.Set("evergate.protocol", responsesProtocol)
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
	c.Request.Body = io.NopCloser(strings.NewReader(string(body)))
	setResponsesOriginalBody(c, body)

	trace, status, errType, errMsg := r.dispatch(c, hit)
	r.finishRequest(c, start, hit, trace, status, errType, errMsg)
	req.setResult(trace, status, errType, errMsg)
}

func responsesToChat(body []byte) ([]byte, *responsesToolRegistry, error) {
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, nil, fmt.Errorf("request body must be valid JSON: %w", err)
	}
	var req responsesRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, nil, fmt.Errorf("request body must be valid JSON: %w", err)
	}
	if req.Model == "" {
		return nil, nil, fmt.Errorf("model must not be empty")
	}
	out := chatRequest{
		Model:             req.Model,
		ParallelToolCalls: req.ParallelToolCalls, MaxTokens: req.MaxOutputTokens,
		Temperature: req.Temperature, TopP: req.TopP, Stream: req.Stream,
	}
	// text.format 是结构化输出声明：不映射等于静默丢语义。text 变体没有约束，跳过。
	if req.Text != nil && len(req.Text.Format) > 0 && !isJSONNull(req.Text.Format) {
		format, err := responsesTextFormatToChat(req.Text.Format)
		if err != nil {
			return nil, nil, err
		}
		if format != nil {
			out.ResponseFormat = format
		}
	}
	if req.StreamOptions != nil && req.Stream {
		out.StreamOptions = &chatStreamOptions{IncludeUsage: req.StreamOptions.IncludeUsage}
	}
	if req.Instructions != "" {
		out.Messages = append(out.Messages, chatMessage{Role: "system", Content: req.Instructions})
	}
	parsedInput, err := parseResponsesInput(req.Input)
	if err != nil {
		return nil, nil, err
	}
	allTools := make([]responsesTool, 0, len(req.Tools)+len(parsedInput.AdditionalTools))
	allTools = append(allTools, req.Tools...)
	allTools = append(allTools, parsedInput.AdditionalTools...)
	tools, toolRegistry, err := responsesToolsToChat(allTools, "")
	if err != nil {
		return nil, nil, err
	}
	out.Tools = tools
	toolRegistry.echo = responsesEcho{
		Instructions: req.Instructions, ParallelToolCalls: req.ParallelToolCalls,
		Temperature: req.Temperature, TopP: req.TopP, Reasoning: req.Reasoning["effort"],
	}
	toolRegistry.echo.Tools = rawOrDefault(wire, "tools")
	toolRegistry.echo.ToolChoice = rawOrDefault(wire, "tool_choice")
	toolRegistry.echo.Metadata = rawOrDefault(wire, "metadata")
	inputMessages, merr := responsesItemsToMessages(parsedInput.Items, toolRegistry)
	if merr != nil {
		return nil, nil, merr
	}
	out.Messages = append(out.Messages, inputMessages...)
	out.Messages = normalizeChatToolMessages(out.Messages)
	out.ToolChoice = responsesToolChoiceToChat(req.ToolChoice, toolRegistry)
	if raw, ok := req.Reasoning["effort"]; ok {
		var effort string
		if json.Unmarshal(raw, &effort) == nil && effort != "" {
			out.ReasoningEffort = effort
		}
	}
	if parsedInput.ReasoningEffort != "" {
		out.ReasoningEffort = parsedInput.ReasoningEffort
	}
	if req.Text != nil && req.Text.Verbosity != "" {
		out.Verbosity = req.Text.Verbosity
	}
	converted, err := json.Marshal(out)
	if err != nil {
		return nil, nil, err
	}
	return converted, toolRegistry, nil
}

// responsesTextFormatToChat 把 Responses 的 text.format 映射为 Chat 的 response_format。
// json_schema → {"type":"json_schema","json_schema":{name,strict,schema}}；json_object / text 同名。
func responsesTextFormatToChat(raw json.RawMessage) (json.RawMessage, error) {
	var format struct {
		Type   string          `json:"type"`
		Name   string          `json:"name"`
		Strict *bool           `json:"strict"`
		Schema json.RawMessage `json:"schema"`
	}
	if err := json.Unmarshal(raw, &format); err != nil {
		return nil, fmt.Errorf("text.format must be an object: %w", err)
	}
	switch format.Type {
	case "", "text":
		return nil, nil
	case "json_object":
		return json.Marshal(map[string]any{"type": "json_object"})
	case "json_schema":
		if len(format.Schema) == 0 || isJSONNull(format.Schema) {
			return nil, fmt.Errorf("text.format of type json_schema requires a schema")
		}
		var schema any
		if err := json.Unmarshal(format.Schema, &schema); err != nil {
			return nil, fmt.Errorf("text.format.schema must be a JSON object: %w", err)
		}
		strict := false
		if format.Strict != nil {
			strict = *format.Strict
		}
		name := format.Name
		if name == "" {
			name = "response"
		}
		return json.Marshal(map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": name, "strict": strict, "schema": schema},
		})
	default:
		return nil, fmt.Errorf("unsupported text.format.type %q", format.Type)
	}
}

// rawOrDefault 返回请求里的原始字段；缺失时用给定默认值占位（官方 Response 必填字段允许 null）。
func rawOrDefault(wire map[string]json.RawMessage, key string) json.RawMessage {
	if raw, ok := wire[key]; ok && len(raw) > 0 {
		return raw
	}
	switch key {
	case "tools":
		return json.RawMessage("[]")
	default:
		return json.RawMessage("null")
	}
}

// parallelToolCallsOrDefault：官方缺省 true。请求省略时 OpenAI 回显 true 而不是 null。
func (e responsesEcho) parallelToolCallsOrDefault() *bool {
	if e.ParallelToolCalls != nil {
		return e.ParallelToolCalls
	}
	value := true
	return &value
}

// toolChoiceOrDefault：官方缺省 "auto"。省略与显式 null 都回显缺省值。
func (e responsesEcho) toolChoiceOrDefault() json.RawMessage {
	if len(e.ToolChoice) == 0 || isJSONNull(e.ToolChoice) {
		return json.RawMessage(`"auto"`)
	}
	return e.ToolChoice
}

// metadataOrDefault：官方是对象。省略与显式 null 都回 {}——数组 / null 会让 SDK 的 map[string]string 反序列化失败。
func (e responsesEcho) metadataOrDefault() json.RawMessage {
	if len(e.Metadata) == 0 || isJSONNull(e.Metadata) {
		return json.RawMessage("{}")
	}
	return e.Metadata
}

func parseResponsesInput(raw json.RawMessage) (responsesParsedInput, error) {
	if len(raw) == 0 {
		return responsesParsedInput{}, nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil && text != "" {
		content, err := json.Marshal(text)
		if err != nil {
			return responsesParsedInput{}, err
		}
		return responsesParsedInput{Items: []responsesInputItem{{Type: "message", Role: "user", Content: content}}}, nil
	}
	var items []responsesInputItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return responsesParsedInput{}, fmt.Errorf("input must be a string or an array of items: %w", err)
	}
	result := responsesParsedInput{Items: items}
	for _, item := range items {
		switch item.Type {
		case "additional_tools":
			result.AdditionalTools = append(result.AdditionalTools, item.Tools...)
		case "configuration_update":
			if raw, ok := item.Reasoning["effort"]; ok {
				var effort string
				if json.Unmarshal(raw, &effort) == nil && effort != "" {
					result.ReasoningEffort = effort
				}
			}
		}
	}
	return result, nil
}

func responsesItemsToMessages(items []responsesInputItem, registry *responsesToolRegistry) ([]chatMessage, error) {
	messages := make([]chatMessage, 0, len(items))
	assistantWithTools := -1
	for _, item := range items {
		switch item.Type {
		case "", "message":
			role := item.Role
			if role == "developer" {
				role = "system"
			}
			if role == "assistant" {
				// 官方 OutputContent 里的 refusal / summary_text 是合法历史；refusal 作为文本保留语义，
				// summary 是推理摘要，Chat 无等价物，跳过。
				if text, ok, err := responsesAssistantHistoryText(item.Content); err != nil {
					return nil, err
				} else if ok {
					if text != "" {
						messages = append(messages, chatMessage{Role: "assistant", Content: text})
					}
					assistantWithTools = -1
					continue
				}
			}
			content, cerr := contentText(item.Content)
			if cerr != nil {
				return nil, cerr
			}
			msg := chatMessage{Role: role, Content: content}
			messages = append(messages, msg)
			assistantWithTools = -1
		case "additional_tools", "configuration_update":
			// 已在 parseResponsesInput / tools registry 阶段处理。
		case "function_call":
			name := registry.UpstreamName(item.Namespace, item.Name, false)
			appendToolCall(&messages, &assistantWithTools, item.CallID, name, item.Arguments)
		case "custom_tool_call":
			arguments, err := json.Marshal(map[string]string{"input": item.Input})
			if err != nil {
				return nil, err
			}
			name := registry.UpstreamName(item.Namespace, item.Name, true)
			appendToolCall(&messages, &assistantWithTools, item.CallID, name, string(arguments))
		case "function_call_output":
			output, oerr := outputText(item.Output)
			if oerr != nil {
				return nil, oerr
			}
			messages = append(messages, chatMessage{Role: "tool", ToolCallID: item.CallID, ToolName: item.Name, Content: output})
			assistantWithTools = -1
		case "custom_tool_call_output":
			output, oerr := outputText(item.Output)
			if oerr != nil {
				return nil, oerr
			}
			messages = append(messages, chatMessage{Role: "tool", ToolCallID: item.CallID, ToolName: item.Name, Content: output})
			assistantWithTools = -1
		case "local_shell_call", "shell_call", "apply_patch_call":
			// Codex 执行本地命令后的调用记录：Chat 中间格式没有对应 item，但上游需要看到「工具被调用过」
			// 才能理解随后的 output。把整个 item 原样序列化为 arguments（字段名随 Codex 版本变，不重新解释），
			// 工具名取 item 类型去 _call 后缀（与声明侧 local_shell / shell / apply_patch 工具同名）；
			// 随后的 *_output 由下一个分支按 call_id 配对。
			arguments, aerr := json.Marshal(item)
			if aerr != nil {
				return nil, aerr
			}
			appendToolCall(&messages, &assistantWithTools, item.CallID, shellCallToolName(item.Type), string(arguments))
		case "local_shell_call_output", "shell_call_output", "apply_patch_call_output":
			output, oerr := outputText(item.Output)
			if oerr != nil {
				return nil, oerr
			}
			messages = append(messages, chatMessage{
				Role: "tool", ToolCallID: item.CallID,
				ToolName: shellCallToolName(strings.TrimSuffix(item.Type, "_output")),
				Content:  output,
			})
			assistantWithTools = -1
		case "reasoning", "mcp_approval_response", "mcp_list_tools", "mcp_call":
			// reasoning 是推理记录（EverGate 不桥接 encrypted reasoning）；MCP 列表 / 调用 / 审批回复是
			// Codex 与 MCP 服务端之间的协议项，不是给模型看的对话内容：全部跳过。
		case "ghost_snapshot", "ghost_apply_patch", "item_reference", "mcp_approval_request",
			"apply_patch_approval_request", "exec_approval_request", "request_permissions_tool",
			"computer_call", "computer_call_output", "file_search_call", "code_interpreter_call",
			"image_generation_call", "tool_search_call", "tool_search_output", "web_search_call":
			// Codex 内部审批 / 引用类 item 与 OpenAI 服务端内置工具的历史记录：Chat 中间格式没有等价形态，
			// 且不是对话内容，桥接时跳过——function 工具自身的调用与结果仍由下面的分支按 call_id 配对。
		default:
			return nil, fmt.Errorf("responses input item type %q cannot be bridged to Chat Completions; route this model to a channel with native Responses support", item.Type)
		}
	}
	return messages, nil
}

// shellCallToolName 把 Codex 本地命令 item 类型映射为合法的 Chat 函数名（只保留字母数字与下划线）。
func shellCallToolName(itemType string) string {
	name := strings.TrimSuffix(itemType, "_call")
	return strings.ReplaceAll(strings.ReplaceAll(name, "-", "_"), " ", "_")
}

// appendToolCall 把工具调用并入一条 assistant 消息；只带 tool_calls 的 assistant 消息 content 显式给空串：
// OpenAI 接受缺省，但严格校验的上游（如 command-code-goat 的 Zod 校验）要求 content 为字符串（T208）。
func appendToolCall(msgs *[]chatMessage, assistantWithTools *int, callID, name, arguments string) {
	if *assistantWithTools < 0 {
		*msgs = append(*msgs, chatMessage{Role: "assistant", Content: ""})
		*assistantWithTools = len(*msgs) - 1
	}
	(*msgs)[*assistantWithTools].ToolCalls = append((*msgs)[*assistantWithTools].ToolCalls, chatToolCall{
		ID: callID, Type: "function",
		Function: chatCallFunc{Name: name, Arguments: arguments},
	})
}

func newResponsesToolRegistry() *responsesToolRegistry {
	return &responsesToolRegistry{
		byUpstream:         make(map[string]responsesToolIdentity),
		upstreamByOriginal: make(map[string]string),
		used:               make(map[string]bool),
	}
}

func responsesToolOriginalKey(namespace, name string, custom bool) string {
	return normalizeResponsesNamespace(namespace) + "\x00" + name + "\x00" + strconv.FormatBool(custom)
}

func normalizeResponsesNamespace(namespace string) string {
	if namespace == "functions" {
		return ""
	}
	return namespace
}

func (r *responsesToolRegistry) Register(name, namespace string, custom bool) (string, error) {
	identity := responsesToolIdentity{Name: name, Namespace: normalizeResponsesNamespace(namespace), Custom: custom}
	originalKey := responsesToolOriginalKey(identity.Namespace, name, custom)
	if existing, ok := r.upstreamByOriginal[originalKey]; ok {
		if previous := r.byUpstream[existing]; previous != identity {
			return "", fmt.Errorf("responses tool %q in namespace %q has conflicting declarations", name, identity.Namespace)
		}
		return existing, nil
	}

	candidate := chatToolUpstreamName(identity.Namespace, name, custom)
	if len(candidate) > 64 {
		return "", fmt.Errorf("responses tool %q in namespace %q cannot map to a valid Chat tool name", name, identity.Namespace)
	}
	if r.used[candidate] {
		return "", fmt.Errorf("responses tool %q in namespace %q maps to an already used Chat tool name %q", name, identity.Namespace, candidate)
	}
	identity.UpstreamName = candidate
	r.used[candidate] = true
	r.upstreamByOriginal[originalKey] = candidate
	r.byUpstream[candidate] = identity
	return candidate, nil
}

func (r *responsesToolRegistry) Identity(upstreamName string) responsesToolIdentity {
	if identity, ok := r.byUpstream[upstreamName]; ok {
		return identity
	}
	return responsesToolIdentity{Name: upstreamName, UpstreamName: upstreamName}
}

func (r *responsesToolRegistry) UpstreamName(namespace, name string, custom bool) string {
	normalized := normalizeResponsesNamespace(namespace)
	if upstreamName, ok := r.upstreamByOriginal[responsesToolOriginalKey(normalized, name, custom)]; ok {
		return upstreamName
	}
	return chatToolUpstreamName(normalized, name, custom)
}

func sanitizeChatToolName(value string) string {
	var sb strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			sb.WriteRune(r)
		default:
			sb.WriteByte('_')
		}
	}
	if sb.Len() == 0 {
		return "_"
	}
	return sb.String()
}

func chatToolUpstreamName(namespace, name string, custom bool) string {
	segments := make([]string, 0, 2)
	if namespace != "" {
		segments = append(segments, sanitizeChatToolName(namespace))
	}
	segments = append(segments, sanitizeChatToolName(name))
	base := strings.Join(segments, "__")
	if len(base) <= 64 {
		return base
	}
	suffix := "_" + responseItemID("t", responsesToolOriginalKey(namespace, name, custom))[2:]
	if len(suffix) >= 64 {
		return suffix[:64]
	}
	return base[:64-len(suffix)] + suffix
}

func responsesToolsToChat(tools []responsesTool, namespace string) ([]chatTool, *responsesToolRegistry, error) {
	out := make([]chatTool, 0, len(tools))
	registry := newResponsesToolRegistry()
	if err := appendResponsesToolsToChat(&out, tools, namespace, registry); err != nil {
		return nil, nil, err
	}
	return out, registry, nil
}

func appendResponsesToolsToChat(out *[]chatTool, tools []responsesTool, namespace string, registry *responsesToolRegistry) error {
	for _, tool := range tools {
		switch tool.Type {
		case "function", "local_shell", "shell", "apply_patch":
			// local_shell / shell / apply_patch 是客户端侧执行的工具：模型只负责发起调用（与 function 同形），
			// 执行方在客户端，语义可以等价桥接；响应侧按 SourceType 还原为原始 item 类型。
			sourceType := ""
			toolName := tool.Name
			if tool.Type != "function" {
				sourceType = tool.Type
				if toolName == "" {
					toolName = sourceType
				}
			}
			upstreamName, err := registry.Register(toolName, namespace, false)
			if err != nil {
				return err
			}
			identity := registry.byUpstream[upstreamName]
			identity.SourceType = sourceType
			registry.byUpstream[upstreamName] = identity
			description := tool.Description
			if description == "" && sourceType != "" {
				description = "Client-side " + sourceType + " tool. The client executes the call; emit a JSON object matching the parameters."
			}
			parameters := tool.Parameters
			if parameters == nil && sourceType != "" {
				parameters = clientSideToolParameters(sourceType)
			}
			if !containsChatTool(*out, upstreamName) {
				*out = append(*out, chatTool{Type: "function", Function: chatFunction{
					Name: upstreamName, Description: description, Strict: tool.Strict, Parameters: parameters,
				}})
			}
		case "namespace":
			nestedNamespace := tool.Name
			if nestedNamespace == "functions" {
				nestedNamespace = ""
			}
			if err := appendResponsesToolsToChat(out, tool.Tools, nestedNamespace, registry); err != nil {
				return err
			}
		case "web_search", "tool_search":
			// OpenAI 内置工具：Chat Completions 没有对应形态。web_search 的 external 变体会让模型
			// 真的去抓网页，静默丢弃会改变语义，必须显式拒绝；其余只是让模型「搜索 / 联网」的元工具，
			// 丢弃后 function 工具仍逐个传给上游，模型直接调用即可，属于可接受的降级。
			if tool.External != nil && *tool.External {
				return fmt.Errorf("responses web_search tool is not supported by Chat Completions upstreams")
			}
		case "custom":
			function, err := customToolChatFunction(tool)
			if err != nil {
				return err
			}
			upstreamName, err := registry.Register(tool.Name, namespace, true)
			if err != nil {
				return err
			}
			function.Name = upstreamName
			if !containsChatTool(*out, upstreamName) {
				*out = append(*out, chatTool{Type: "function", Function: function})
			}
		default:
			return fmt.Errorf("responses tool type %q cannot be bridged to Chat Completions; route this model to a channel with native Responses support", tool.Type)
		}
	}
	return nil
}

// clientSideToolParameters 为无 parameters 的客户端侧工具给出最小可用 schema：
// local_shell / shell 的调用参数是 action 对象，apply_patch 是 operation 字符串。
func clientSideToolParameters(sourceType string) map[string]any {
	if sourceType == "apply_patch" {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"operation": map[string]any{"type": "string", "description": "The apply_patch operation payload."},
			},
			"required":             []string{"operation"},
			"additionalProperties": false,
		}
	}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"action": map[string]any{
				"type":        "object",
				"description": "The shell action to execute on the client (command, cwd, env, timeout_ms).",
			},
		},
		"required":             []string{"action"},
		"additionalProperties": false,
	}
}

func containsChatTool(tools []chatTool, name string) bool {
	for _, tool := range tools {
		if tool.Function.Name == name {
			return true
		}
	}
	return false
}

func customToolChatFunction(tool responsesTool) (chatFunction, error) {
	if tool.Async != nil && *tool.Async {
		return chatFunction{}, fmt.Errorf("responses async custom tool %q is not supported", tool.Name)
	}
	if tool.DeferLoad != nil && *tool.DeferLoad {
		return chatFunction{}, fmt.Errorf("responses deferred custom tool %q is not supported", tool.Name)
	}
	for _, caller := range tool.Callers {
		if caller != "direct" {
			return chatFunction{}, fmt.Errorf("responses custom tool %q caller %q is not supported", tool.Name, caller)
		}
	}
	inputDescription := "Raw input for this custom tool, passed as a plain string."
	if len(tool.Format) > 0 && string(tool.Format) != "null" {
		var format struct {
			Type       string `json:"type"`
			Syntax     string `json:"syntax"`
			Definition string `json:"definition"`
		}
		if err := json.Unmarshal(tool.Format, &format); err != nil {
			return chatFunction{}, fmt.Errorf("invalid Responses custom tool %q format: %w", tool.Name, err)
		}
		switch format.Type {
		case "", "text":
			if format.Syntax != "" || format.Definition != "" {
				return chatFunction{}, fmt.Errorf("responses custom tool %q text format cannot carry grammar fields", tool.Name)
			}
		case "grammar":
			if format.Syntax != "lark" && format.Syntax != "regex" {
				return chatFunction{}, fmt.Errorf("responses custom tool %q grammar syntax %q is not supported", tool.Name, format.Syntax)
			}
			if strings.TrimSpace(format.Definition) == "" {
				return chatFunction{}, fmt.Errorf("responses custom tool %q grammar definition cannot be empty", tool.Name)
			}
			inputDescription += " It must match grammar syntax: " + format.Syntax + ".\ngrammar definition:\n" + format.Definition
		default:
			return chatFunction{}, fmt.Errorf("responses custom tool %q format %q is not supported", tool.Name, format.Type)
		}
	}
	strict := false
	return chatFunction{
		Name:        tool.Name,
		Description: tool.Description,
		Strict:      &strict,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"input": map[string]any{
					"type":        "string",
					"description": inputDescription,
				},
			},
			"required":             []string{"input"},
			"additionalProperties": false,
		},
	}, nil
}

func responsesToolChoiceToChat(choice any, registry *responsesToolRegistry) any {
	choiceMap, ok := choice.(map[string]any)
	if !ok {
		return choice
	}
	name, _ := choiceMap["name"].(string)
	if name == "" {
		return choice
	}
	namespace, _ := choiceMap["namespace"].(string)
	if choiceMap["type"] == "custom" {
		return map[string]any{
			"type":     "function",
			"function": map[string]any{"name": registry.UpstreamName(namespace, name, true)},
		}
	}
	if choiceMap["type"] == "function" {
		return map[string]any{
			"type":     "function",
			"function": map[string]any{"name": registry.UpstreamName(namespace, name, false)},
		}
	}
	return choice
}

func contentText(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return "", nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, nil
	}
	var parts []responsesTextPart
	if json.Unmarshal(raw, &parts) == nil {
		out := make([]chatContentPart, 0, len(parts))
		for _, part := range parts {
			switch part.Type {
			case "", "input_text", "output_text":
				out = append(out, textPart(part.Text))
			case "input_image":
				url, err := responsesImageURL(part)
				if err != nil {
					return nil, err
				}
				out = append(out, chatContentPart{Type: "image_url", ImageURL: &chatImageURL{URL: url, Detail: part.Detail}})
			default:
				return nil, fmt.Errorf("unsupported Responses content part type %q", part.Type)
			}
		}
		return joinParts(out), nil
	}
	return nil, fmt.Errorf("unsupported Responses content format")
}

// responsesAssistantHistoryText 处理 assistant 历史里的 OutputContent：只含 output_text / refusal /
// summary_text 时返回拼接文本（refusal 原样保留，summary_text 跳过）；含 input_image 等非输出 part
// 时返回 ok=false 交回通用 contentText 报错。
func responsesAssistantHistoryText(raw json.RawMessage) (string, bool, error) {
	if len(raw) == 0 {
		return "", false, nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return "", false, nil
	}
	var parts []responsesTextPart
	if json.Unmarshal(raw, &parts) != nil {
		return "", false, nil
	}
	var sb strings.Builder
	for _, part := range parts {
		switch part.Type {
		case "", "output_text", "input_text":
			sb.WriteString(part.Text)
		case "refusal":
			sb.WriteString(part.Refusal)
		case "summary_text":
			// 推理摘要：不是对话内容。
		default:
			return "", false, nil
		}
	}
	return sb.String(), true, nil
}

// responsesImageURL 把 input_image 的 image_url（字符串）或 file_id 转为 Chat 的 image_url.url。
func responsesImageURL(part responsesTextPart) (string, error) {
	if len(part.ImageURL) > 0 && !isJSONNull(part.ImageURL) {
		var url string
		if err := json.Unmarshal(part.ImageURL, &url); err != nil || url == "" {
			return "", fmt.Errorf("input_image.image_url must be a non-empty string")
		}
		return url, nil
	}
	if part.FileID != "" {
		return "file_id:" + part.FileID, nil
	}
	return "", fmt.Errorf("input_image requires image_url or file_id")
}

func outputText(raw json.RawMessage) (any, error) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, nil
	}
	return contentText(raw)
}

func isResponsesRequest(c *gin.Context) bool {
	v, _ := c.Get("evergate.protocol")
	s, _ := v.(string)
	return s == responsesProtocol
}

func isResponsesNative(c *gin.Context) bool {
	value, _ := c.Get(responsesNativeKey)
	native, _ := value.(bool)
	return native
}

func setResponsesOriginalBody(c *gin.Context, body []byte) {
	c.Set(responsesOriginalBodyKey, append([]byte(nil), body...))
}

func responsesOriginalBody(c *gin.Context) []byte {
	value, _ := c.Get(responsesOriginalBodyKey)
	body, _ := value.([]byte)
	return body
}

func setResponsesBridgeBody(c *gin.Context, body []byte) {
	c.Set(responsesBridgeBodyKey, append([]byte(nil), body...))
}

func responsesBridgeBody(c *gin.Context) ([]byte, bool) {
	value, exists := c.Get(responsesBridgeBodyKey)
	if !exists {
		return nil, false
	}
	body, _ := value.([]byte)
	if body == nil {
		return nil, false
	}
	return body, true
}

func clearResponsesBridgeBody(c *gin.Context) {
	c.Set(responsesBridgeBodyKey, []byte(nil))
}

func anyResponsesNative(candidates []router.Candidate) bool {
	for _, candidate := range candidates {
		if candidate.Channel.SupportsResponses {
			return true
		}
	}
	return false
}

func preferResponsesNative(candidates []router.Candidate) []router.Candidate {
	out := append([]router.Candidate(nil), candidates...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			leftNative, rightNative := out[j-1].Channel.SupportsResponses, out[j].Channel.SupportsResponses
			if !leftNative && rightNative {
				out[j-1], out[j] = out[j], out[j-1]
			}
		}
	}
	return out
}

func responsesNeedsNativeBridge(body []byte) bool {
	var wire struct {
		PreviousResponseID string `json:"previous_response_id"`
		Background         *bool  `json:"background"`
		Store              *bool  `json:"store"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return true
	}
	return wire.PreviousResponseID != "" ||
		(wire.Background != nil && *wire.Background) ||
		(wire.Store != nil && *wire.Store)
}

// isUnsupportedResponsesInput 判断原生 Responses 上游是否明确表示「不支持该 input item」。
// 这类 400 不是客户端请求错误，而是上游 Responses 实现不完整；网关应回退到 Chat 桥接。
func isUnsupportedResponsesInput(body []byte) bool {
	lower := strings.ToLower(string(body))
	return strings.Contains(lower, "unsupported_input_item") ||
		strings.Contains(lower, "item references need stored responses")
}

func responsesToolIdentities(c *gin.Context) *responsesToolRegistry {
	value, _ := c.Get(responsesToolIdentitiesKey)
	registry, _ := value.(*responsesToolRegistry)
	if registry == nil {
		return newResponsesToolRegistry()
	}
	return registry
}

func toolIdentity(registry *responsesToolRegistry, name string) responsesToolIdentity {
	return registry.Identity(name)
}

func customToolInput(arguments string) string {
	var wire struct {
		Input *string `json:"input"`
	}
	if err := json.Unmarshal([]byte(arguments), &wire); err == nil && wire.Input != nil {
		return *wire.Input
	}
	return arguments
}

func convertChatCompletionToResponses(body []byte, model string, now time.Time, registry *responsesToolRegistry) ([]byte, error) {
	var src struct {
		ID      string `json:"id"`
		Created int64  `json:"created"`
		Choices []struct {
			Message struct {
				Role      string          `json:"role"`
				Content   json.RawMessage `json:"content"`
				Refusal   json.RawMessage `json:"refusal"`
				ToolCalls []chatToolCall  `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage *usageWire `json:"usage"`
	}
	if err := json.Unmarshal(body, &src); err != nil {
		return nil, err
	}
	if len(src.Choices) > 1 {
		return nil, fmt.Errorf("upstream returned %d choices; EverGate bridges only the first choice", len(src.Choices))
	}
	output := make([]map[string]any, 0, 2)
	if len(src.Choices) > 0 {
		msg := src.Choices[0].Message
		content, err := chatMessageText(msg.Content)
		if err != nil {
			return nil, err
		}
		refusal := responsesRefusalText(msg.Refusal)
		if content == "" && refusal != "" {
			content = refusal
		}
		if content != "" {
			output = append(output, map[string]any{
				"id": responseItemID("msg", src.ID), "type": "message", "role": "assistant", "status": "completed",
				"content": []map[string]any{responsesOutputTextPart(content, refusal != "")},
			})
		}
		for i, call := range msg.ToolCalls {
			identity := toolIdentity(registry, call.Function.Name)
			callID := call.ID
			if callID == "" {
				callID = fmt.Sprintf("call_eg_%d", i+1)
			}
			responseItem := map[string]any{
				"call_id": callID, "name": identity.Name, "status": "completed",
			}
			if identity.Namespace != "" {
				responseItem["namespace"] = identity.Namespace
			}
			itemType, idPrefix := responsesCallItemType(identity)
			switch itemType {
			case "custom_tool_call":
				input := customToolInput(call.Function.Arguments)
				responseItem["id"] = responseItemID("ctc", callID)
				responseItem["type"] = itemType
				responseItem["input"] = input
			case "local_shell_call", "shell_call":
				responseItem["id"] = responseItemID(idPrefix, callID)
				responseItem["type"] = itemType
				responseItem["action"] = responsesCallAction(call.Function.Arguments)
			case "apply_patch_call":
				responseItem["id"] = responseItemID(idPrefix, callID)
				responseItem["type"] = itemType
				responseItem["operation"] = responsesCallOperation(call.Function.Arguments)
			default:
				responseItem["id"] = responseItemID("fc", callID)
				responseItem["type"] = itemType
				responseItem["arguments"] = call.Function.Arguments
			}
			output = append(output, responseItem)
		}
	}
	usage := responsesUsageMap(usageWire{}.normalize())
	if src.Usage != nil {
		usage = responsesUsageMap(src.Usage.normalize())
	}
	createdAt := src.Created
	responseID := responseItemID("resp", src.ID)
	if src.ID == "" {
		responseID = responseItemID("resp", fmt.Sprintf("%d", now.UnixNano()))
	}
	return json.Marshal(responsesEnvelope(responseID, createdAt, "completed", model, output, usage, nil, registry, now))
}

// responsesCallItemType 按工具注册时的原始声明还原 Responses item 类型：
// custom → custom_tool_call；local_shell / shell / apply_patch → 对应 *_call；其余 → function_call。
func responsesCallItemType(identity responsesToolIdentity) (itemType, idPrefix string) {
	switch identity.SourceType {
	case "custom", "":
		if identity.Custom {
			return "custom_tool_call", "ctc"
		}
		return "function_call", "fc"
	case "local_shell":
		return "local_shell_call", "lsc"
	case "shell":
		return "shell_call", "shc"
	case "apply_patch":
		return "apply_patch_call", "apc"
	default:
		return "function_call", "fc"
	}
}

// responsesCallAction 从 Chat arguments 里取 action 对象；模型按 schema 输出 {"action":{...}}，
// 也兼容直接把 action 对象当 arguments 的情况。
func responsesCallAction(arguments string) any {
	var wire map[string]any
	if json.Unmarshal([]byte(arguments), &wire) != nil {
		return map[string]any{}
	}
	if action, ok := wire["action"]; ok {
		if obj, ok := action.(map[string]any); ok {
			return obj
		}
	}
	return wire
}

// responsesCallOperation 从 Chat arguments 里取 apply_patch 的 operation 字符串。
func responsesCallOperation(arguments string) string {
	var wire struct {
		Operation string `json:"operation"`
	}
	if json.Unmarshal([]byte(arguments), &wire) == nil && wire.Operation != "" {
		return wire.Operation
	}
	return arguments
}

// responsesRefusalText 读取 Chat message.refusal（字符串或 null）。
func responsesRefusalText(raw json.RawMessage) string {
	if len(raw) == 0 || isJSONNull(raw) {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	return ""
}

// responsesOutputTextPart 生成 output_text part；refusal 为 true 时同时带 refusal 字段，
// 让 Responses 客户端能按官方 OutputContent 识别拒答。
func responsesOutputTextPart(text string, refusal bool) map[string]any {
	part := map[string]any{"type": "output_text", "text": text, "annotations": []any{}, "logprobs": []any{}}
	if refusal {
		part["refusal"] = text
	}
	return part
}

// responsesUsageMap 把归一化 usage 写成官方 Response.usage 形态（含 cached / reasoning 明细）。
func responsesUsageMap(n normalizedUsage) map[string]any {
	out := map[string]any{
		"input_tokens": n.Prompt, "output_tokens": n.Completion, "total_tokens": n.Total,
		"input_tokens_details":  map[string]any{"cached_tokens": n.CacheRead},
		"output_tokens_details": map[string]any{"reasoning_tokens": n.Reasoning},
	}
	if n.CacheWrite > 0 {
		out["cache_write_tokens"] = n.CacheWrite
		out["cache_write_tokens_details"] = map[string]any{}
	}
	return out
}

// responsesEnvelope 是官方 Response 对象的完整合成：14 个必填字段齐全，请求里声明过的字段原样回显。
func responsesEnvelope(id string, createdAt int64, status string, model string, output []map[string]any,
	usage map[string]any, errObj map[string]any, registry *responsesToolRegistry, now time.Time) map[string]any {
	if createdAt <= 0 {
		createdAt = now.Unix()
	}
	if usage == nil {
		usage = responsesUsageMap(usageWire{}.normalize())
	}
	echo := responsesEcho{}
	if registry != nil {
		echo = registry.echo
	}
	envelope := map[string]any{
		"id": id, "object": "response", "created_at": createdAt, "status": status, "model": model,
		"output": output, "error": errObj, "usage": usage, "store": false,
		"instructions": echo.Instructions, "parallel_tool_calls": echo.parallelToolCallsOrDefault(),
		"temperature": echo.Temperature, "top_p": echo.TopP, "metadata": echo.metadataOrDefault(),
		"tools": echo.Tools, "tool_choice": echo.toolChoiceOrDefault(),
		"access_programs": nil, "incomplete_details": nil, "reasoning": echo.Reasoning,
		"max_output_tokens": nil, "previous_response_id": nil, "prompt": nil, "truncation": "disabled",
	}
	if status == "completed" {
		envelope["completed_at"] = now.Unix()
	}
	return envelope
}

func responseItemID(prefix, source string) string {
	sum := sha256.Sum256([]byte(source))
	return prefix + "_" + hex.EncodeToString(sum[:12])
}
