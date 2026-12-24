package relay

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"

	"evergate/internal/store"
)

func TestCommandCodeSessionSourcePriority(t *testing.T) {
	tests := []struct {
		name    string
		headers http.Header
		want    string
	}{
		{
			name: "explicit Command Code session wins",
			headers: http.Header{
				commandCodeSessionHeader: {"commandcode-direct"},
				"X-Session-Id":           {"generic-session"},
			},
			want: "commandcode-direct",
		},
		{
			name:    "Claude Code session is accepted",
			headers: http.Header{"X-Claude-Code-Session-Id": {"claude-conversation"}},
			want:    "claude-conversation",
		},
		{
			name:    "Codex session-id is accepted",
			headers: http.Header{"session-id": {"codex-conversation"}},
			want:    "codex-conversation",
		},
		{
			name:    "legacy session_id is accepted",
			headers: http.Header{"session_id": {"legacy-conversation"}},
			want:    "legacy-conversation",
		},
		{
			name:    "x-session-affinity is accepted",
			headers: http.Header{"x-session-affinity": {"mimo-conversation"}},
			want:    "mimo-conversation",
		},
		{
			name:    "x-deepseek-harness-session-id is accepted",
			headers: http.Header{"x-deepseek-harness-session-id": {"deepseek-conversation"}},
			want:    "deepseek-conversation",
		},
		{
			name:    "agent-session-id is accepted",
			headers: http.Header{"agent-session-id": {"goose-conversation"}},
			want:    "goose-conversation",
		},
		{
			name:    "generic x-session-id is accepted",
			headers: http.Header{"x-session-id": {"opencode-conversation"}},
			want:    "opencode-conversation",
		},
		{
			name:    "non ASCII session is replaced",
			headers: http.Header{"X-Session-Id": {"会话-123"}},
			want:    "evergate-",
		},
		{
			name:    "256 byte session is accepted",
			headers: http.Header{"X-Session-Id": {strings.Repeat("x", 256)}},
			want:    strings.Repeat("x", 256),
		},
		{
			name:    "overlong session is replaced",
			headers: http.Header{"X-Session-Id": {strings.Repeat("x", 257)}},
			want:    "evergate-",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			for name, values := range tt.headers {
				for _, value := range values {
					c.Request.Header.Set(name, value)
				}
			}

			got := commandCodeSessionForAttempt(c, &store.Channel{PresetID: "command-code-goat"})
			if tt.want == "evergate-" {
				if !strings.HasPrefix(got, tt.want) || len(got) != len("evergate-")+32 {
					t.Fatalf("generated session = %q", got)
				}
			} else if got != tt.want {
				t.Fatalf("session = %q, want %q", got, tt.want)
			}
			if second := commandCodeSessionForAttempt(c, &store.Channel{
				PresetID: "command-code-goat-responses",
				BaseURL:  "https://api.commandcode.ai/provider/v1",
			}); second != got {
				t.Fatalf("request-scoped session changed: first=%q second=%q", got, second)
			}
		})
	}
}

func TestCommandCodeSessionHeaderOnAllProtocols(t *testing.T) {
	env := newEnv(t)
	var mu sync.Mutex
	sessions := map[string]string{}
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		session := r.Header.Get(commandCodeSessionHeader)
		mu.Lock()
		sessions[r.URL.Path] = session
		mu.Unlock()
		if session == "" {
			http.Error(w, `{"error":{"message":"missing session","type":"invalid_request_error","code":"session_id_required"}}`, http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/provider/v1/chat/completions":
			_, _ = w.Write([]byte(`{"id":"chat_1","choices":[{"message":{"role":"assistant","content":"chat ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
		case "/provider/v1/responses":
			_, _ = w.Write([]byte(`{"id":"resp_1","object":"response","model":"m","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"responses ok"}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`))
		case "/provider/v1/messages":
			_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"text","text":"messages ok"}],"model":"m","stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`))
		default:
			http.NotFound(w, r)
		}
	})
	baseURL := up.server.URL + "/provider/v1"
	env.addChannel(t, "commandcode-chat", baseURL, 0, []string{"m"}, nil, "sk-commandcode")
	env.addResponsesChannel(t, "commandcode-responses", baseURL, 0, []string{"m"}, nil, "sk-commandcode")
	env.addAnthropicChannel(t, "commandcode-messages", baseURL, 0, []string{"m"}, nil, "sk-commandcode")
	presets := map[string]string{
		"commandcode-chat":      "command-code-goat",
		"commandcode-responses": "command-code-goat-responses",
		"commandcode-messages":  "command-code-goat-anthropic",
	}
	for name, presetID := range presets {
		if err := env.db.Model(&store.Channel{}).Where("name = ?", name).Update("preset_id", presetID).Error; err != nil {
			t.Fatalf("set preset_id for %s: %v", name, err)
		}
	}
	if err := env.db.Model(&store.Channel{}).Where("name = ?", "commandcode-messages").Update("messages_path", "/messages").Error; err != nil {
		t.Fatalf("set messages_path: %v", err)
	}
	token, plain := env.addToken(t, "commandcode-token", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/chat/completions", plain, nil,
		`{"model":"m","messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chat status = %d, body = %s", resp.StatusCode, body)
	}
	resp, body = postWithHeaders(t, gateway, "/v1/responses", plain, nil,
		`{"model":"m","input":"hi"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("responses status = %d, body = %s", resp.StatusCode, body)
	}
	resp, body = postWithHeaders(t, gateway, "/v1/messages", plain,
		map[string]string{"anthropic-version": defaultAnthropicVersion},
		`{"model":"m","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("messages status = %d, body = %s", resp.StatusCode, body)
	}

	logs := logsForToken(t, env, token.ID)
	mu.Lock()
	defer mu.Unlock()
	for _, path := range []string{
		"/provider/v1/chat/completions",
		"/provider/v1/responses",
		"/provider/v1/messages",
	} {
		session := sessions[path]
		if !strings.HasPrefix(session, "evergate-") || len(session) != len("evergate-")+32 {
			t.Fatalf("%s session = %q", path, session)
		}
		for i := 0; i < len(session); i++ {
			if session[i] < 0x20 || session[i] > 0x7e {
				t.Fatalf("%s session contains non-printable ASCII: %q", path, session)
			}
		}
		for _, log := range logs {
			raw, err := json.Marshal(log)
			if err != nil {
				t.Fatalf("marshal request log: %v", err)
			}
			if strings.Contains(string(raw), session) {
				t.Fatalf("%s session leaked into request log: %s", path, raw)
			}
		}
	}
	if sessions["/provider/v1/chat/completions"] == sessions["/provider/v1/responses"] ||
		sessions["/provider/v1/chat/completions"] == sessions["/provider/v1/messages"] {
		t.Fatalf("independent conversations must receive independent fallback sessions: %#v", sessions)
	}
}

func TestCommandCodeResponsesFallbackKeepsSession(t *testing.T) {
	env := newEnv(t)
	var mu sync.Mutex
	sessions := map[string]string{}
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		sessions[r.URL.Path] = r.Header.Get(commandCodeSessionHeader)
		mu.Unlock()
		switch r.URL.Path {
		case "/provider/v1/responses":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(t165Unsupported))
		case "/provider/v1/chat/completions":
			_, _ = w.Write([]byte(`{"id":"chat_1","choices":[{"message":{"role":"assistant","content":"bridged ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
		default:
			http.NotFound(w, r)
		}
	})
	env.addResponsesChannel(t, "commandcode-responses", up.server.URL+"/provider/v1", 0, []string{"m"}, nil, "sk-commandcode")
	if err := env.db.Model(&store.Channel{}).Where("name = ?", "commandcode-responses").
		Updates(map[string]any{"preset_id": "command-code-goat-responses", "messages_path": "/messages"}).Error; err != nil {
		t.Fatalf("configure commandcode channel: %v", err)
	}
	_, plain := env.addToken(t, "commandcode-token", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/responses", plain, nil,
		`{"model":"m","input":"hi"}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "bridged ok") {
		t.Fatalf("fallback status = %d, body = %s", resp.StatusCode, body)
	}
	mu.Lock()
	nativeSession := sessions["/provider/v1/responses"]
	bridgeSession := sessions["/provider/v1/chat/completions"]
	mu.Unlock()
	if !strings.HasPrefix(nativeSession, "evergate-") || nativeSession != bridgeSession {
		t.Fatalf("fallback session changed: native=%q bridge=%q", nativeSession, bridgeSession)
	}
}

func TestCommandCodeSessionHeaderIsNotSentToOtherChannels(t *testing.T) {
	env := newEnv(t)
	var gotSession string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotSession = r.Header.Get(commandCodeSessionHeader)
		chatOKHandler("regular ok")(auth, body, w, r)
	})
	env.addChannel(t, "regular", up.server.URL, 0, []string{"m"}, nil, "sk-regular")
	_, plain := env.addToken(t, "regular-token", nil)

	resp, body := postWithHeaders(t, env.authGateway(t), "/v1/chat/completions", plain,
		map[string]string{"X-Session-Id": "regular-conversation"},
		`{"model":"m","messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if gotSession != "" {
		t.Fatalf("regular channel received %s=%q", commandCodeSessionHeader, gotSession)
	}
}

func TestCommandCodePresetProfilesAreRecognized(t *testing.T) {
	for _, presetID := range []string{
		"command-code-goat",
		"command-code-goat-responses",
		"command-code-goat-anthropic",
	} {
		if !isCommandCodePreset(&store.Channel{PresetID: presetID}) {
			t.Fatalf("preset %q should require CommandCode-Session-Id", presetID)
		}
	}
	if isCommandCodePreset(&store.Channel{PresetID: "opencode-go"}) {
		t.Fatal("non Command Code preset must not receive the header")
	}
}

func TestCommandCodeResponsesForwardsExplicitZDRHeader(t *testing.T) {
	env := newEnv(t)
	var gotZDR string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotZDR = r.Header.Get(commandCodeZDRHeader)
		_, _ = w.Write([]byte(`{"id":"resp_1","object":"response","model":"m","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`))
	})
	env.addResponsesChannel(t, "commandcode-responses", up.server.URL, 0, []string{"m"}, nil, "sk-commandcode")
	if err := env.db.Model(&store.Channel{}).Where("name = ?", "commandcode-responses").
		Update("preset_id", "command-code-goat-responses").Error; err != nil {
		t.Fatalf("configure commandcode channel: %v", err)
	}
	_, plain := env.addToken(t, "commandcode-token", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1/responses", plain,
		map[string]string{commandCodeZDRHeader: "1"},
		`{"model":"m","input":"hi"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("zdr status = %d, body = %s", resp.StatusCode, body)
	}
	if gotZDR != "1" {
		t.Fatalf("%s = %q, want 1", commandCodeZDRHeader, gotZDR)
	}

	resp, body = postWithHeaders(t, gateway, "/v1/responses", plain, nil,
		`{"model":"m","input":"hi"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("default status = %d, body = %s", resp.StatusCode, body)
	}
	if gotZDR != "" {
		t.Fatalf("default request must not opt into ZDR, got %q", gotZDR)
	}
}
