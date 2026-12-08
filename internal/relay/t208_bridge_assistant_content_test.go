package relay

import (
	"encoding/json"
	"strings"
	"testing"
)

// T208：只带 tool_calls 的 assistant 消息在桥接体里必须带字符串 content（空串），
// 严格校验的上游（command-code-goat 的 Zod 校验）不接受缺省 / undefined 的 content。
func TestT208_BridgedAssistantToolCallMessagesCarryStringContent(t *testing.T) {
	body := `{"model":"m","stream":false,"input":[
		{"type":"message","role":"user","content":[{"type":"input_text","text":"run the tests"}]},
		{"type":"function_call","call_id":"call_1","name":"exec_command","arguments":"{\"cmd\":\"go test\"}"},
		{"type":"function_call","call_id":"call_2","name":"exec_command","arguments":"{\"cmd\":\"go vet\"}"},
		{"type":"function_call_output","call_id":"call_1","output":"ok"},
		{"type":"function_call_output","call_id":"call_2","output":"ok"},
		{"type":"message","role":"assistant","content":[{"type":"output_text","text":"all green"}]},
		{"type":"message","role":"user","content":[{"type":"input_text","text":"thanks"}]}
	]}`
	converted, _, err := responsesToChat([]byte(body))
	if err != nil {
		t.Fatalf("bridge: %v", err)
	}
	var wire []map[string]json.RawMessage
	var req struct {
		Messages []map[string]json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(converted, &req); err != nil {
		t.Fatalf("decode bridged body: %v", err)
	}
	wire = req.Messages
	if len(wire) != 6 {
		t.Fatalf("messages = %d, want user / assistant(2 tool calls) / tool / tool / assistant(text) / user", len(wire))
	}
	assertStringContent := func(i int, want string) {
		t.Helper()
		raw, ok := wire[i]["content"]
		if !ok {
			t.Fatalf("messages[%d] has no content key: %s", i, wire[i])
		}
		var got string
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("messages[%d].content = %s, want JSON string", i, raw)
		}
		if got != want {
			t.Fatalf("messages[%d].content = %q, want %q", i, got, want)
		}
	}
	// 两次工具调用并入一条 assistant 消息：content 为空串而不是缺省
	if role := string(wire[1]["role"]); role != `"assistant"` || !strings.Contains(string(wire[1]["tool_calls"]), "call_2") {
		t.Fatalf("messages[1] should be one assistant message carrying both tool calls: %s", wire[1])
	}
	assertStringContent(1, "")
	// 带正文的 assistant 消息保留正文
	assertStringContent(4, "all green")
}
