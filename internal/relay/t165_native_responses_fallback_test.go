package relay

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

const t165Unsupported = `{"error":{"message":"input items may be messages, function calls, function call outputs and reasoning. Item references need stored responses, which are not kept.","type":"invalid_request_error","code":"unsupported_input_item","param":"input"}}`

// 原生 Responses 上游只实现部分 input item 时，网关应在同渠道自动回退到 Chat 桥接，
// 而不是把 unsupported_input_item 当作客户端错误直接透传。
func TestNativeResponsesUnsupportedItemFallsBackToChat(t *testing.T) {
	env := newEnv(t)
	var nativeHits, chatHits atomic.Int64
	var chatBody string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/responses":
			nativeHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(t165Unsupported))
		case "/v1/chat/completions":
			chatHits.Add(1)
			chatBody = body
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","content":"bridged ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	env.addResponsesChannel(t, "native-partial", up.server.URL+"/v1", 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t165", nil)
	gateway := env.authGateway(t)

	request := `{"model":"m","stream":false,"input":[
		{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]},
		{"type":"custom_tool_call","call_id":"c1","name":"apply_patch","input":"*** Begin Patch"},
		{"type":"custom_tool_call_output","call_id":"c1","output":"ok"},
		{"type":"message","role":"user","content":[{"type":"input_text","text":"go on"}]}
	]}`
	resp, body := postWithHeaders(t, gateway, "/v1/responses", plain, nil, request)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "bridged ok") {
		t.Fatalf("should fall back to Chat bridge: %d %s", resp.StatusCode, body)
	}
	if nativeHits.Load() != 1 || chatHits.Load() != 1 {
		t.Fatalf("hits native=%d chat=%d, want 1/1", nativeHits.Load(), chatHits.Load())
	}
	if !strings.Contains(chatBody, `"role":"assistant"`) || !strings.Contains(chatBody, `"name":"apply_patch"`) {
		t.Fatalf("custom tool history should be bridged: %s", chatBody)
	}

	// 每次请求都先走原生；上游仍然明确不支持时再回退，不做渠道级永久降级。
	resp2, body2 := postWithHeaders(t, gateway, "/v1/responses", plain, nil, request)
	if resp2.StatusCode != http.StatusOK || !strings.Contains(body2, "bridged ok") {
		t.Fatalf("second request should bridge directly: %d %s", resp2.StatusCode, body2)
	}
	if nativeHits.Load() != 2 || chatHits.Load() != 2 {
		t.Fatalf("native should be tried first each time: native=%d chat=%d, want 2/2", nativeHits.Load(), chatHits.Load())
	}
}

// 需要原生状态（previous_response_id / store / background）的请求不能回退到 Chat 桥接，
// 应保留上游的明确错误。
func TestNativeResponsesStatefulRequestDoesNotFallback(t *testing.T) {
	env := newEnv(t)
	var chatHits atomic.Int64
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/responses":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(t165Unsupported))
		case "/v1/chat/completions":
			chatHits.Add(1)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	env.addResponsesChannel(t, "native-partial", up.server.URL+"/v1", 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t165", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/responses", plain, nil,
		`{"model":"m","previous_response_id":"resp_1","input":"hi"}`)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "unsupported_input_item") {
		t.Fatalf("stateful request should keep upstream error: %d %s", resp.StatusCode, body)
	}
	if chatHits.Load() != 0 {
		t.Fatalf("stateful request must not fall back to Chat bridge")
	}
}
