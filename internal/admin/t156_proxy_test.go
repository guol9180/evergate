package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"evergate/internal/httpproxy"
	"evergate/internal/store"
)

// 管理台代理接口：保存后不回显密码、has_password 如实；关闭后清空密文；非法协议 400 且不落库。
func TestProxyAPIKeepsPasswordHiddenAndToggles(t *testing.T) {
	env := newEnv(t)
	cookie := readyCookie(t, env)
	reg := httpproxy.NewRegistry()
	var proxyStore *httpproxy.Store
	api := secondAPI(t, env, func(o *Options) {
		var err error
		proxyStore, err = httpproxy.LoadStore(env.db, env.master, reg)
		if err != nil {
			t.Fatal(err)
		}
		o.Proxy = proxyStore
	})
	apiCookie, _ := login(t, api, "admin", "newpass123")

	code, body, _ := api.req(t, "GET", "/admin/api/system/proxy", apiCookie, "")
	if code != http.StatusOK || !strings.Contains(body, `"enabled":false`) {
		t.Fatalf("initial get: %d %s", code, body)
	}

	payload := `{"enabled":true,"scheme":"http","host":"proxy.internal","port":"8080","username":"alice","password":"s3cret","bypass":"localhost"}`
	code, body, _ = api.req(t, "PUT", "/admin/api/system/proxy", apiCookie, payload)
	if code != http.StatusOK {
		t.Fatalf("save: %d %s", code, body)
	}
	if strings.Contains(body, "s3cret") {
		t.Fatalf("password leaked in response: %s", body)
	}
	var envelope struct {
		Data httpproxy.Saved `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		t.Fatal(err)
	}
	saved := envelope.Data
	if !saved.Enabled || !saved.HasPassword || saved.Host != "proxy.internal" || saved.Bypass != "localhost" {
		t.Fatalf("saved = %+v", saved)
	}
	if !reg.Config().Enabled() {
		t.Fatal("registry must be hot-updated after save")
	}

	var row store.RuntimeSetting
	if err := env.db.First(&row, "id = ?", 1).Error; err != nil {
		t.Fatal(err)
	}
	if !row.ProxyEnabled || row.ProxyCipher == "" || strings.Contains(row.ProxyCipher, "s3cret") {
		t.Fatalf("cipher must be encrypted and non-empty: enabled=%v cipher=%q", row.ProxyEnabled, row.ProxyCipher)
	}

	code, body, _ = api.req(t, "GET", "/admin/api/system/proxy", apiCookie, "")
	if code != http.StatusOK || strings.Contains(body, "s3cret") || !strings.Contains(body, `"has_password":true`) {
		t.Fatalf("get after save: %d %s", code, body)
	}

	// 只改端口、密码留空且 keep_password：沿用旧密码
	code, body, _ = api.req(t, "PUT", "/admin/api/system/proxy", apiCookie, `{"enabled":true,"scheme":"http","host":"proxy.internal","port":"9090","username":"alice","keep_password":true,"bypass":"localhost"}`)
	if code != http.StatusOK || !strings.Contains(body, `"has_password":true`) || !strings.Contains(body, `"port":"9090"`) {
		t.Fatalf("keep password: %d %s", code, body)
	}
	if pw, _ := reg.Config().URL.User.Password(); pw != "s3cret" {
		t.Fatalf("password must survive an update that leaves it empty: %q", pw)
	}

	if code, body, _ = api.req(t, "PUT", "/admin/api/system/proxy", apiCookie, `{"enabled":false}`); code != http.StatusOK {
		t.Fatalf("disable: %d %s", code, body)
	}
	if reg.Config().Enabled() {
		t.Fatal("registry must go direct after disable")
	}
	_ = env.db.First(&row, "id = ?", 1).Error
	if row.ProxyCipher != "" {
		t.Fatalf("cipher must be cleared on disable: %q", row.ProxyCipher)
	}

	if code, body, _ = api.req(t, "PUT", "/admin/api/system/proxy", apiCookie, `{"enabled":true,"scheme":"ftp","host":"x"}`); code != http.StatusBadRequest {
		t.Fatalf("invalid scheme must 400: %d %s", code, body)
	}
	_ = cookie
}
