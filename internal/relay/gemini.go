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
	geminiBridgeBodyKey   = "evergate.gemini_bridge_body"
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

type geminiPart struct {
	Text                string          `json:"text,omitempty"`
	Thought             *bool           `json:"thought,omitempty"`
	ThoughtSignature    string          `json:"thoughtSignature,omitempty"`
	FunctionCall        *geminiFuncCall `json:"functionCall,omitempty"`
	FunctionResponse    *geminiFuncResp `json:"functionResponse,omitempty"`
	InlineData          json.RawMessage `json:"inlineData,omitempty"`
	FileData            json.RawMessage `json:"fileData,omitempty"`
	ExecutableCode      json.RawMessage `json:"executableCode,omitempty"`
	CodeExecutionResult json.RawMessage `json:"codeExecutionResult,omitempty"`
}

// geminiCodeExecution 是 Gemini 内置代码执行的两个 part：模型生成代码 → 服务端执行 → 返回结果。
// Chat 没有对应 item，但语义是「一段代码文本 + 一段执行结果」，可以无损压缩为文本。
type geminiCodeExecution struct {
	Language string `json:"language"`
	Code     string `json:"code"`
	Output   string `json:"output"`
	Outcome  string `json:"outcome"`
}
type geminiFuncCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

type geminiFuncResp struct {
	Name     string          `json:"name"`
	Response json.RawMessage `json:"response"`
}

type geminiContent struct {
	Role  string       `json:"role"`
	Parts []geminiPart `json:"parts"`
}

type geminiTool struct {
	FunctionDeclarations []struct {
		Name                 string          `json:"name"`
		Description          string          `json:"description"`
		Parameters           map[string]any  `json:"parameters"`
		ParametersJSONSchema json.RawMessage `json:"parametersJsonSchema"`
	} `json:"functionDeclarations"`
}

// geminiToChat 把 Gemini 请求桥接为 Chat Completions；不可等价表达的字段显式 400。
func geminiToChat(body []byte, model string, stream bool) ([]byte, error) {
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, fmt.Errorf("request body must be valid JSON: %w", err)
	}
	allowed := map[string]bool{
		"contents": true, "systemInstruction": true, "system_instruction": true,
		"tools": true, "toolConfig": true, "tool_config": true,
		"generationConfig": true, "generation_config": true,
		"safetySettings": true, "safety_settings": true,
		// 以下字段 Chat 没有等价物，但跳过不改变模型行为：cachedContent 只是缓存引用，labels 只是标签。
		"cachedContent": true, "cached_content": true, "labels": true,
	}
	for key := range wire {
		if !allowed[key] {
			return nil, fmt.Errorf("gemini request field %q cannot be bridged to Chat Completions; route this model to a channel with native Gemini support", key)
		}
	}
	if raw := geminiRaw(wire, "safetySettings", "safety_settings"); len(raw) > 0 && !isJSONNull(raw) && strings.TrimSpace(string(raw)) != "[]" {
		return nil, fmt.Errorf("safetySettings cannot be bridged to Chat Completions; configure a channel with native Gemini support for this model")
	}
	if _, ok := wire["systemInstruction"]; !ok {
		if raw, exists := wire["system_instruction"]; exists {
			wire["systemInstruction"] = raw
		}
	}
	if _, ok := wire["toolConfig"]; !ok {
		if raw, exists := wire["tool_config"]; exists {
			wire["toolConfig"] = raw
		}
	}
	if _, ok := wire["generationConfig"]; !ok {
		if raw, exists := wire["generation_config"]; exists {
			wire["generationConfig"] = raw
		}
	}

	var req struct {
		Contents          []geminiContent `json:"contents"`
		SystemInstruction *struct {
			Parts []geminiPart `json:"parts"`
		} `json:"systemInstruction"`
		Tools      []geminiTool `json:"tools"`
		ToolConfig *struct {
			FunctionCallingConfig struct {
				Mode                 string   `json:"mode"`
				AllowedFunctionNames []string `json:"allowedFunctionNames"`
			} `json:"functionCallingConfig"`
		} `json:"toolConfig"`
		GenerationConfig *struct {
			Temperature      *float64        `json:"temperature"`
			TopP             *float64        `json:"topP"`
			TopK             *int            `json:"topK"`
			MaxOutputTokens  *int            `json:"maxOutputTokens"`
			StopSequences    []string        `json:"stopSequences"`
			CandidateCount   *int            `json:"candidateCount"`
			PresencePenalty  *float64        `json:"presencePenalty"`
			FrequencyPenalty *float64        `json:"frequencyPenalty"`
			Seed             *int64          `json:"seed"`
			ResponseMimeType string          `json:"responseMimeType"`
			ResponseSchema   json.RawMessage `json:"responseSchema"`
			ThinkingConfig   json.RawMessage `json:"thinkingConfig"`
		} `json:"generationConfig"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("request body must be valid JSON: %w", err)
	}
	if len(req.Contents) == 0 {
		return nil, fmt.Errorf("contents must not be empty")
	}
	if req.GenerationConfig != nil {
		if len(req.GenerationConfig.ThinkingConfig) > 0 && !isJSONNull(req.GenerationConfig.ThinkingConfig) {
			return nil, fmt.Errorf("generationConfig.thinkingConfig cannot be bridged to Chat Completions; route this model to a channel with native Gemini support")
		}
		if req.GenerationConfig.TopK != nil {
			return nil, fmt.Errorf("generationConfig.topK cannot be bridged to Chat Completions; Chat has no sampling top-k")
		}
		if req.GenerationConfig.CandidateCount != nil && *req.GenerationConfig.CandidateCount > 1 {
			return nil, fmt.Errorf("generationConfig.candidateCount > 1 cannot be bridged to Chat Completions; Chat supports a single candidate")
		}
	}

	out := map[string]any{"model": model, "stream": stream}
	if req.GenerationConfig != nil {
		format, err := geminiResponseFormat(req.GenerationConfig.ResponseMimeType, req.GenerationConfig.ResponseSchema)
		if err != nil {
			return nil, err
		}
		if format != nil {
			out["response_format"] = format
		}
	}
	var messages []chatMessage
	if req.SystemInstruction != nil {
		text, err := geminiPartsText(req.SystemInstruction.Parts, "systemInstruction")
		if err != nil {
			return nil, err
		}
		if text != "" {
			messages = append(messages, chatMessage{Role: "system", Content: text})
		}
	}
	pendingCalls := make(map[string][]string)
	callSeq := 0
	for i, content := range req.Contents {
		role := content.Role
		if role == "" {
			role = "user"
		}
		if role != "user" && role != "model" {
			return nil, fmt.Errorf("contents[%d]: unsupported role %q", i, role)
		}
		converted, err := bridgeGeminiContent(content, role, pendingCalls, &callSeq)
		if err != nil {
			return nil, fmt.Errorf("contents[%d]: %w", i, err)
		}
		messages = append(messages, converted...)
	}
	out["messages"] = normalizeChatToolMessages(messages)

	if len(req.Tools) > 0 {
		tools := make([]chatTool, 0, len(req.Tools))
		for i, tool := range req.Tools {
			if len(tool.FunctionDeclarations) == 0 {
				return nil, fmt.Errorf("tools[%d]: only functionDeclarations can be bridged to Chat Completions; route this model to a channel with native Gemini support for built-in tools", i)
			}
			for j, decl := range tool.FunctionDeclarations {
				if decl.Name == "" {
					return nil, fmt.Errorf("tools[%d].functionDeclarations[%d]: name must not be empty", i, j)
				}
				if len(decl.ParametersJSONSchema) > 0 && !isJSONNull(decl.ParametersJSONSchema) {
					return nil, fmt.Errorf("tools[%d].functionDeclarations[%d]: parametersJsonSchema cannot be bridged", i, j)
				}
				parameters := decl.Parameters
				if parameters == nil {
					parameters = map[string]any{"type": "object", "properties": map[string]any{}}
				}
				tools = append(tools, chatTool{Type: "function", Function: chatFunction{
					Name: decl.Name, Description: decl.Description, Parameters: parameters,
				}})
			}
		}
		out["tools"] = tools
	}
	if req.ToolConfig != nil {
		choice, err := geminiToolChoice(req.ToolConfig.FunctionCallingConfig.Mode, req.ToolConfig.FunctionCallingConfig.AllowedFunctionNames)
		if err != nil {
			return nil, err
		}
		out["tool_choice"] = choice
	}
	if cfg := req.GenerationConfig; cfg != nil {
		if cfg.Temperature != nil {
			out["temperature"] = *cfg.Temperature
		}
		if cfg.TopP != nil {
			out["top_p"] = *cfg.TopP
		}
		if cfg.MaxOutputTokens != nil {
			out["max_tokens"] = *cfg.MaxOutputTokens
		}
		if len(cfg.StopSequences) > 0 {
			out["stop"] = cfg.StopSequences
		}
		if cfg.PresencePenalty != nil {
			out["presence_penalty"] = *cfg.PresencePenalty
		}
		if cfg.FrequencyPenalty != nil {
			out["frequency_penalty"] = *cfg.FrequencyPenalty
		}
		if cfg.Seed != nil {
			out["seed"] = *cfg.Seed
		}
	}
	return json.Marshal(out)
}

func bridgeGeminiContent(content geminiContent, role string, pendingCalls map[string][]string, callSeq *int) ([]chatMessage, error) {
	var parts []chatContentPart
	var calls []chatToolCall
	var toolMessages []chatMessage
	for _, part := range content.Parts {
		if part.Thought != nil && *part.Thought {
			return nil, fmt.Errorf("thought content cannot be bridged to Chat Completions; route this model to a channel with native Gemini support")
		}
		if len(part.ExecutableCode) > 0 {
			// Gemini 内置代码执行：模型侧生成代码（model 角色）。桥接为一次 code_execution 工具调用，
			// 让随后的 codeExecutionResult 能按名称配对成 tool 消息，模型仍能看到「代码 + 结果」。
			if role != "model" {
				return nil, fmt.Errorf("executableCode can only appear in model content")
			}
			var code geminiCodeExecution
			if err := json.Unmarshal(part.ExecutableCode, &code); err != nil {
				return nil, fmt.Errorf("executableCode must be an object")
			}
			*callSeq = *callSeq + 1
			id := fmt.Sprintf("call_%d_code_execution", *callSeq)
			arguments, _ := json.Marshal(map[string]string{"language": code.Language, "code": code.Code})
			calls = append(calls, chatToolCall{ID: id, Type: "function", Function: chatCallFunc{
				Name: "code_execution", Arguments: string(arguments),
			}})
			pendingCalls["code_execution"] = append(pendingCalls["code_execution"], id)
			continue
		}
		if len(part.CodeExecutionResult) > 0 {
			// 代码执行结果（user 角色）：按 functionResponse 同样的方式配对；孤立时作为 user 文本。
			if role != "user" {
				return nil, fmt.Errorf("codeExecutionResult can only appear in user content")
			}
			var result geminiCodeExecution
			if err := json.Unmarshal(part.CodeExecutionResult, &result); err != nil {
				return nil, fmt.Errorf("codeExecutionResult must be an object")
			}
			content := strings.TrimSpace(result.Output)
			if result.Outcome != "" && result.Outcome != "OUTCOME_OK" {
				content = "[" + strings.ToLower(result.Outcome) + "] " + content
			}
			id := ""
			if queue := pendingCalls["code_execution"]; len(queue) > 0 {
				id, pendingCalls["code_execution"] = queue[0], queue[1:]
			}
			if id == "" {
				parts = append(parts, textPart("Code execution result:\n"+content))
				continue
			}
			toolMessages = append(toolMessages, chatMessage{Role: "tool", ToolCallID: id, ToolName: "code_execution", Content: content})
			continue
		}
		if len(part.InlineData) > 0 || len(part.FileData) > 0 {
			if role != "user" {
				return nil, fmt.Errorf("inlineData/fileData can only appear in user content")
			}
			url, err := geminiMediaURL(part)
			if err != nil {
				return nil, err
			}
			parts = append(parts, imagePart(url))
			continue
		}
		if part.FunctionCall != nil {
			if role != "model" {
				return nil, fmt.Errorf("functionCall can only appear in model content")
			}
			if part.FunctionCall.Name == "" {
				return nil, fmt.Errorf("functionCall.name must not be empty")
			}
			*callSeq = *callSeq + 1
			id := fmt.Sprintf("call_%d_%s", *callSeq, part.FunctionCall.Name)
			arguments := "{}"
			if len(part.FunctionCall.Args) > 0 && !isJSONNull(part.FunctionCall.Args) {
				arguments = string(part.FunctionCall.Args)
			}
			calls = append(calls, chatToolCall{ID: id, Type: "function", Function: chatCallFunc{
				Name: part.FunctionCall.Name, Arguments: arguments,
			}})
			pendingCalls[part.FunctionCall.Name] = append(pendingCalls[part.FunctionCall.Name], id)
			continue
		}
		if part.FunctionResponse != nil {
			if role != "user" {
				return nil, fmt.Errorf("functionResponse can only appear in user content")
			}
			id := ""
			queue := pendingCalls[part.FunctionResponse.Name]
			if len(queue) > 0 {
				id, pendingCalls[part.FunctionResponse.Name] = queue[0], queue[1:]
			}
			if id == "" {
				id = "call_response_" + part.FunctionResponse.Name
			}
			content, err := geminiFunctionResponseText(part.FunctionResponse.Response)
			if err != nil {
				return nil, err
			}
			toolMessages = append(toolMessages, chatMessage{
				Role: "tool", ToolCallID: id, ToolName: part.FunctionResponse.Name, Content: content,
			})
			continue
		}
		if part.Text != "" {
			parts = append(parts, textPart(part.Text))
		}
	}
	body := joinParts(parts)
	joined, _ := body.(string)
	if role == "model" {
		if joined == "" && len(calls) == 0 {
			return []chatMessage{{Role: "assistant", Content: ""}}, nil
		}
		var content any
		if joined != "" {
			content = joined
		}
		return []chatMessage{{Role: "assistant", Content: content, ToolCalls: calls}}, nil
	}
	out := append([]chatMessage(nil), toolMessages...)
	if joined != "" || len(out) == 0 {
		out = append(out, chatMessage{Role: "user", Content: body})
	}
	return out, nil
}

// geminiMediaURL 把 inlineData / fileData 转为 Chat 的 image_url.url：
// inlineData → data URL；fileData.fileUri 为 http(s) 直取，否则按 file_id: 引用。
// 视频 MIME（Chat Completions 无视频 part）显式拒绝；MIME 缺省按图片处理，交由上游裁定。
func geminiMediaURL(part geminiPart) (string, error) {
	var media struct {
		MimeType string `json:"mimeType"`
		Data     string `json:"data"`
		FileURI  string `json:"fileUri"`
	}
	raw := part.InlineData
	if len(raw) == 0 {
		raw = part.FileData
	}
	if err := json.Unmarshal(raw, &media); err != nil {
		return "", fmt.Errorf("inlineData/fileData must be an object")
	}
	if strings.HasPrefix(strings.ToLower(media.MimeType), "video/") {
		return "", fmt.Errorf("%s video cannot be bridged to Chat Completions", media.MimeType)
	}
	if len(part.InlineData) > 0 {
		if media.MimeType == "" || media.Data == "" {
			return "", fmt.Errorf("inlineData requires mimeType and data")
		}
		return "data:" + media.MimeType + ";base64," + media.Data, nil
	}
	if media.FileURI == "" {
		return "", fmt.Errorf("fileData requires fileUri")
	}
	lower := strings.ToLower(media.FileURI)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return media.FileURI, nil
	}
	return "file_id:" + media.FileURI, nil
}

func geminiPartsText(parts []geminiPart, field string) (string, error) {
	var sb strings.Builder
	for _, part := range parts {
		if part.Thought != nil && *part.Thought {
			return "", fmt.Errorf("%s: thought content cannot be bridged to Chat Completions", field)
		}
		if part.FunctionCall != nil || part.FunctionResponse != nil || len(part.InlineData) > 0 || len(part.FileData) > 0 {
			return "", fmt.Errorf("%s: only text parts are supported", field)
		}
		sb.WriteString(part.Text)
	}
	return sb.String(), nil
}

func geminiFunctionResponseText(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || isJSONNull(raw) {
		return "", nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return "", fmt.Errorf("functionResponse.response must be an object or string")
	}
	if result, ok := obj["result"]; ok {
		data, _ := json.Marshal(result)
		return string(data), nil
	}
	data, _ := json.Marshal(obj)
	return string(data), nil
}

func geminiToolChoice(mode string, allowed []string) (any, error) {
	if len(allowed) > 1 {
		return nil, fmt.Errorf("toolConfig.allowedFunctionNames with more than one entry cannot be bridged: Chat tool_choice only names a single function; route this model to a channel with native Gemini support")
	}
	if len(allowed) == 1 {
		return map[string]any{"type": "function", "function": map[string]any{"name": allowed[0]}}, nil
	}
	switch strings.ToUpper(mode) {
	case "", "AUTO":
		return "auto", nil
	case "ANY":
		return "required", nil
	case "NONE":
		return "none", nil
	default:
		return nil, fmt.Errorf("unsupported toolConfig.functionCallingConfig.mode %q", mode)
	}
}

// geminiResponseFormat 把 Gemini 的结构化输出声明映射为 Chat response_format：
// responseSchema（可选 mimeType=application/json）→ json_schema；仅 mimeType=application/json → json_object；
// text/plain 或空 → 无约束；其他 mimeType 无法等价表达，显式拒绝。
func geminiResponseFormat(mimeType string, schema json.RawMessage) (any, error) {
	hasSchema := len(schema) > 0 && !isJSONNull(schema)
	if hasSchema {
		var parsed any
		if err := json.Unmarshal(schema, &parsed); err != nil {
			return nil, fmt.Errorf("generationConfig.responseSchema must be a JSON object: %w", err)
		}
		// Gemini 的 OpenAPI 子集与 JSON Schema 结构基本一致，直接作为 schema 透传。
		return map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name": "response", "strict": true, "schema": parsed,
			},
		}, nil
	}
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "", "text/plain":
		return nil, nil
	case "application/json":
		return map[string]any{"type": "json_object"}, nil
	default:
		return nil, fmt.Errorf("generationConfig.responseMimeType %q cannot be bridged to Chat Completions", mimeType)
	}
}

// convertChatCompletionToGemini 把 Chat Completions 非流式响应桥接为 Gemini 响应。
func convertChatCompletionToGemini(body []byte, model string) ([]byte, error) {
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
	if len(wire.Choices) > 1 {
		return nil, fmt.Errorf("upstream returned %d choices; EverGate bridges only the first choice", len(wire.Choices))
	}
	text, err := chatMessageText(choice.Message.Content)
	if err != nil {
		return nil, err
	}
	refusal := responsesRefusalText(choice.Message.Refusal)
	parts := make([]map[string]any, 0, 1+len(choice.Message.ToolCalls))
	if strings.TrimSpace(text) != "" {
		parts = append(parts, map[string]any{"text": text})
	}
	if refusal != "" {
		parts = append(parts, map[string]any{"text": refusal})
	}
	for _, call := range choice.Message.ToolCalls {
		parts = append(parts, map[string]any{
			"functionCall": map[string]any{
				"name": call.Function.Name,
				"args": messagesToolInput(call.Function.Arguments),
			},
		})
	}
	usage := geminiUsage{}
	if wire.Usage != nil {
		n := wire.Usage.normalize().withTotal()
		usage.PromptTokenCount = n.Prompt
		usage.CandidatesTokenCount = n.Completion
		usage.TotalTokenCount = n.Total
		usage.CachedContentTokenCount = n.CacheRead
	}
	response := map[string]any{
		"candidates": []any{map[string]any{
			"content":      map[string]any{"role": "model", "parts": parts},
			"finishReason": geminiFinishReasonWithRefusal(choice.FinishReason, refusal != ""),
			"index":        0,
		}},
		"usageMetadata": usage,
		"modelVersion":  model,
	}
	return json.Marshal(response)
}

func geminiFinishReason(reason string) string {
	switch reason {
	case "length":
		return "MAX_TOKENS"
	case "content_filter":
		return "SAFETY"
	default:
		return "STOP"
	}
}

// geminiFinishReasonWithRefusal：上游给出 refusal 时 Gemini 口径是 SAFETY。
func geminiFinishReasonWithRefusal(reason string, refused bool) string {
	if refused {
		return "SAFETY"
	}
	return geminiFinishReason(reason)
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

func geminiRaw(wire map[string]json.RawMessage, names ...string) json.RawMessage {
	for _, name := range names {
		if raw, ok := wire[name]; ok {
			return raw
		}
	}
	return nil
}

func setGeminiOriginalBody(c *gin.Context, body []byte) {
	c.Set(geminiOriginalBodyKey, body)
}

func geminiOriginalBody(c *gin.Context) []byte {
	value, _ := c.Get(geminiOriginalBodyKey)
	body, _ := value.([]byte)
	return body
}

func setGeminiBridgeBody(c *gin.Context, body []byte) {
	c.Set(geminiBridgeBodyKey, body)
}

func geminiBridgeBody(c *gin.Context) ([]byte, bool) {
	value, ok := c.Get(geminiBridgeBodyKey)
	if !ok {
		return nil, false
	}
	body, _ := value.([]byte)
	return body, body != nil
}

func clearGeminiBridgeBody(c *gin.Context) {
	c.Set(geminiBridgeBodyKey, []byte(nil))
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

func isGeminiStreamRequest(c *gin.Context) bool {
	return geminiMethod(c) == geminiMethodStream
}

func isGeminiCountTokens(c *gin.Context) bool {
	return geminiMethod(c) == geminiMethodCount
}

func anyGeminiNative(candidates []router.Candidate) bool {
	for _, candidate := range candidates {
		if candidate.Channel.SupportsGemini {
			return true
		}
	}
	return false
}

func preferGeminiNative(candidates []router.Candidate) []router.Candidate {
	out := append([]router.Candidate(nil), candidates...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			leftNative, rightNative := out[j-1].Channel.SupportsGemini, out[j].Channel.SupportsGemini
			if !leftNative && rightNative {
				out[j-1], out[j] = out[j], out[j-1]
			}
		}
	}
	return out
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
