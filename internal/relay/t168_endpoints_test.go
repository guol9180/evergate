package relay

import (
	"net/http"
	"testing"

	"evergate/internal/store"
)

func TestProtocolBaseURLFallsBackToChannelBase(t *testing.T) {
	ch := &store.Channel{BaseURL: "https://api.openai.com/v1"}
	if got := responsesBaseURL(ch); got != "https://api.openai.com/v1" {
		t.Fatalf("responses base = %q", got)
	}
	if got := messagesBaseURL(ch); got != "https://api.openai.com/v1" {
		t.Fatalf("messages base = %q", got)
	}
	if messagesNeedsBearer(ch) {
		t.Fatal("official Anthropic path must not send Bearer")
	}
}

func TestProtocolBaseURLUsesOverrides(t *testing.T) {
	ch := &store.Channel{
		BaseURL:          "https://open.bigmodel.cn/api/paas/v4",
		ResponsesBaseURL: "https://open.bigmodel.cn/api/v1/",
		MessagesBaseURL:  "https://open.bigmodel.cn/api/anthropic/",
	}
	if got := responsesBaseURL(ch); got != "https://open.bigmodel.cn/api/v1" {
		t.Fatalf("responses base = %q", got)
	}
	if got := messagesBaseURL(ch); got != "https://open.bigmodel.cn/api/anthropic" {
		t.Fatalf("messages base = %q", got)
	}
	if !messagesNeedsBearer(ch) {
		t.Fatal("third-party messages endpoint must send Bearer")
	}
}

// 原生 Responses 必须打到 responses_base_url（智谱 /api/v1），而不是 Chat 的 /api/paas/v4。
func TestNativeResponsesUsesResponsesBaseURL(t *testing.T) {
	env := newEnv(t)
	var gotPath string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"resp_1","object":"response","status":"completed","model":"m","output":[]}`))
	})
	env.addResponsesChannel(t, "zhipu", up.server.URL+"/api/paas/v4", 0, []string{"m"}, nil, "sk-1")
	if err := env.db.Model(&store.Channel{}).Where("name = ?", "zhipu").
		Update("responses_base_url", up.server.URL+"/api/v1").Error; err != nil {
		t.Fatal(err)
	}
	env.InvalidateConfig()
	_, plain := env.addToken(t, "t168", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/responses", plain, nil, `{"model":"m","input":"hi"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if gotPath != "/api/v1/responses" {
		t.Fatalf("upstream path = %s, want /api/v1/responses", gotPath)
	}
}

// 原生 Messages 必须打到 messages_base_url + /v1/messages，并同时携带两种鉴权头。
func TestNativeMessagesUsesMessagesBaseURL(t *testing.T) {
	env := newEnv(t)
	var gotPath, gotAPIKey, gotAuthorization string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("x-api-key")
		gotAuthorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"text","text":"hi"}],"model":"m","stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":5,"output_tokens":2}}`))
	})
	env.addAnthropicChannel(t, "kimi", up.server.URL+"/v1", 0, []string{"m"}, nil, "sk-kimi")
	if err := env.db.Model(&store.Channel{}).Where("name = ?", "kimi").
		Update("messages_base_url", up.server.URL+"/anthropic").Error; err != nil {
		t.Fatal(err)
	}
	env.InvalidateConfig()
	_, plain := env.addToken(t, "t168-m", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/messages", plain,
		map[string]string{"anthropic-version": "2023-06-01"},
		`{"model":"m","max_tokens":32,"messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if gotPath != "/anthropic/v1/messages" {
		t.Fatalf("upstream path = %s, want /anthropic/v1/messages", gotPath)
	}
	if gotAPIKey != "sk-kimi" || gotAuthorization != "Bearer sk-kimi" {
		t.Fatalf("upstream auth = x-api-key %q authorization %q, want both", gotAPIKey, gotAuthorization)
	}
}
