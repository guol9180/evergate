package relay

import (
	"io"
	"log/slog"
	"net/http"
	"testing"

	"evergate/internal/store"
)

// T189：管理台「验证此令牌」由浏览器直接打下游入口，靠 X-EverGate-Source: token_verify 把日志标成 token_verify。
// 该头不转发上游、不绕过令牌治理（无效令牌仍 401），也不能把来源伪造成 playground。
func TestT189_TokenVerifySourceIsLoggedWithoutBypassingGovernance(t *testing.T) {
	env := newEnv(t)
	logWriter := NewLogWriter(env.db, 64, slog.New(slog.NewTextHandler(io.Discard, nil)))
	env.opt.LogWriter = logWriter
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-EverGate-Source"); got != "" {
			t.Errorf("X-EverGate-Source must not reach upstream, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-t189","choices":[{"message":{"role":"assistant","content":"pong"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	})
	env.addChannel(t, "t189-chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	token, plain := env.addToken(t, "t189", nil)
	gateway := env.authGateway(t)
	const body = `{"model":"m","messages":[{"role":"user","content":"ping"}]}`

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{name: "verify_header", source: "token_verify", want: "token_verify"},
		{name: "no_header", source: "", want: ""},
		{name: "unknown_value", source: "playground", want: ""},
	}
	for _, tc := range cases {
		resp, respBody := postWithHeaders(t, gateway, "/v1/chat/completions", plain, map[string]string{"X-EverGate-Source": tc.source}, body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status = %d body = %s", tc.name, resp.StatusCode, respBody)
		}
	}
	// 治理在打上游之前：无效令牌即使带着验证头也只会 401，不会消耗上游
	if resp, respBody := postWithHeaders(t, gateway, "/v1/chat/completions", "eg-not-a-token", map[string]string{"X-EverGate-Source": "token_verify"}, body); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid token with verify header: status = %d body = %s", resp.StatusCode, respBody)
	}
	if hits := up.hits.Load(); hits != 3 {
		t.Fatalf("upstream hits = %d, want 3", hits)
	}

	logWriter.Close()
	var logs []store.RequestLog
	if err := env.db.Where("token_id = ?", token.ID).Order("id asc").Find(&logs).Error; err != nil {
		t.Fatalf("find logs: %v", err)
	}
	if len(logs) != len(cases) {
		t.Fatalf("request logs for token = %d, want %d", len(logs), len(cases))
	}
	for i, log := range logs {
		if log.Source != cases[i].want {
			t.Fatalf("%s: logged source = %q, want %q", cases[i].name, log.Source, cases[i].want)
		}
	}
}
