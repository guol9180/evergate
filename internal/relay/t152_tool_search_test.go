package relay

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Codex 新版会在 Responses 请求里声明 OpenAI 内置的 tool_search 元工具；桥接到 Chat Completions 时
// 丢弃该元工具、被搜索的 function 工具照常传递，而不是整个请求 400。
func TestResponsesToolSearchBridgedAsDropped(t *testing.T) {
	env := newEnv(t)
	var gotBody string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotBody = body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(chatCompletionOK))
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk")
	gateway := env.authGateway(t)
	_, plain := env.addToken(t, "ts", nil)

	body := `{"model":"m","tools":[{"type":"tool_search"},{"type":"function","name":"read_file","parameters":{"type":"object"}}],"input":"hi"}`
	resp, respBody := authPost(t, gateway, "/v1/responses", plain, body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, respBody)
	}
	var req chatRequest
	if err := json.Unmarshal([]byte(gotBody), &req); err != nil {
		t.Fatalf("upstream body: %v %s", err, gotBody)
	}
	if len(req.Tools) == 0 || req.Tools[0].Function.Name != "read_file" {
		t.Fatalf("function tool must still reach upstream: %s", gotBody)
	}
	if strings.Contains(gotBody, "tool_search") {
		t.Fatalf("tool_search must be dropped: %s", gotBody)
	}

	// 历史里的 tool_search 调用记录同样跳过，不影响同轮 function_call / output 的配对
	history := `{"model":"m","input":[{"type":"tool_search_call","id":"ts_1","call_id":"x"},{"type":"function_call","call_id":"call_1","name":"read_file","arguments":"{}"},{"type":"function_call_output","call_id":"call_1","output":"ok"}]}`
	if resp, respBody := authPost(t, gateway, "/v1/responses", plain, history); resp.StatusCode != http.StatusOK {
		t.Fatalf("history with tool_search_call: %d %s", resp.StatusCode, respBody)
	}
	if err := json.Unmarshal([]byte(gotBody), &req); err != nil {
		t.Fatalf("upstream body: %v %s", err, gotBody)
	}
	var toolCalls, toolResults int
	for _, msg := range req.Messages {
		toolCalls += len(msg.ToolCalls)
		if msg.Role == "tool" {
			toolResults++
		}
	}
	if toolCalls != 1 || toolResults != 1 {
		t.Fatalf("function_call pairing broken: calls=%d results=%d body=%s", toolCalls, toolResults, gotBody)
	}
}

// web_search 的 external 变体仍必须显式拒绝：静默丢弃会让模型以为联网了。
func TestResponsesExternalWebSearchStillRejected(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		t.Errorf("unsupported tool must not reach upstream")
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk")
	gateway := env.authGateway(t)
	_, plain := env.addToken(t, "ws", nil)

	body := `{"model":"m","tools":[{"type":"web_search","external_web_access":true}],"input":"hi"}`
	resp, respBody := authPost(t, gateway, "/v1/responses", plain, body)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(respBody, "web_search") {
		t.Fatalf("status = %d body = %s", resp.StatusCode, respBody)
	}
}
