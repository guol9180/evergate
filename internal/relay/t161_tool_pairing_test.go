package relay

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type capturedChatMessage struct {
	Role       string         `json:"role"`
	ToolCallID string         `json:"tool_call_id"`
	ToolCalls  []chatToolCall `json:"tool_calls"`
}

// assertChatToolPairing 校验 Chat 工具契约：assistant.tool_calls 有非空唯一 id，
// 且每条 tool 消息的 tool_call_id 都能在前文 assistant.tool_calls 中找到。
func assertChatToolPairing(t *testing.T, body string) {
	t.Helper()
	var req struct {
		Messages []capturedChatMessage `json:"messages"`
	}
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatalf("upstream body is not valid JSON: %v\n%s", err, body)
	}
	seen := make(map[string]bool)
	for i, msg := range req.Messages {
		if msg.Role == "assistant" {
			for _, call := range msg.ToolCalls {
				if call.ID == "" {
					t.Fatalf("messages[%d].tool_calls has empty id: %s", i, body)
				}
				if seen[call.ID] {
					t.Fatalf("messages[%d].tool_calls id %q duplicated: %s", i, call.ID, body)
				}
				seen[call.ID] = true
			}
		}
		if msg.Role == "tool" {
			if msg.ToolCallID == "" {
				t.Fatalf("messages[%d] role=tool missing tool_call_id: %s", i, body)
			}
			if !seen[msg.ToolCallID] {
				t.Fatalf("messages[%d] tool_call_id %q has no matching assistant tool_call: %s", i, msg.ToolCallID, body)
			}
		}
	}
}

func TestNormalizeChatToolMessagesRepairsOrphans(t *testing.T) {
	msgs := []chatMessage{
		{Role: "assistant", ToolCalls: []chatToolCall{
			{ID: "", Type: "function", Function: chatCallFunc{Name: "exec_command", Arguments: "{}"}},
			{ID: "dup", Type: "function", Function: chatCallFunc{Name: "write_stdin", Arguments: "{}"}},
			{ID: "dup", Type: "function", Function: chatCallFunc{Name: "write_stdin", Arguments: "{}"}},
		}},
		{Role: "tool", ToolCallID: "dup", Content: "a"},
		{Role: "tool", ToolName: "browser_tabs", Content: "tabs"}, // 孤立输出：无 call_id
	}
	got := normalizeChatToolMessages(msgs)
	body, err := json.Marshal(map[string]any{"messages": got})
	if err != nil {
		t.Fatal(err)
	}
	assertChatToolPairing(t, string(body))
	// 孤立输出应补出带 browser_tabs 名称的 assistant tool_call。
	if !strings.Contains(string(body), `"name":"browser_tabs"`) {
		t.Fatalf("orphan output should synthesize a named tool call: %s", body)
	}
}

func TestResponsesBridgeRepairsOrphanToolOutput(t *testing.T) {
	env := newEnv(t)
	var gotBody string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotBody = body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t161-responses", nil)
	gateway := env.authGateway(t)

	request := `{"model":"m","stream":false,"input":[
		{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]},
		{"type":"function_call","call_id":"call_1","name":"exec_command","arguments":"{}"},
		{"type":"function_call_output","call_id":"call_1","output":"ok"},
		{"type":"function_call_output","call_id":"","name":"browser_tabs","output":"tabs"}
	]}`
	resp, body := postWithHeaders(t, gateway, "/v1/responses", plain, nil, request)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	assertChatToolPairing(t, gotBody)
	if !strings.Contains(gotBody, `"name":"browser_tabs"`) {
		t.Fatalf("orphan browser_tabs output should carry a synthesized call: %s", gotBody)
	}
}

func TestMessagesBridgeRepairsMissingToolIDs(t *testing.T) {
	env := newEnv(t)
	var gotBody string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotBody = body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t161-messages", nil)
	gateway := env.authGateway(t)

	request := `{"model":"m","max_tokens":16,"messages":[
		{"role":"assistant","content":[{"type":"tool_use","id":"","name":"lookup","input":{}}]},
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"","content":"ok"}]}
	]}`
	resp, body := postWithHeaders(t, gateway, "/v1/messages", plain, nil, request)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	assertChatToolPairing(t, gotBody)
}

func TestGeminiBridgeRepairsOrphanFunctionResponse(t *testing.T) {
	env := newEnv(t)
	var gotBody string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotBody = body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"gemini-alias"}, nil, "sk-1")
	_, plain := env.addToken(t, "t161-gemini", nil)
	gateway := env.authGateway(t)

	request := `{"contents":[{"role":"user","parts":[{"functionResponse":{"name":"lookup","response":{"result":"ok"}}}]}]}`
	resp, body := postWithHeaders(t, gateway, "/v1beta/models/gemini-alias:generateContent", plain, nil, request)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	assertChatToolPairing(t, gotBody)
	if !strings.Contains(gotBody, `"name":"lookup"`) {
		t.Fatalf("orphan functionResponse should synthesize a matching functionCall: %s", gotBody)
	}
}

func TestChatToolCallWithoutIDGetsStableCallIDInResponsesBridge(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","tool_calls":[{"id":"","type":"function","function":{"name":"exec_command","arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t161-response-id", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/responses", plain, nil,
		`{"model":"m","stream":false,"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"call_id":"call_eg_1"`) {
		t.Fatalf("missing upstream call id should be synthesized: %s", body)
	}
}

func TestResponsesStreamToolCallWithoutIDUsesStableCallID(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w,
			`data: {"id":"c1","choices":[{"delta":{"tool_calls":[{"index":0,"id":"","type":"function","function":{"name":"exec_command","arguments":"{\"cmd\":"}}]}}]}`+"\n\n",
			`data: {"id":"c1","choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"ls\"}"}}]},"finish_reason":"tool_calls"}]}`+"\n\n",
			"data: [DONE]\n\n",
		)
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t161-stream-id", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/responses", plain, nil,
		`{"model":"m","stream":true,"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"call_id":"call_eg_1"`) {
		t.Fatalf("stream tool item should use synthesized call_id: %s", body)
	}
	if strings.Contains(body, `"call_id":""`) {
		t.Fatalf("stream tool item must not emit empty call_id: %s", body)
	}
	if strings.Contains(body, `"id":"c1"`) {
		t.Fatalf("response.id must stay stable between created and completed: %s", body)
	}
	if !strings.Contains(body, `"arguments":"{\"cmd\":\"ls\"}"`) {
		t.Fatalf("stream arguments should be preserved: %s", body)
	}
}
