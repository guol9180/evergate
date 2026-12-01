package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"evergate/internal/store"
)

func TestChannelMessagesPathValidationAndRoundTrip(t *testing.T) {
	env := newEnv(t)
	cookie := readyLogin(t, env)

	// 非法值：不以 / 开头 / 含 query / 含 fragment → 400 invalid_param
	for _, bad := range []string{"messages", "/messages?x=1", "/messages#f"} {
		body, _ := json.Marshal(map[string]any{
			"name": "bad-path", "type": "openai-compatible", "base_url": "https://example.com/v1",
			"models": []string{"m"}, "supports_anthropic": true, "messages_path": bad,
		})
		code, resp, _ := env.req(t, "POST", "/admin/api/channels", cookie, string(body))
		if code != http.StatusBadRequest || !strings.Contains(resp, "messages_path") {
			t.Fatalf("messages_path %q should be rejected: %d %s", bad, code, resp)
		}
	}

	// 合法自定义路径落库并回传
	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"goat","type":"openai-compatible","base_url":"https://api.commandcode.ai/provider/v1","models":["deepseek/deepseek-v4-flash"],"supports_anthropic":true,"messages_path":"/messages"}`)
	if code != 200 || !strings.Contains(body, `"messages_path":"/messages"`) {
		t.Fatalf("create with messages_path: %d %s", code, body)
	}
	var ch store.Channel
	if err := env.db.Where("name = ?", "goat").First(&ch).Error; err != nil {
		t.Fatal(err)
	}
	if ch.MessagesPath != "/messages" {
		t.Fatalf("stored messages_path = %q", ch.MessagesPath)
	}

	// PUT 不带 messages_path → 保留原值；带空串 → 清空回退官方路径
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"goat","type":"openai-compatible","base_url":"https://api.commandcode.ai/provider/v1","models":["deepseek/deepseek-v4-flash"],"supports_anthropic":true}`)
	if code != 200 || !strings.Contains(body, `"messages_path":"/messages"`) {
		t.Fatalf("update without messages_path must keep it: %d %s", code, body)
	}
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"goat","type":"openai-compatible","base_url":"https://api.commandcode.ai/provider/v1","models":["deepseek/deepseek-v4-flash"],"supports_anthropic":true,"messages_path":""}`)
	if code != 200 || !strings.Contains(body, `"messages_path":""`) {
		t.Fatalf("update with empty messages_path must clear it: %d %s", code, body)
	}

	// 导出含 messages_path，导入到新环境后字段一致
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"goat","type":"openai-compatible","base_url":"https://api.commandcode.ai/provider/v1","models":["deepseek/deepseek-v4-flash"],"supports_anthropic":true,"messages_path":"/messages"}`)
	if code != 200 {
		t.Fatalf("restore messages_path: %d %s", code, body)
	}
	code, body, _ = env.req(t, "GET", "/admin/api/config/export", cookie, "")
	if code != 200 || !strings.Contains(body, `"messages_path":"/messages"`) {
		t.Fatalf("export missing messages_path: %d %s", code, body)
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		t.Fatal(err)
	}
	dst := newEnv(t)
	dcookie := readyCookie(t, dst)
	if code, body, _ := dst.req(t, "POST", "/admin/api/config/import", dcookie, string(envelope.Data)); code != http.StatusOK {
		t.Fatalf("import: %d %s", code, body)
	}
	if code, body, _ := dst.req(t, "GET", "/admin/api/channels/1", dcookie, ""); code != 200 || !strings.Contains(body, `"messages_path":"/messages"`) {
		t.Fatalf("import must keep messages_path: %d %s", code, body)
	}
}
