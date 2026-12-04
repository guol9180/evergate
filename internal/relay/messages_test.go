package relay

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func writeSSEEvents(w http.ResponseWriter, events ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	for _, event := range events {
		_, _ = io.WriteString(w, event)
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func TestMessagesNativePassthroughNonStream(t *testing.T) {
	env := newEnv(t)
	var gotPath, gotAPIKey, gotAuthorization, gotVersion, gotBeta, gotBody string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("x-api-key")
		gotAuthorization = r.Header.Get("Authorization")
		gotVersion = r.Header.Get("anthropic-version")
		gotBeta = r.Header.Get("anthropic-beta")
		gotBody = body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"text","text":"hi"}],"model":"claude-3-5-sonnet","stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":5,"output_tokens":2}}`))
	})
	env.addAnthropicChannel(t, "anthropic", up.server.URL, 0, []string{"claude-3-5-sonnet"}, nil, "sk-ant")
	_, plain := env.addToken(t, "messages-native", nil)
	gateway := env.authGateway(t)

	request := `{"model":"claude-3-5-sonnet","max_tokens":64,"system":[{"type":"text","text":"be nice","cache_control":{"type":"ephemeral"}}],"messages":[{"role":"user","content":[{"type":"text","text":"hello","cache_control":{"type":"ephemeral"}}]}],"thinking":{"type":"enabled","budget_tokens":1024},"stream":false}`
	resp, body := postWithHeaders(t, gateway, "/v1/messages", plain, map[string]string{
		"anthropic-version": "2023-06-01",
		"anthropic-beta":    "prompt-caching-2024-07-31",
	}, request)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"msg_1"`) {
		t.Fatalf("native response not passed through: %s", body)
	}
	if gotPath != "/v1/messages" || gotAPIKey != "sk-ant" || gotAuthorization != "" {
		t.Fatalf("upstream auth/path = path %s api-key %q authorization %q", gotPath, gotAPIKey, gotAuthorization)
	}
	if gotVersion != "2023-06-01" || gotBeta != "prompt-caching-2024-07-31" {
		t.Fatalf("anthropic headers = version %q beta %q", gotVersion, gotBeta)
	}
	if !strings.Contains(gotBody, `"thinking"`) || !strings.Contains(gotBody, `"cache_control"`) {
		t.Fatalf("native body lost state fields: %s", gotBody)
	}
	if hits := up.hits.Load(); hits != 1 {
		t.Fatalf("upstream hits = %d, want 1", hits)
	}
}

func TestMessagesNativeStreamPassthrough(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w,
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"claude-3-5-sonnet\",\"content\":[],\"stop_reason\":null,\"stop_sequence\":null,\"usage\":{\"input_tokens\":7,\"output_tokens\":1}}}\n\n",
			"event: ping\ndata: {\"type\":\"ping\"}\n\n",
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"hello\"}}\n\n",
			"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n",
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\",\"stop_sequence\":null},\"usage\":{\"output_tokens\":3}}\n\n",
			"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n",
		)
	})
	env.addAnthropicChannel(t, "anthropic", up.server.URL, 0, []string{"claude-3-5-sonnet"}, nil, "sk-ant")
	token, plain := env.addToken(t, "messages-stream", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/messages", plain, nil,
		`{"model":"claude-3-5-sonnet","max_tokens":64,"messages":[{"role":"user","content":"hi"}],"stream":true}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	for _, want := range []string{"event: message_start", "event: ping", "event: content_block_delta", "event: message_stop"} {
		if !strings.Contains(body, want) {
			t.Fatalf("stream missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "[DONE]") {
		t.Fatalf("messages stream must not synthesize [DONE]: %s", body)
	}
	logs := logsForToken(t, env, token.ID)
	if len(logs) != 1 || logs[0].PromptTokens != 7 || logs[0].CompletionTokens != 3 {
		t.Fatalf("messages stream usage log = %#v", logs)
	}
}

func TestMessagesNativeStreamFailoverBeforeFirstEvent(t *testing.T) {
	env := newEnv(t)
	failing := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w, "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"busy\"}}\n\n")
	})
	healthy := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w,
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_2\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"claude-3-5-sonnet\",\"content\":[],\"usage\":{\"input_tokens\":2,\"output_tokens\":1}}}\n\n",
			"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n",
		)
	})
	env.addAnthropicChannel(t, "primary", failing.server.URL, 0, []string{"claude-3-5-sonnet"}, nil, "sk-a")
	env.addAnthropicChannel(t, "backup", healthy.server.URL, 1, []string{"claude-3-5-sonnet"}, nil, "sk-b")
	token, plain := env.addToken(t, "messages-failover", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/messages", plain, nil,
		`{"model":"claude-3-5-sonnet","max_tokens":64,"messages":[{"role":"user","content":"hi"}],"stream":true}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"msg_2"`) {
		t.Fatalf("failover response: %d %s", resp.StatusCode, body)
	}
	if failing.hits.Load() != 1 || healthy.hits.Load() != 1 {
		t.Fatalf("hits = %d/%d, want 1/1", failing.hits.Load(), healthy.hits.Load())
	}
	logs := logsForToken(t, env, token.ID)
	if len(logs) != 1 || len(logs[0].RetryTrace) != 2 {
		t.Fatalf("failover trace = %#v", logs)
	}
	if logs[0].RetryTrace[0].ErrorType != "transient" {
		t.Fatalf("first attempt error type = %q, want transient", logs[0].RetryTrace[0].ErrorType)
	}
}

func TestMessagesPreamblePingSurvivesFailover(t *testing.T) {
	env := newEnv(t)
	failing := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w,
			": pending\n\n",
			"event: ping\ndata: {\"type\":\"ping\"}\n\n",
		)
	})
	healthy := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w,
			": ready\n\n",
			"event: ping\ndata: {\"type\":\"ping\"}\n\n",
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_3\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"claude-3-5-sonnet\",\"content\":[],\"usage\":{\"input_tokens\":2,\"output_tokens\":1}}}\n\n",
			"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n",
		)
	})
	env.addAnthropicChannel(t, "primary", failing.server.URL, 0, []string{"claude-3-5-sonnet"}, nil, "sk-a")
	env.addAnthropicChannel(t, "backup", healthy.server.URL, 1, []string{"claude-3-5-sonnet"}, nil, "sk-b")
	_, plain := env.addToken(t, "messages-preamble", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/messages", plain, nil,
		`{"model":"claude-3-5-sonnet","max_tokens":64,"messages":[{"role":"user","content":"hi"}],"stream":true}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"msg_3"`) {
		t.Fatalf("preamble failover response: %d %s", resp.StatusCode, body)
	}
	if strings.Contains(body, "pending") || !strings.Contains(body, "ready") ||
		strings.Count(body, "event: ping") != 1 {
		t.Fatalf("preamble was lost or duplicated: %s", body)
	}
}

// T167：Messages 只做原生直连。只有 Chat 渠道时不桥接，返回稳定错误码且不打上游。
func TestMessagesRequiresNativeChannel(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		t.Errorf("Messages request must not be bridged to a Chat channel")
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"gpt-x"}, nil, "sk-chat")
	_, plain := env.addToken(t, "messages-native-required", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/messages", plain, nil,
		`{"model":"gpt-x","max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, `"code":"messages_native_required"`) {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, "native Messages support") {
		t.Fatalf("error should explain the Messages profile requirement: %s", body)
	}
	resp, body = postWithHeaders(t, gateway, "/v1/messages", plain, nil,
		`{"model":"gpt-x","max_tokens":64,"stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, `"code":"messages_native_required"`) {
		t.Fatalf("stream status = %d body = %s", resp.StatusCode, body)
	}
	if hits := up.hits.Load(); hits != 0 {
		t.Fatalf("upstream hits = %d, want 0", hits)
	}
}

func TestMessagesStreamDoesNotRetryAfterFirstEvent(t *testing.T) {
	env := newEnv(t)
	first := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w,
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"claude-3-5-sonnet\",\"content\":[],\"usage\":{\"input_tokens\":2,\"output_tokens\":1}}}\n\n",
		)
	})
	second := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		t.Errorf("must not retry after first event was written")
	})
	env.addAnthropicChannel(t, "primary", first.server.URL, 0, []string{"claude-3-5-sonnet"}, nil, "sk-a")
	env.addAnthropicChannel(t, "backup", second.server.URL, 1, []string{"claude-3-5-sonnet"}, nil, "sk-b")
	_, plain := env.addToken(t, "messages-no-retry", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/messages", plain, nil,
		`{"model":"claude-3-5-sonnet","max_tokens":64,"messages":[{"role":"user","content":"hi"}],"stream":true}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, "event: message_start") || !strings.Contains(body, "event: error") {
		t.Fatalf("stream should start then surface interruption: %s", body)
	}
	if first.hits.Load() != 1 || second.hits.Load() != 0 {
		t.Fatalf("hits = %d/%d, want 1/0", first.hits.Load(), second.hits.Load())
	}
}

func TestMessagesAcceptsXAPIKeyAuth(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","content":[],"usage":{"input_tokens":1,"output_tokens":1}}`))
	})
	env.addAnthropicChannel(t, "anthropic", up.server.URL, 0, []string{"claude-3-5-sonnet"}, nil, "sk-ant")
	_, plain := env.addToken(t, "messages-x-api-key", nil)
	gateway := env.authGateway(t)

	req, err := http.NewRequest(http.MethodPost, gateway.URL+"/v1/messages",
		strings.NewReader(`{"model":"claude-3-5-sonnet","max_tokens":32,"messages":[{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("x-api-key", plain)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d body = %s", resp.StatusCode, data)
	}
}

func TestMessagesCountTokensNativeOnly(t *testing.T) {
	env := newEnv(t)
	var gotPath string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"input_tokens":42}`))
	})
	env.addAnthropicChannel(t, "anthropic", up.server.URL, 0, []string{"claude-3-5-sonnet"}, nil, "sk-ant")
	_, plain := env.addToken(t, "messages-count", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/messages/count_tokens", plain, nil,
		`{"model":"claude-3-5-sonnet","messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"input_tokens":42`) {
		t.Fatalf("count_tokens response: %d %s", resp.StatusCode, body)
	}
	if gotPath != "/v1/messages/count_tokens" {
		t.Fatalf("count_tokens path = %s", gotPath)
	}

	env2 := newEnv(t)
	env2.addChannel(t, "chat", up.server.URL, 0, []string{"gpt-x"}, nil, "sk-chat")
	_, plain2 := env2.addToken(t, "messages-count-bridge", nil)
	gateway2 := env2.authGateway(t)
	resp, body = postWithHeaders(t, gateway2, "/v1/messages/count_tokens", plain2, nil,
		`{"model":"gpt-x","messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, `"code":"messages_native_required"`) {
		t.Fatalf("bridge count_tokens response: %d %s", resp.StatusCode, body)
	}
}

func TestMessagesUpstreamErrorUsesOpenAIEnvelope(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"max_tokens is required"}}`))
	})
	env.addAnthropicChannel(t, "anthropic", up.server.URL, 0, []string{"claude-3-5-sonnet"}, nil, "sk-ant")
	_, plain := env.addToken(t, "messages-error", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/messages", plain, nil,
		`{"model":"claude-3-5-sonnet","messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	for _, want := range []string{`"code":"invalid_request_error"`, `"message":"max_tokens is required"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("error envelope missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, `"type":"error","error"`) {
		t.Fatalf("Anthropic error body leaked upstream shape: %s", body)
	}
}
