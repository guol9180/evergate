package admin

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"evergate/internal/store"
)

func t180CreateChannel(t *testing.T, env *testEnv, cookie, name string, models ...string) int64 {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"name": name, "type": "openai-compatible", "base_url": "https://example.com/v1", "models": models,
	})
	code, resp, _ := env.req(t, "POST", "/admin/api/channels", cookie, string(body))
	if code != http.StatusOK {
		t.Fatalf("create channel %s: %d %s", name, code, resp)
	}
	var ch store.Channel
	if err := env.db.Where("name = ?", name).First(&ch).Error; err != nil {
		t.Fatal(err)
	}
	return ch.ID
}

func t180CreateAlias(t *testing.T, env *testEnv, cookie, name string, enabled *bool, bindings ...map[string]any) int64 {
	t.Helper()
	payload := map[string]any{"name": name, "bindings": bindings}
	if enabled != nil {
		payload["enabled"] = *enabled
	}
	body, _ := json.Marshal(payload)
	code, resp, _ := env.req(t, "POST", "/admin/api/model-aliases", cookie, string(body))
	if code != http.StatusOK {
		t.Fatalf("create alias %s: %d %s", name, code, resp)
	}
	var alias store.ModelAlias
	if err := env.db.Where("name = ?", name).First(&alias).Error; err != nil {
		t.Fatal(err)
	}
	return alias.ID
}

// T180：删渠道级联删除别名绑定，别名本身保留；零绑定别名不进目录。
func TestDeleteChannelCascadesAliasBindings(t *testing.T) {
	env := newEnv(t)
	cookie := readyLogin(t, env)
	a := t180CreateChannel(t, env, cookie, "alpha", "m-a")
	b := t180CreateChannel(t, env, cookie, "beta", "m-b")
	alias1 := t180CreateAlias(t, env, cookie, "alias-1", nil,
		map[string]any{"channel_id": a, "upstream_model": "m-a"},
		map[string]any{"channel_id": b, "upstream_model": "m-b"})
	t180CreateAlias(t, env, cookie, "alias-2", nil, map[string]any{"channel_id": a, "upstream_model": "m-a"})

	if code, resp, _ := env.req(t, "DELETE", "/admin/api/channels/"+strconv.FormatInt(a, 10), cookie, ""); code != http.StatusOK {
		t.Fatalf("delete channel: %d %s", code, resp)
	}
	var bindings []store.ModelAliasBinding
	if err := env.db.Find(&bindings).Error; err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 1 || bindings[0].AliasID != alias1 || bindings[0].ChannelID != b {
		t.Fatalf("bindings after cascade = %#v, want only (alias-1, beta)", bindings)
	}
	var aliases []store.ModelAlias
	if err := env.db.Order("name").Find(&aliases).Error; err != nil || len(aliases) != 2 {
		t.Fatalf("aliases must be kept: %v %#v", err, aliases)
	}
	code, body, _ := env.req(t, "GET", "/admin/api/model-aliases", cookie, "")
	if code != http.StatusOK || !strings.Contains(body, `"name":"alias-2"`) || !strings.Contains(body, `"bindings":[]`) {
		t.Fatalf("alias-2 should stay with empty bindings: %d %s", code, body)
	}
	// 零绑定别名不参与目录；有绑定的照常出现
	code, body, _ = env.req(t, "GET", "/admin/api/model-catalog", cookie, "")
	if code != http.StatusOK || !strings.Contains(body, `"model":"alias-1"`) || strings.Contains(body, `"model":"alias-2"`) {
		t.Fatalf("catalog after cascade: %d %s", code, body)
	}
}

// T180：编辑别名时原样保留的「渠道已停用」绑定放行；改动上游名或新建仍严格拒绝。
func TestUpdateAliasToleratesUnchangedDisabledBindings(t *testing.T) {
	env := newEnv(t)
	cookie := readyLogin(t, env)
	ch := t180CreateChannel(t, env, cookie, "alpha", "m")
	t180CreateAlias(t, env, cookie, "alias-x", nil, map[string]any{"channel_id": ch, "upstream_model": "m"})
	if code, resp, _ := env.req(t, "POST", "/admin/api/channels/"+strconv.FormatInt(ch, 10)+"/toggle", cookie, `{"enabled":false}`); code != http.StatusOK {
		t.Fatalf("disable channel: %d %s", code, resp)
	}

	// 未变更：停用别名也能保存（顺带验证 Save 路径下 enabled=false 正确落库）
	code, resp, _ := env.req(t, "PUT", "/admin/api/model-aliases/1", cookie,
		`{"name":"alias-x","enabled":false,"bindings":[{"channel_id":`+strconv.FormatInt(ch, 10)+`,"upstream_model":"m"}]}`)
	if code != http.StatusOK {
		t.Fatalf("unchanged binding to disabled channel must be accepted: %d %s", code, resp)
	}
	var alias store.ModelAlias
	if err := env.db.First(&alias, 1).Error; err != nil || alias.Enabled {
		t.Fatalf("alias must be saved disabled: %v %#v", err, alias)
	}
	var bindings []store.ModelAliasBinding
	if err := env.db.Where("alias_id = ?", 1).Find(&bindings).Error; err != nil || len(bindings) != 1 {
		t.Fatalf("bindings = %v %#v", err, bindings)
	}

	// 改动上游名：仍按停用渠道拒绝
	code, resp, _ = env.req(t, "PUT", "/admin/api/model-aliases/1", cookie,
		`{"name":"alias-x","bindings":[{"channel_id":`+strconv.FormatInt(ch, 10)+`,"upstream_model":"other"}]}`)
	if code != http.StatusBadRequest || !strings.Contains(resp, "已停用") {
		t.Fatalf("changed binding to disabled channel must 400: %d %s", code, resp)
	}
	// 新建别名引用停用渠道：拒绝
	code, resp, _ = env.req(t, "POST", "/admin/api/model-aliases", cookie,
		`{"name":"alias-new","bindings":[{"channel_id":`+strconv.FormatInt(ch, 10)+`,"upstream_model":"m"}]}`)
	if code != http.StatusBadRequest || !strings.Contains(resp, "已停用") {
		t.Fatalf("creating with disabled channel must 400: %d %s", code, resp)
	}
}

// T180：显式停用的渠道 / 别名在创建与配置导入时都不得被 GORM 的列默认值改回启用。
func TestExplicitlyDisabledRowsStayDisabled(t *testing.T) {
	env := newEnv(t)
	cookie := readyLogin(t, env)
	ch := t180CreateChannel(t, env, cookie, "alpha", "m")
	// 创建接口：enabled=false
	t180CreateAlias(t, env, cookie, "alias-off", boolPtr(false), map[string]any{"channel_id": ch, "upstream_model": "m"})
	var alias store.ModelAlias
	if err := env.db.Where("name = ?", "alias-off").First(&alias).Error; err != nil || alias.Enabled {
		t.Fatalf("created alias must be disabled: %v %#v", err, alias)
	}
	// 配置导入：渠道与别名都带 enabled=false
	payload := `{"version":2,"exported_at":"2026-12-04T00:00:00Z","channels":[{"name":"imported-off","type":"openai-compatible","base_url":"https://example.com/v1","priority":0,"weight":1,"models":["m"],"enabled":false}],` +
		`"model_aliases":[{"name":"imported-alias-off","enabled":false,"bindings":[{"channel_name":"imported-off","upstream_model":"m"}]}],"model_fallbacks":[],"tokens":[]}`
	if code, resp, _ := env.req(t, "POST", "/admin/api/config/import", cookie, payload); code != http.StatusOK {
		t.Fatalf("import: %d %s", code, resp)
	}
	var importedChannel store.Channel
	if err := env.db.Where("name = ?", "imported-off").First(&importedChannel).Error; err != nil || importedChannel.Enabled {
		t.Fatalf("imported channel must stay disabled: %v %#v", err, importedChannel)
	}
	var importedAlias store.ModelAlias
	if err := env.db.Where("name = ?", "imported-alias-off").First(&importedAlias).Error; err != nil || importedAlias.Enabled {
		t.Fatalf("imported alias must stay disabled: %v %#v", err, importedAlias)
	}
}
