package relay

import (
	"net/http"
	"testing"

	"evergate/internal/store"
)

func TestMessagesUpstreamPathFallsBackToOfficial(t *testing.T) {
	cases := map[string]struct {
		path string
		want string
	}{
		"empty":              {"", "/v1/messages"},
		"custom":             {"/messages", "/messages"},
		"custom nested":      {"/provider/v1/messages", "/provider/v1/messages"},
		"no leading slash":   {"messages", "/v1/messages"},
		"query rejected":     {"/messages?x=1", "/v1/messages"},
		"fragment rejected":  {"/messages#f", "/v1/messages"},
		"whitespace trimmed": {"  /messages  ", "/messages"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := messagesUpstreamPath(&store.Channel{MessagesPath: tc.path}); got != tc.want {
				t.Fatalf("path %q → %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}

// 自定义 Messages 路径的渠道（Command Code 这类第三方网关）：上游 URL 走配置路径，鉴权同时带 x-api-key 与 Bearer。
func TestMessagesNativeCustomPathSendsBearer(t *testing.T) {
	env := newEnv(t)
	var gotPath, gotAPIKey, gotAuthorization string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("x-api-key")
		gotAuthorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"text","text":"hi"}],"model":"goat-model","stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":5,"output_tokens":2}}`))
	})
	env.addAnthropicChannel(t, "goat", up.server.URL+"/provider/v1", 0, []string{"goat-model"}, nil, "sk-goat")
	if err := env.db.Model(&store.Channel{}).Where("name = ?", "goat").Update("messages_path", "/messages").Error; err != nil {
		t.Fatal(err)
	}
	env.InvalidateConfig()
	_, plain := env.addToken(t, "goat-token", nil)
	gateway := env.authGateway(t)

	req := `{"model":"goat-model","max_tokens":32,"messages":[{"role":"user","content":"hi"}]}`
	resp, body := postWithHeaders(t, gateway, "/v1/messages", plain, map[string]string{"anthropic-version": "2023-06-01"}, req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if gotPath != "/provider/v1/messages" {
		t.Fatalf("upstream path = %s, want /provider/v1/messages", gotPath)
	}
	if gotAPIKey != "sk-goat" || gotAuthorization != "Bearer sk-goat" {
		t.Fatalf("upstream auth = x-api-key %q authorization %q, want both", gotAPIKey, gotAuthorization)
	}
}
