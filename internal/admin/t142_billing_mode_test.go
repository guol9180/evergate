package admin

import (
	"net/http"
	"strings"
	"testing"

	"evergate/internal/store"
)

func TestChannelBillingModeValidationAndDefaults(t *testing.T) {
	env := newEnv(t)
	cookie := readyLogin(t, env)

	// 非法值 → 400
	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"bad","type":"openai-compatible","base_url":"https://example.com/v1","models":["m"],"billing_mode":"monthly"}`)
	if code != http.StatusBadRequest || !strings.Contains(body, "billing_mode") {
		t.Fatalf("invalid billing_mode must be rejected: %d %s", code, body)
	}

	// 不带字段 → 默认 pay_as_you_go
	code, body, _ = env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"metered","type":"openai-compatible","base_url":"https://example.com/v1","models":["m"]}`)
	if code != 200 || !strings.Contains(body, `"billing_mode":"pay_as_you_go"`) {
		t.Fatalf("default billing_mode: %d %s", code, body)
	}

	// subscription 落库并回传
	code, body, _ = env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"plan","type":"openai-compatible","base_url":"https://example.com/v1","models":["m"],"billing_mode":"subscription"}`)
	if code != 200 || !strings.Contains(body, `"billing_mode":"subscription"`) {
		t.Fatalf("create subscription: %d %s", code, body)
	}
	var ch store.Channel
	if err := env.db.Where("name = ?", "plan").First(&ch).Error; err != nil {
		t.Fatal(err)
	}
	if !ch.IsSubscription() {
		t.Fatalf("stored billing_mode = %q", ch.BillingMode)
	}

	// PUT 不带字段 → 保留；带 pay_as_you_go → 改回
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/2", cookie,
		`{"name":"plan","type":"openai-compatible","base_url":"https://example.com/v1","models":["m"]}`)
	if code != 200 || !strings.Contains(body, `"billing_mode":"subscription"`) {
		t.Fatalf("update without billing_mode must keep it: %d %s", code, body)
	}
	code, body, _ = env.req(t, "PUT", "/admin/api/channels/2", cookie,
		`{"name":"plan","type":"openai-compatible","base_url":"https://example.com/v1","models":["m"],"billing_mode":"pay_as_you_go"}`)
	if code != 200 || !strings.Contains(body, `"billing_mode":"pay_as_you_go"`) {
		t.Fatalf("switch back to pay_as_you_go: %d %s", code, body)
	}
}
