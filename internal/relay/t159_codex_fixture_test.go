package relay

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// loadCodexFixture 读取脱敏后的真实 Codex 0.173.0 请求（隔离 CODEX_HOME + 本地捕获服务抓取）。
func loadCodexFixture(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/clients/codex_0173_responses_request.json")
	if err != nil {
		t.Fatalf("read codex fixture: %v", err)
	}
	return body
}

// 真实 Codex exec 请求必须能桥接为 Chat Completions：developer 提示成为 system、namespace 工具扁平化、
// web_search（非 external）被跳过、include / reasoning.summary 静默降级。
func TestCodex0173ExecRequestBridges(t *testing.T) {
	body := loadCodexFixture(t)
	converted, registry, err := responsesToChat(body)
	if err != nil {
		t.Fatalf("real codex request must bridge, got: %v", err)
	}
	var req chatRequest
	if err := json.Unmarshal(converted, &req); err != nil {
		t.Fatalf("converted body: %v", err)
	}
	if req.Stream != true {
		t.Fatalf("codex always streams, got stream=%v", req.Stream)
	}
	// 第一条 input 是 developer 角色，必须成为 system
	if len(req.Messages) == 0 || req.Messages[0].Role != "system" {
		t.Fatalf("developer message must map to system, got %+v", req.Messages)
	}
	// tools：7 个顶层 function + namespace 里 5 个 = 12；web_search 被跳过
	if len(req.Tools) != 12 {
		names := make([]string, 0, len(req.Tools))
		for _, tool := range req.Tools {
			names = append(names, tool.Function.Name)
		}
		t.Fatalf("tools = %d [%s], want 12 (7 function + 5 namespace)", len(req.Tools), strings.Join(names, ","))
	}
	for _, tool := range req.Tools {
		if tool.Type != "function" {
			t.Fatalf("only function tools may reach chat upstream, got %q", tool.Type)
		}
	}
	// namespace 工具名必须是 <namespace>__<name> 形态，且能在注册表里反查
	found := false
	for _, tool := range req.Tools {
		if strings.HasPrefix(tool.Function.Name, "multi_agent_v1") && strings.Contains(tool.Function.Name, "close_agent") {
			found = true
			id := registry.Identity(tool.Function.Name)
			if id.Namespace != "multi_agent_v1" || id.Name != "close_agent" {
				t.Fatalf("namespace identity lost: %+v", id)
			}
		}
	}
	if !found {
		t.Fatal("namespace tool multi_agent_v1/close_agent not found in bridged tools")
	}
	if strings.Contains(string(converted), "web_search") {
		t.Fatal("non-external web_search must be dropped")
	}
}

// Codex 二进制里识别但本次 exec 未发送的顶层字段：必须静默跳过而不是 400。
func TestCodexKnownOptionalFieldsAreAccepted(t *testing.T) {
	extra := map[string]any{
		"service_tier":         "priority",
		"prompt_cache_options": map[string]any{"ttl": "30m"},
		"access_programs":      []any{"program_a"},
		"request_country":      "US",
		"generate":             true,
		"stream_options":       map[string]any{"include_usage": true},
	}
	for field, value := range extra {
		t.Run(field, func(t *testing.T) {
			body := `{"model":"m","input":"hi","` + field + `":` + mustJSON(value) + `}`
			if _, _, err := responsesToChat([]byte(body)); err != nil {
				t.Fatalf("known codex field %q must not be rejected: %v", field, err)
			}
		})
	}
}

// 未知字段不再 400：记 warn 日志后跳过，避免 Codex 下一个新字段再炸。
func TestUnknownResponsesFieldIsSkippedNotRejected(t *testing.T) {
	body := `{"model":"m","input":"hi","some_future_field":{"x":1}}`
	converted, _, err := responsesToChat([]byte(body))
	if err != nil {
		t.Fatalf("unknown field must be skipped, got: %v", err)
	}
	if strings.Contains(string(converted), "some_future_field") {
		t.Fatal("unknown field must not leak into the chat request")
	}
}

// stream_options.include_usage 必须映射为 Chat 的同名字段：Codex 依赖它拿到最终 usage。
func TestCodexStreamOptionsIncludeUsageIsForwarded(t *testing.T) {
	body := `{"model":"m","stream":true,"input":"hi","stream_options":{"include_usage":true}}`
	converted, _, err := responsesToChat([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	var req chatRequest
	if err := json.Unmarshal(converted, &req); err != nil {
		t.Fatal(err)
	}
	if req.StreamOptions == nil || !req.StreamOptions.IncludeUsage {
		t.Fatalf("stream_options.include_usage must be forwarded, got %+v", req.StreamOptions)
	}
	// 非流式时不带 stream_options，避免上游拒绝
	nonStream := `{"model":"m","input":"hi","stream_options":{"include_usage":true}}`
	converted, _, _ = responsesToChat([]byte(nonStream))
	if strings.Contains(string(converted), "stream_options") {
		t.Fatal("non-stream request must not carry stream_options")
	}
}

// Codex 用过 shell 工具后会把 local_shell_call / shell_call 回传进历史：必须转为 function_call / tool 消息，
// 且随后的 output 按 call_id 配对，不能 400。
func TestCodexShellCallHistoryIsBridged(t *testing.T) {
	cases := []struct {
		callType, outputType string
	}{
		{"local_shell_call", "local_shell_call_output"},
		{"shell_call", "shell_call_output"},
	}
	for _, tc := range cases {
		t.Run(tc.callType, func(t *testing.T) {
			body := `{"model":"m","input":[` +
				`{"type":"message","role":"user","content":"list files"},` +
				`{"type":"` + tc.callType + `","id":"lsh_1","call_id":"call_shell","status":"completed","action":{"type":"exec","command":["ls"],"cwd":"/tmp"}},` +
				`{"type":"` + tc.outputType + `","id":"lsho_1","call_id":"call_shell","output":"a.txt\nb.txt"},` +
				`{"type":"message","role":"user","content":"now cat a.txt"}]}`
			converted, _, err := responsesToChat([]byte(body))
			if err != nil {
				t.Fatalf("%s history must bridge, got: %v", tc.callType, err)
			}
			var req chatRequest
			if err := json.Unmarshal(converted, &req); err != nil {
				t.Fatal(err)
			}
			// user → assistant(tool_calls) → tool → user
			if len(req.Messages) != 4 {
				t.Fatalf("messages = %d, want 4: %+v", len(req.Messages), req.Messages)
			}
			call := req.Messages[1]
			if call.Role != "assistant" || len(call.ToolCalls) != 1 || call.ToolCalls[0].ID != "call_shell" {
				t.Fatalf("tool call message = %+v", call)
			}
			if call.ToolCalls[0].Function.Name != shellCallToolName(tc.callType) {
				t.Fatalf("tool name = %q", call.ToolCalls[0].Function.Name)
			}
			var args map[string]any
			if err := json.Unmarshal([]byte(call.ToolCalls[0].Function.Arguments), &args); err != nil {
				t.Fatalf("arguments must be the serialized item: %v", err)
			}
			if args["call_id"] != "call_shell" {
				t.Fatalf("arguments must preserve the original item: %s", call.ToolCalls[0].Function.Arguments)
			}
			tool := req.Messages[2]
			if tool.Role != "tool" || tool.ToolCallID != "call_shell" || tool.Content.(string) != "a.txt\nb.txt" {
				t.Fatalf("tool output message = %+v", tool)
			}
		})
	}
}

// Codex 内部审批 / 引用类 item 不是对话内容：必须跳过，不能落到 unsupported 兜底。
func TestCodexInternalItemsAreSkipped(t *testing.T) {
	body := `{"model":"m","input":[` +
		`{"type":"item_reference","id":"ref_1"},` +
		`{"type":"apply_patch_approval_request","id":"apr_1"},` +
		`{"type":"message","role":"user","content":"hi"}]}`
	converted, _, err := responsesToChat([]byte(body))
	if err != nil {
		t.Fatalf("internal items must be skipped, got: %v", err)
	}
	var req chatRequest
	if err := json.Unmarshal(converted, &req); err != nil {
		t.Fatal(err)
	}
	if len(req.Messages) != 1 {
		t.Fatalf("only the message must survive, got %+v", req.Messages)
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
