package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"evergate/internal/store"
)

// T168 协议基础地址校验与往返；T170 后渠道为单协议，messages_base_url 随 Messages 渠道、responses_base_url 随 Responses 渠道保存。
func TestChannelProtocolBaseURLValidationAndRoundTrip(t *testing.T) {
	env := newEnv(t)
	cookie := readyLogin(t, env)

	for _, bad := range []string{"ftp://example.com", "https://example.com/api?x=1", "https://example.com/api#f"} {
		body, _ := json.Marshal(map[string]any{
			"name": "bad-base", "type": "openai-compatible", "protocol": "anthropic", "base_url": "https://example.com/v1",
			"models": []string{"m"}, "messages_base_url": bad,
		})
		code, resp, _ := env.req(t, "POST", "/admin/api/channels", cookie, string(body))
		if code != http.StatusBadRequest || !strings.Contains(resp, "协议基础地址") {
			t.Fatalf("messages_base_url %q should be rejected: %d %s", bad, code, resp)
		}
	}

	// T170：同时声明 Responses 与 Messages 的多协议渠道必须被拒绝，提示按协议拆分。
	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"kimi","type":"openai-compatible","base_url":"https://api.moonshot.cn/v1","models":["kimi-k3.1-pro"],"supports_responses":true,"supports_anthropic":true}`)
	if code != http.StatusBadRequest || !strings.Contains(body, "只能绑定一个协议") {
		t.Fatalf("multi-protocol channel must be rejected: %d %s", code, body)
	}

	code, body, _ = env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"kimi","type":"openai-compatible","protocol":"anthropic","base_url":"https://api.moonshot.cn/v1","models":["kimi-k3.1-pro"],"messages_base_url":"https://api.moonshot.cn/anthropic"}`)
	if code != 200 || !strings.Contains(body, `"messages_base_url":"https://api.moonshot.cn/anthropic"`) || !strings.Contains(body, `"protocol":"anthropic"`) {
		t.Fatalf("create anthropic channel with messages base: %d %s", code, body)
	}
	var ch store.Channel
	if err := env.db.Where("name = ?", "kimi").First(&ch).Error; err != nil {
		t.Fatal(err)
	}
	if ch.MessagesBaseURL != "https://api.moonshot.cn/anthropic" || ch.Protocol != store.ProtocolAnthropic || !ch.SupportsAnthropic || ch.SupportsResponses {
		t.Fatalf("stored channel = base %q protocol %q supports resp=%v ant=%v", ch.MessagesBaseURL, ch.Protocol, ch.SupportsResponses, ch.SupportsAnthropic)
	}

	// PUT 不带这两个字段 → 保留；带空串 → 清空（单协议渠道编辑时 protocol 缺省沿用原值推断：supports_anthropic 仍为 true）
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"kimi","type":"openai-compatible","base_url":"https://api.moonshot.cn/v1","models":["kimi-k3.1-pro"],"supports_anthropic":true}`)
	if code != 200 || !strings.Contains(body, `"messages_base_url":"https://api.moonshot.cn/anthropic"`) || !strings.Contains(body, `"protocol":"anthropic"`) {
		t.Fatalf("update without messages_base_url must keep it: %d %s", code, body)
	}
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"kimi","type":"openai-compatible","protocol":"anthropic","base_url":"https://api.moonshot.cn/v1","models":["kimi-k3.1-pro"],"messages_base_url":""}`)
	if code != 200 || !strings.Contains(body, `"messages_base_url":""`) {
		t.Fatalf("update with empty messages_base_url must clear it: %d %s", code, body)
	}

	// Responses 渠道的 responses_base_url 单独验证
	code, body, _ = env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"bigmodel-r","type":"openai-compatible","protocol":"responses","base_url":"https://open.bigmodel.cn/api/paas/v4","models":["glm-5.4"],"responses_base_url":"https://open.bigmodel.cn/api/v1"}`)
	if code != 200 || !strings.Contains(body, `"responses_base_url":"https://open.bigmodel.cn/api/v1"`) || !strings.Contains(body, `"supports_responses":true`) {
		t.Fatalf("create responses channel: %d %s", code, body)
	}

	// 配置导出 / 导入往返：单协议字段与协议基础地址都必须保留
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"kimi","type":"openai-compatible","protocol":"anthropic","base_url":"https://api.moonshot.cn/v1","models":["kimi-k3.1-pro"],"messages_base_url":"https://api.moonshot.cn/anthropic"}`)
	if code != 200 {
		t.Fatalf("restore: %d %s", code, body)
	}
	code, body, _ = env.req(t, "GET", "/admin/api/config/export", cookie, "")
	if code != 200 || !strings.Contains(body, `"messages_base_url":"https://api.moonshot.cn/anthropic"`) || !strings.Contains(body, `"protocol":"anthropic"`) {
		t.Fatalf("export missing protocol fields: %d %s", code, body)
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
		!strings.Contains(body, `"messages_base_url":"https://api.moonshot.cn/anthropic"`) || !strings.Contains(body, `"protocol":"anthropic"`) {
		t.Fatalf("import must keep protocol and messages_base_url: %d %s", code, body)
	}
}

// T170 验收 6：历史多协议渠道（protocol 为空）只读兼容；编辑时未指定协议必须 400，指定后按单协议保存。
func TestLegacyMultiprotocolChannelRequiresProtocolOnEdit(t *testing.T) {
	env := newEnv(t)
	cookie := readyLogin(t, env)
	legacy := &store.Channel{
		Name: "legacy-multi", Type: "deepseek", BaseURL: "https://api.deepseek.com",
		Models: []string{"deepseek-chat"}, Enabled: true, Status: store.ChannelStatusActive,
		SupportsResponses: true, SupportsAnthropic: true,
	}
	if err := env.db.Create(legacy).Error; err != nil {
		t.Fatal(err)
	}

	code, body, _ := env.req(t, "GET", "/admin/api/channels", cookie, "")
	if code != 200 || !strings.Contains(body, `"legacy_multiprotocol":true`) || !strings.Contains(body, `"protocol":""`) {
		t.Fatalf("legacy channel must be flagged: %d %s", code, body)
	}

	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"legacy-multi","type":"deepseek","base_url":"https://api.deepseek.com","models":["deepseek-chat"]}`)
	if code != http.StatusBadRequest || !strings.Contains(body, `"code":"channel_protocol_required"`) {
		t.Fatalf("editing legacy channel without protocol must 400: %d %s", code, body)
	}

	// 旧请求形态（只带 supports_*）同样视为未指定协议
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"legacy-multi","type":"deepseek","base_url":"https://api.deepseek.com","models":["deepseek-chat"],"supports_anthropic":true}`)
	if code != http.StatusBadRequest || !strings.Contains(body, `"code":"channel_protocol_required"`) {
		t.Fatalf("editing legacy channel with supports_* only must 400: %d %s", code, body)
	}

	code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie,
		`{"name":"legacy-multi","type":"deepseek","protocol":"anthropic","base_url":"https://api.deepseek.com","models":["deepseek-chat"],"messages_base_url":"https://api.deepseek.com/anthropic"}`)
	if code != 200 || !strings.Contains(body, `"protocol":"anthropic"`) || !strings.Contains(body, `"legacy_multiprotocol":false`) || strings.Contains(body, `"supports_responses":true`) {
		t.Fatalf("editing legacy channel with an explicit protocol must persist single protocol: %d %s", code, body)
	}

	// 配置导入：旧导出里的多协议渠道保留历史形态而不是被拒绝
	legacyExport := `{"version":2,"exported_at":"2026-12-04T00:00:00Z","channels":[{"name":"imported-multi","type":"deepseek","base_url":"https://api.deepseek.com","priority":0,"weight":1,"models":["d"],"enabled":true,"supports_responses":true,"supports_anthropic":true}],"model_fallbacks":[],"model_aliases":[],"tokens":[]}`
	code, body, _ = env.req(t, "POST", "/admin/api/config/import", cookie, legacyExport)
	if code != 200 {
		t.Fatalf("import legacy multi-protocol config must succeed: %d %s", code, body)
	}
	var imported store.Channel
	if err := env.db.Where("name = ?", "imported-multi").First(&imported).Error; err != nil {
		t.Fatal(err)
	}
	if imported.Protocol != "" || !imported.SupportsResponses || !imported.SupportsAnthropic {
		t.Fatalf("imported legacy channel must keep legacy shape: protocol=%q resp=%v ant=%v", imported.Protocol, imported.SupportsResponses, imported.SupportsAnthropic)
	}
}
