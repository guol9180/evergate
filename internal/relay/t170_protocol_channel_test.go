package relay

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// T170 验收 6：存量多协议渠道（protocol 为空）保留只读兼容——升级后 Chat / Responses / Messages 三种请求
// 仍按旧能力声明路由到它，不会因为未绑定协议而失效。
func TestLegacyMultiprotocolChannelKeepsRouting(t *testing.T) {
	env := newEnv(t)
	paths := make(chan string, 16)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1/messages"):
			_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":1,"output_tokens":1}}`))
		case strings.HasSuffix(r.URL.Path, "/responses"):
			_, _ = w.Write([]byte(`{"id":"resp_1","object":"response","model":"m","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`))
		default:
			_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
		}
	})
	env.addLegacyChannel(t, "legacy-deepseek", up.server.URL, 0, true, true, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "legacy-routing", nil)

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.POST("/v1/chat/completions", TokenAuth(env.db, nil, nil), env.HandleChatCompletions)
	engine.POST("/v1/responses", TokenAuth(env.db, nil, nil), env.HandleResponses)
	engine.POST("/v1/messages", TokenAuth(env.db, nil, nil), env.HandleMessages)
	gw := httptest.NewServer(engine)
	t.Cleanup(gw.Close)

	resp, body := postWithHeaders(t, gw, "/v1/chat/completions", plain, nil, `{"model":"m","messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy chat: %d %s", resp.StatusCode, body)
	}
	if got := <-paths; !strings.HasSuffix(got, "/chat/completions") {
		t.Fatalf("legacy chat path = %s", got)
	}
	// 历史渠道声明了原生 Responses：R→R 透传而不是桥接
	resp, body = postWithHeaders(t, gw, "/v1/responses", plain, nil, `{"model":"m","input":"hi"}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"object":"response"`) {
		t.Fatalf("legacy responses: %d %s", resp.StatusCode, body)
	}
	if got := <-paths; !strings.HasSuffix(got, "/responses") {
		t.Fatalf("legacy responses path = %s", got)
	}
	resp, body = postWithHeaders(t, gw, "/v1/messages", plain, nil, `{"model":"m","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"type":"message"`) {
		t.Fatalf("legacy messages: %d %s", resp.StatusCode, body)
	}
	if got := <-paths; !strings.HasSuffix(got, "/v1/messages") {
		t.Fatalf("legacy messages path = %s", got)
	}

	// 历史 anthropic 预设渠道（type=anthropic，只声明 Messages）：Chat 请求不得打到它的 /chat/completions，
	// 但 Messages 请求仍按旧声明路由；没有 Chat 候选时 Chat 请求返回渠道耗尽而不是误路由。
	env2 := newEnv(t)
	legacyAnthropic := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/chat/completions") {
			t.Errorf("legacy anthropic channel must not receive Chat requests")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":1,"output_tokens":1}}`))
	})
	env2.addLegacyTypedChannel(t, "legacy-anthropic", "anthropic", legacyAnthropic.server.URL, 0, true, false, []string{"m"}, "sk-a")
	_, plain2 := env2.addToken(t, "legacy-anthropic", nil)
	gateway2 := env2.authGateway(t)
	resp2, body2 := postWithHeaders(t, gateway2, "/v1/messages", plain2, nil, `{"model":"m","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`)
	if resp2.StatusCode != http.StatusOK || !strings.Contains(body2, `"type":"message"`) {
		t.Fatalf("legacy anthropic messages: %d %s", resp2.StatusCode, body2)
	}
	resp2, _ = postWithHeaders(t, gateway2, "/v1/chat/completions", plain2, nil, `{"model":"m","messages":[{"role":"user","content":"hi"}]}`)
	if resp2.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("legacy anthropic channel must not serve Chat: %d", resp2.StatusCode)
	}
	if hits, _, _ := legacyAnthropic.snapshot(); hits != 1 {
		t.Fatalf("legacy anthropic channel hits = %d, want 1 (messages only)", hits)
	}
}

// T170 验收 4：单协议渠道严格按协议调度——Chat 请求不会落到 Anthropic / Gemini / Responses 渠道，
// Responses 请求在无原生候选时才回退 Chat 渠道，Messages / Gemini 无原生渠道时返回稳定错误码。
func TestSingleProtocolChannelRoutingMatrix(t *testing.T) {
	env := newEnv(t)
	chatUp := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","content":"chat ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	})
	responsesUp := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"resp_1","object":"response","model":"m","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"responses ok"}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`))
	})
	anthropicUp := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"messages ok"}],"usage":{"input_tokens":1,"output_tokens":1}}`))
	})
	geminiUp := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":"gemini ok"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1}}`))
	})
	env.addChannel(t, "chat", chatUp.server.URL, 0, []string{"m"}, nil, "sk-c")
	env.addResponsesChannel(t, "responses", responsesUp.server.URL, 0, []string{"m"}, nil, "sk-r")
	env.addAnthropicChannel(t, "anthropic", anthropicUp.server.URL, 0, []string{"m"}, nil, "sk-a")
	env.addGeminiChannel(t, "gemini", geminiUp.server.URL, 0, []string{"m"}, nil, "sk-g")
	_, plain := env.addToken(t, "matrix", nil)

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.POST("/v1/chat/completions", TokenAuth(env.db, nil, nil), env.HandleChatCompletions)
	engine.POST("/v1/responses", TokenAuth(env.db, nil, nil), env.HandleResponses)
	engine.POST("/v1/messages", TokenAuth(env.db, nil, nil), env.HandleMessages)
	engine.POST("/v1beta/models/*action", RejectQueryKey(), TokenAuth(env.db, nil, nil), env.HandleGemini)
	gw := httptest.NewServer(engine)
	t.Cleanup(gw.Close)

	hits := func() (chat, responses, anthropic, gemini int64) {
		c, _, _ := chatUp.snapshot()
		r, _, _ := responsesUp.snapshot()
		a, _, _ := anthropicUp.snapshot()
		g, _, _ := geminiUp.snapshot()
		return c, r, a, g
	}

	// Chat 只命中 chat 渠道
	for i := 0; i < 4; i++ {
		resp, body := postWithHeaders(t, gw, "/v1/chat/completions", plain, nil, `{"model":"m","messages":[{"role":"user","content":"hi"}]}`)
		if resp.StatusCode != http.StatusOK || !strings.Contains(body, "chat ok") {
			t.Fatalf("chat request %d: %d %s", i, resp.StatusCode, body)
		}
	}
	if c, r, a, g := hits(); c != 4 || r != 0 || a != 0 || g != 0 {
		t.Fatalf("chat must only hit chat channel: chat=%d responses=%d anthropic=%d gemini=%d", c, r, a, g)
	}

	// Responses 优先原生渠道（R→R 透传，不桥接）
	resp, body := postWithHeaders(t, gw, "/v1/responses", plain, nil, `{"model":"m","input":"hi"}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "responses ok") {
		t.Fatalf("responses request: %d %s", resp.StatusCode, body)
	}
	if c, r, _, _ := hits(); r != 1 || c != 4 {
		t.Fatalf("responses must hit native responses channel first: chat=%d responses=%d", c, r)
	}

	// Messages / Gemini 只命中各自原生渠道
	resp, body = postWithHeaders(t, gw, "/v1/messages", plain, nil, `{"model":"m","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "messages ok") {
		t.Fatalf("messages request: %d %s", resp.StatusCode, body)
	}
	resp, body = postWithHeaders(t, gw, "/v1beta/models/m:generateContent", plain, nil, `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "gemini ok") {
		t.Fatalf("gemini request: %d %s", resp.StatusCode, body)
	}
	if c, r, a, g := hits(); a != 1 || g != 1 || c != 4 || r != 1 {
		t.Fatalf("messages/gemini must only hit their native channels: chat=%d responses=%d anthropic=%d gemini=%d", c, r, a, g)
	}
}

// T170：没有 Responses 原生渠道时 R→CC 回退到 Chat 渠道；Responses 渠道存在时 Chat 请求不得转成 Responses。
func TestResponsesFallsBackToChatOnlyWithoutNative(t *testing.T) {
	env := newEnv(t)
	chatUp := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","choices":[{"message":{"role":"assistant","content":"bridged"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	})
	env.addChannel(t, "chat", chatUp.server.URL, 0, []string{"m"}, nil, "sk-c")
	_, plain := env.addToken(t, "fallback", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/responses", plain, nil, `{"model":"m","input":"hi"}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "bridged") || !strings.Contains(body, `"object":"response"`) {
		t.Fatalf("responses without native channel must bridge to chat: %d %s", resp.StatusCode, body)
	}
	if hits, _, _ := chatUp.snapshot(); hits != 1 {
		t.Fatalf("chat channel hits = %d, want 1", hits)
	}

	// 只有 Anthropic 渠道时，Responses 不得桥接到它
	env2 := newEnv(t)
	anthropicUp := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		t.Errorf("responses must not be routed to an anthropic channel")
	})
	env2.addAnthropicChannel(t, "anthropic", anthropicUp.server.URL, 0, []string{"m"}, nil, "sk-a")
	_, plain2 := env2.addToken(t, "fallback-anthropic", nil)
	resp, body = postWithHeaders(t, env2.authGateway(t), "/v1/responses", plain2, nil, `{"model":"m","input":"hi"}`)
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("responses must not fall back to an anthropic channel: %s", body)
	}
	if hits, _, _ := anthropicUp.snapshot(); hits != 0 {
		t.Fatalf("anthropic channel hits = %d, want 0", hits)
	}
}
