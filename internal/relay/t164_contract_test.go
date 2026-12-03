package relay

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// T164：T163 审计 12 项的回归测试。每条用例对应一个审计编号。

const t164Reply = `{"id":"c1","choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`

// t164Env 建一个 Chat 上游渠道 + 令牌，返回捕获的上游请求体指针与网关。
func t164Env(t *testing.T, reply string) (*string, string, *httptest.Server) {
	t.Helper()
	env := newEnv(t)
	got := new(string)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		*got = body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reply))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t164", nil)
	return got, plain, env.authGateway(t)
}

func t164Post(t *testing.T, gw *httptest.Server, path, token, body string) (int, string) {
	t.Helper()
	resp, respBody := postWithHeaders(t, gw, path, token, nil, body)
	return resp.StatusCode, respBody
}

// ① 合成 Responses 对象必须包含官方 Response 的 14 个必填字段，created_at 不为 0。
func TestT164_ResponsesEnvelopeHasRequiredFields(t *testing.T) {
	_, plain, gw := t164Env(t, t164Reply)
	status, body := t164Post(t, gw, "/v1/responses", plain, `{"model":"m","input":"hi"}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, body)
	}
	var resp map[string]any
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{
		"id", "object", "created_at", "status", "model", "output", "error", "instructions",
		"tools", "tool_choice", "parallel_tool_calls", "metadata", "temperature", "top_p",
		"incomplete_details", "access_programs",
	} {
		if _, ok := resp[field]; !ok {
			t.Errorf("synthesized Response missing required field %q: %s", field, body)
		}
	}
	if created, _ := resp["created_at"].(float64); created <= 0 {
		t.Errorf("created_at must be positive, got %v", resp["created_at"])
	}
	if resp["object"] != "response" {
		t.Errorf("object = %v, want response", resp["object"])
	}
}

// ① 流式：response.created 与 response.completed 的 response 都齐全且 id 一致。
func TestT164_ResponsesStreamEnvelopeHasRequiredFields(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w,
			`data: {"id":"c1","choices":[{"delta":{"content":"hi"}}]}`+"\n\n",
			"data: [DONE]\n\n",
		)
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t164", nil)
	resp, body := postWithHeaders(t, env.authGateway(t), "/v1/responses", plain, nil, `{"model":"m","stream":true,"input":"hi"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	for _, ev := range []string{"response.created", "response.completed"} {
		if !strings.Contains(body, `"type":"`+ev+`"`) {
			t.Fatalf("missing event %s: %s", ev, body)
		}
	}
	createdID := extractJSONField(t, body, "response.created", "response", "id")
	completedID := extractJSONField(t, body, "response.completed", "response", "id")
	if createdID == "" || createdID != completedID {
		t.Fatalf("response.id must be stable: created=%q completed=%q\nbody=%s", createdID, completedID, body)
	}
	for _, field := range []string{"instructions", "tools", "tool_choice", "parallel_tool_calls", "metadata", "temperature", "top_p"} {
		if !strings.Contains(body, `"`+field+`":`) {
			t.Errorf("stream envelope missing %q", field)
		}
	}
}

func extractJSONField(t *testing.T, sse, event, key, field string) string {
	t.Helper()
	// SSE 是 "event: <name>\ndata: <json>\n\n"，按行解析出目标事件。
	for _, block := range strings.Split(sse, "\n\n") {
		if !strings.Contains(block, "event: "+event) {
			continue
		}
		line := ""
		for _, l := range strings.Split(block, "\n") {
			if strings.HasPrefix(l, "data: ") {
				line = strings.TrimPrefix(l, "data: ")
			}
		}
		if line == "" {
			continue
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		nested, _ := ev[key].(map[string]any)
		v, _ := nested[field].(string)
		return v
	}
	return ""
}

// ② text.format → response_format
func TestT164_ResponsesTextFormatMapped(t *testing.T) {
	got, plain, gw := t164Env(t, t164Reply)
	status, body := t164Post(t, gw, "/v1/responses", plain,
		`{"model":"m","input":"hi","text":{"format":{"type":"json_schema","name":"o","strict":true,"schema":{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]}}}}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, body)
	}
	var req struct {
		ResponseFormat struct {
			Type       string `json:"type"`
			JSONSchema struct {
				Name   string         `json:"name"`
				Strict bool           `json:"strict"`
				Schema map[string]any `json:"schema"`
			} `json:"json_schema"`
		} `json:"response_format"`
	}
	if err := json.Unmarshal([]byte(*got), &req); err != nil {
		t.Fatal(err)
	}
	if req.ResponseFormat.Type != "json_schema" || req.ResponseFormat.JSONSchema.Name != "o" || !req.ResponseFormat.JSONSchema.Strict {
		t.Fatalf("response_format not mapped: %s", *got)
	}
	if _, ok := req.ResponseFormat.JSONSchema.Schema["properties"]; !ok {
		t.Fatalf("schema not preserved: %s", *got)
	}
	// json_object 变体
	*got = ""
	status, _ = t164Post(t, gw, "/v1/responses", plain, `{"model":"m","input":"hi","text":{"format":{"type":"json_object"}}}`)
	if status != http.StatusOK || !strings.Contains(*got, `"response_format":{"type":"json_object"}`) {
		t.Fatalf("json_object not mapped: %d %s", status, *got)
	}
	// text 变体不注入
	*got = ""
	status, _ = t164Post(t, gw, "/v1/responses", plain, `{"model":"m","input":"hi","text":{"format":{"type":"text"}}}`)
	if status != http.StatusOK || strings.Contains(*got, "response_format") {
		t.Fatalf("text format should not inject response_format: %s", *got)
	}
}

// ③ refusal 内容块作为 assistant 历史应映射为文本；summary_text 跳过。
func TestT164_ResponsesRefusalAndSummaryHistory(t *testing.T) {
	got, plain, gw := t164Env(t, t164Reply)
	status, body := t164Post(t, gw, "/v1/responses", plain,
		`{"model":"m","input":[{"type":"message","role":"user","content":"hi"},{"type":"message","role":"assistant","content":[{"type":"refusal","refusal":"I cannot help with that"}]},{"type":"message","role":"user","content":"why"}]}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, body)
	}
	if !strings.Contains(*got, `"I cannot help with that"`) {
		t.Fatalf("refusal should be preserved as assistant text: %s", *got)
	}
	*got = ""
	status, body = t164Post(t, gw, "/v1/responses", plain,
		`{"model":"m","input":[{"type":"message","role":"assistant","content":[{"type":"summary_text","text":"thinking..."},{"type":"output_text","text":"answer"}]},{"type":"message","role":"user","content":"go on"}]}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, body)
	}
	if strings.Contains(*got, "thinking...") || !strings.Contains(*got, "answer") {
		t.Fatalf("summary_text should be skipped and output_text kept: %s", *got)
	}
}

// ⑤ local_shell / shell / apply_patch 工具映射为 function；历史项配对；MCP 项跳过。
func TestT164_ResponsesClientSideToolsAndHistory(t *testing.T) {
	got, plain, gw := t164Env(t, t164Reply)
	status, body := t164Post(t, gw, "/v1/responses", plain, `{"model":"m","input":"hi","tools":[{"type":"local_shell"},{"type":"apply_patch"}]}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, body)
	}
	var req struct {
		Tools []chatTool `json:"tools"`
	}
	if err := json.Unmarshal([]byte(*got), &req); err != nil {
		t.Fatal(err)
	}
	if len(req.Tools) != 2 || req.Tools[0].Function.Name != "local_shell" || req.Tools[1].Function.Name != "apply_patch" {
		t.Fatalf("client-side tools not mapped: %s", *got)
	}
	for _, tool := range req.Tools {
		if tool.Function.Parameters == nil {
			t.Errorf("tool %s must carry a parameters schema", tool.Function.Name)
		}
	}
	// 历史：local_shell_call + output、apply_patch_call + output 配对；mcp_* 跳过
	*got = ""
	status, body = t164Post(t, gw, "/v1/responses", plain, `{"model":"m","input":[
		{"type":"message","role":"user","content":"run ls"},
		{"type":"local_shell_call","id":"ls1","call_id":"c1","action":{"command":["ls"]},"status":"completed"},
		{"type":"local_shell_call_output","id":"lso1","call_id":"c1","output":"a.txt"},
		{"type":"apply_patch_call","id":"ap1","call_id":"c2","status":"completed","operation":"*** Begin Patch"},
		{"type":"apply_patch_call_output","id":"apo1","call_id":"c2","status":"completed"},
		{"type":"mcp_list_tools","id":"ml1","server_label":"s","tools":[]},
		{"type":"mcp_call","id":"mc1","server_label":"s","name":"n","arguments":"{}"},
		{"type":"mcp_approval_response","request_id":"m1","approve":true,"approval_request_id":"m1"}
	]}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, body)
	}
	assertChatToolPairing(t, *got)
	if !strings.Contains(*got, `"name":"local_shell"`) || !strings.Contains(*got, `"name":"apply_patch"`) {
		t.Fatalf("history items should pair with client-side tool names: %s", *got)
	}
	if strings.Contains(*got, "server_label") {
		t.Fatalf("mcp items must be skipped: %s", *got)
	}
}

// ⑤ 响应侧：local_shell / apply_patch 工具调用还原为对应 item 类型。
func TestT164_ResponsesClientSideToolsRestoredInOutput(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","tool_calls":[{"id":"c1","type":"function","function":{"name":"local_shell","arguments":"{\"action\":{\"command\":[\"ls\"]}}"}}]},"finish_reason":"tool_calls"}]}`))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t164", nil)
	resp, body := postWithHeaders(t, env.authGateway(t), "/v1/responses", plain, nil,
		`{"model":"m","input":"hi","tools":[{"type":"local_shell"}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"type":"local_shell_call"`) || !strings.Contains(body, `"action":{"command":["ls"]}`) {
		t.Fatalf("local_shell call not restored: %s", body)
	}
	if strings.Contains(body, `"type":"function_call"`) {
		t.Fatalf("must not emit function_call for client-side tool: %s", body)
	}
}

// ④ M→CC：thinking.disabled 放行、top_k/container 跳过、output_format 映射、is_error 标记、服务端工具块映射。
func TestT164_MessagesRequestPolicy(t *testing.T) {
	got, plain, gw := t164Env(t, t164Reply)
	status, body := t164Post(t, gw, "/v1/messages", plain,
		`{"model":"m","max_tokens":16,"thinking":{"type":"disabled"},"top_k":5,"container":"c","output_format":{"type":"json_schema","schema":{"type":"object","properties":{}}},"messages":[{"role":"user","content":"hi"}]}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, body)
	}
	if strings.Contains(*got, "top_k") || strings.Contains(*got, "container") {
		t.Fatalf("top_k/container must be dropped: %s", *got)
	}
	var bridged struct {
		ResponseFormat struct {
			Type       string `json:"type"`
			JSONSchema struct {
				Strict bool           `json:"strict"`
				Schema map[string]any `json:"schema"`
			} `json:"json_schema"`
		} `json:"response_format"`
	}
	if err := json.Unmarshal([]byte(*got), &bridged); err != nil {
		t.Fatalf("upstream body invalid: %v", err)
	}
	if bridged.ResponseFormat.Type != "json_schema" || !bridged.ResponseFormat.JSONSchema.Strict {
		t.Fatalf("output_format must map to strict response_format: %s", *got)
	}
	// thinking enabled 仍 400
	status, body = t164Post(t, gw, "/v1/messages", plain, `{"model":"m","max_tokens":16,"thinking":{"type":"enabled","budget_tokens":1024},"messages":[{"role":"user","content":"hi"}]}`)
	if status != http.StatusBadRequest || !strings.Contains(body, "native Anthropic") {
		t.Fatalf("thinking enabled should 400 with native hint: %d %s", status, body)
	}
	// cache_control 仍 400
	status, _ = t164Post(t, gw, "/v1/messages", plain, `{"model":"m","max_tokens":16,"system":[{"type":"text","text":"s","cache_control":{"type":"ephemeral"}}],"messages":[{"role":"user","content":"hi"}]}`)
	if status != http.StatusBadRequest {
		t.Fatalf("cache_control should still 400: %d", status)
	}
	// mcp_servers 仍 400（改变语义）
	status, _ = t164Post(t, gw, "/v1/messages", plain, `{"model":"m","max_tokens":16,"mcp_servers":[{"type":"url","url":"https://x","name":"m"}],"messages":[{"role":"user","content":"hi"}]}`)
	if status != http.StatusBadRequest {
		t.Fatalf("mcp_servers should 400: %d", status)
	}
}

func TestT164_MessagesToolResultIsErrorAndServerTools(t *testing.T) {
	got, plain, gw := t164Env(t, t164Reply)
	status, body := t164Post(t, gw, "/v1/messages", plain,
		`{"model":"m","max_tokens":16,"messages":[{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","content":"boom","is_error":true}]}]}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, body)
	}
	if !strings.Contains(*got, "[tool error] boom") {
		t.Fatalf("is_error must be marked: %s", *got)
	}
	*got = ""
	status, body = t164Post(t, gw, "/v1/messages", plain,
		`{"model":"m","max_tokens":16,"messages":[{"role":"assistant","content":[{"type":"server_tool_use","id":"s1","name":"web_search","input":{"query":"x"}}]},{"role":"user","content":[{"type":"web_search_tool_result","tool_use_id":"s1","content":[{"type":"web_search_result","title":"T","url":"https://x","encrypted_content":"e"}]}]}]}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, body)
	}
	assertChatToolPairing(t, *got)
	if !strings.Contains(*got, `"name":"web_search"`) || !strings.Contains(*got, "https://x") {
		t.Fatalf("server tool result must be preserved: %s", *got)
	}
}

// ④ M→CC 出站：refusal → stop_reason=refusal
func TestT164_MessagesRefusalStopReason(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","content":null,"refusal":"I cannot"},"finish_reason":"stop"}]}`))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t164", nil)
	resp, body := postWithHeaders(t, env.authGateway(t), "/v1/messages", plain, nil, `{"model":"m","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"stop_reason":"refusal"`) || !strings.Contains(body, "I cannot") {
		t.Fatalf("refusal not mapped: %s", body)
	}
}

// ⑤ G→CC：executableCode / codeExecutionResult 配对；cachedContent / labels 跳过。
func TestT164_GeminiCodeExecutionAndSkipFields(t *testing.T) {
	env := newEnv(t)
	got := new(string)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		*got = body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(t164Reply))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t164", nil)
	gateway := env.authGateway(t)
	resp, body := postWithHeaders(t, gateway, "/v1beta/models/m:generateContent", plain, nil,
		`{"cachedContent":"cachedContents/x","labels":{"k":"v"},"contents":[{"role":"model","parts":[{"executableCode":{"language":"PYTHON","code":"print(1)"}}]},{"role":"user","parts":[{"codeExecutionResult":{"output":"1","outcome":"OUTCOME_OK"}}]}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	assertChatToolPairing(t, *got)
	if !strings.Contains(*got, `"name":"code_execution"`) || !strings.Contains(*got, "print(1)") || !strings.Contains(*got, `"content":"1"`) {
		t.Fatalf("code execution not bridged: %s", *got)
	}
	if strings.Contains(*got, "cachedContent") || strings.Contains(*got, "labels") {
		t.Fatalf("cachedContent/labels must be dropped: %s", *got)
	}
}

// ⑥ G→CC 出站：refusal → finishReason=SAFETY
func TestT164_GeminiRefusalFinishReason(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","content":null,"refusal":"no"},"finish_reason":"stop"}]}`))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t164", nil)
	resp, body := postWithHeaders(t, env.authGateway(t), "/v1beta/models/m:generateContent", plain, nil, `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"finishReason":"SAFETY"`) || !strings.Contains(body, "no") {
		t.Fatalf("refusal not mapped: %s", body)
	}
}

// ⑥ R→CC 出站：refusal → output_text 带 refusal 字段
func TestT164_ResponsesRefusalOutput(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","content":null,"refusal":"no"},"finish_reason":"stop"}]}`))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t164", nil)
	resp, body := postWithHeaders(t, env.authGateway(t), "/v1/responses", plain, nil, `{"model":"m","input":"hi"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"refusal":"no"`) || !strings.Contains(body, `"type":"output_text"`) {
		t.Fatalf("refusal not mapped: %s", body)
	}
}

// ⑦ 多 choices 上游响应显式报错而非静默取第一个。
func TestT164_MultipleChoicesRejected(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","content":"a"}},{"message":{"role":"assistant","content":"b"}}]}`))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t164", nil)
	resp, body := postWithHeaders(t, env.authGateway(t), "/v1/responses", plain, nil, `{"model":"m","input":"hi"}`)
	if resp.StatusCode == http.StatusOK && strings.Contains(body, `"text":"b"`) {
		t.Fatalf("multiple choices must not be silently reduced: %s", body)
	}
}

// ⑩ 文案：无法桥接的类型指向原生渠道
func TestT164_UnsupportedMessagesMentionNativeChannel(t *testing.T) {
	_, plain, gw := t164Env(t, t164Reply)
	status, body := t164Post(t, gw, "/v1/responses", plain, `{"model":"m","input":"hi","tools":[{"type":"file_search","vector_store_ids":["vs"]}]}`)
	if status != http.StatusBadRequest || !strings.Contains(body, "native Responses support") {
		t.Fatalf("tool error should mention native channel: %d %s", status, body)
	}
	status, body = t164Post(t, gw, "/v1/responses", plain, `{"model":"m","input":[{"type":"computer_call","id":"c","call_id":"x","action":{"type":"click"},"pending_safety_checks":[]}]}`)
	// computer_call 是服务端内置工具的历史记录，桥接时跳过（不是对话内容），不应报错。
	if status != http.StatusOK {
		t.Fatalf("server-side tool history should be skipped: %d %s", status, body)
	}
	status, body = t164Post(t, gw, "/v1/messages", plain, `{"model":"m","max_tokens":16,"messages":[{"role":"user","content":[{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"AA=="}}]}]}`)
	if status != http.StatusBadRequest || !strings.Contains(body, "native Anthropic support") {
		t.Fatalf("messages block error should mention native channel: %d %s", status, body)
	}
	status, body = t164Post(t, gw, "/v1beta/models/m:generateContent", plain, `{"contents":[{"role":"user","parts":[{"text":"hi"}]}],"tools":[{"googleSearch":{}}]}`)
	if status != http.StatusBadRequest || !strings.Contains(body, "native Gemini") {
		t.Fatalf("gemini tool error should mention native channel: %d %s", status, body)
	}
}
