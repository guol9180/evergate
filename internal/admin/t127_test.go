package admin

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// 首把 key 已失效时，预览与目录同步都要轮到下一把；全部被拒才 502 并给出每把的原因。
func TestModelPreviewAndSyncFallThroughRejectedKeys(t *testing.T) {
	env := newEnv(t)
	var seen []string
	var rejectAll atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		if rejectAll.Load() || r.Header.Get("Authorization") != "Bearer sk-alive" {
			http.Error(w, `{"error":{"message":"invalid api key"}}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"m-ok"}]}`))
	}))
	t.Cleanup(server.Close)

	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
		fmt.Sprintf(`{"name":"multi-key","type":"openai-compatible","base_url":%q,"models":["m-ok"]}`, server.URL+"/v1"))
	if code != http.StatusOK {
		t.Fatalf("create channel: %d %s", code, body)
	}
	if code, body, _ = env.req(t, "POST", "/admin/api/channels/1/keys", cookie, `{"keys":"sk-dead\nsk-alive"}`); code != http.StatusOK {
		t.Fatalf("add keys: %d %s", code, body)
	}

	code, body, _ = env.req(t, "POST", "/admin/api/channels/1/models/preview", cookie, "")
	if code != http.StatusOK || !strings.Contains(body, `"public_model":"m-ok"`) {
		t.Fatalf("preview should fall through to the live key: %d %s", code, body)
	}
	if len(seen) != 2 || seen[0] != "Bearer sk-dead" || seen[1] != "Bearer sk-alive" {
		t.Fatalf("preview must try keys in order: %v", seen)
	}

	seen = nil
	code, body, _ = env.req(t, "POST", "/admin/api/channels/1/catalog/sync", cookie, "")
	if code != http.StatusOK || !strings.Contains(body, `"catalog_diff"`) || len(seen) != 2 {
		t.Fatalf("sync should fall through to the live key: %d %s seen=%v", code, body, seen)
	}

	seen = nil
	rejectAll.Store(true)
	code, body, _ = env.req(t, "POST", "/admin/api/channels/1/models/preview", cookie, "")
	if code != http.StatusBadGateway || !strings.Contains(body, `"models_fetch_failed"`) ||
		!strings.Contains(body, "全部 2 把可用 key 均被上游拒绝") || !strings.Contains(body, "鉴权失败（HTTP 401）") {
		t.Fatalf("all keys rejected should summarize per key: %d %s", code, body)
	}
}
