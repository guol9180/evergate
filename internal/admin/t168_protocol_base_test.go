package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"evergate/internal/store"
)

func TestChannelProtocolBaseURLValidationAndRoundTrip(t *testing.T) {
	env := newEnv(t)
	cookie := readyLogin(t, env)

	for _, bad := range []string{"ftp://example.com", "https://example.com/api?x=1", "https://example.com/api#f"} {
		body, _ := json.Marshal(map[string]any{
			"name": "bad-base", "type": "openai-compatible", "base_url": "https://example.com/v1",
			"models": []string{"m"}, "supports_anthropic": true, "messages_base_url": bad,
		})
		code, resp, _ := env.req(t, "POST", "/admin/api/channels", cookie, string(body))
		if code != http.StatusBadRequest || !strings.Contains(resp, "协议基础地址") {
			t.Fatalf("messages_base_url %q should be rejected: %d %s", bad, code, resp)
		}
	}

	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"kimi","type":"openai-compatible","base_url":"https://api.moonshot.cn/v1","models":["kimi-k3.1-pro"],"supports_responses":true,"supports_anthropic":true,"responses_base_url":"https://api.moonshot.cn/v1","messages_base_url":"https://api.moonshot.cn/anthropic"}`)
	if code != 200 || !strings.Contains(body, `"messages_base_url":"https://api.moonshot.cn/anthropic"`) {
		t.Fatalf("create with protocol bases: %d %s", code, body)
	}
	var ch store.Channel
	if err := env.db.Where("name = ?", "kimi").First(&ch).Error; err != nil {
		t.Fatal(err)
	}
	if ch.MessagesBaseURL != "https://api.moonshot.cn/anthropic" {
		t.Fatalf("stored messages_base_url = %q", ch.MessagesBaseURL)
	}

	// PUT 不带这两个字段 → 保留；带空串 → 清空
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"kimi","type":"openai-compatible","base_url":"https://api.moonshot.cn/v1","models":["kimi-k3.1-pro"],"supports_anthropic":true}`)
	if code != 200 || !strings.Contains(body, `"messages_base_url":"https://api.moonshot.cn/anthropic"`) {
		t.Fatalf("update without messages_base_url must keep it: %d %s", code, body)
	}
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"kimi","type":"openai-compatible","base_url":"https://api.moonshot.cn/v1","models":["kimi-k3.1-pro"],"supports_anthropic":true,"messages_base_url":""}`)
	if code != 200 || !strings.Contains(body, `"messages_base_url":""`) {
		t.Fatalf("update with empty messages_base_url must clear it: %d %s", code, body)
	}

	// 配置导出 / 导入往返
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"kimi","type":"openai-compatible","base_url":"https://api.moonshot.cn/v1","models":["kimi-k3.1-pro"],"supports_responses":true,"supports_anthropic":true,"responses_base_url":"https://api.moonshot.cn/v1","messages_base_url":"https://api.moonshot.cn/anthropic"}`)
	if code != 200 {
		t.Fatalf("restore: %d %s", code, body)
	}
	code, body, _ = env.req(t, "GET", "/admin/api/config/export", cookie, "")
	if code != 200 || !strings.Contains(body, `"messages_base_url":"https://api.moonshot.cn/anthropic"`) {
		t.Fatalf("export missing messages_base_url: %d %s", code, body)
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
	if code, body, _ := dst.req(t, "GET", "/admin/api/channels/1", dcookie, ""); code != 200 ||
		!strings.Contains(body, `"messages_base_url":"https://api.moonshot.cn/anthropic"`) {
		t.Fatalf("import must keep messages_base_url: %d %s", code, body)
	}
}
