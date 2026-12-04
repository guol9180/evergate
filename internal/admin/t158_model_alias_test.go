package admin

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"evergate/internal/store"
)

// 验收 6：CRUD + 校验（别名规则 / 渠道存在且启用 / 重复绑定）+ 稳定错误码。
func TestModelAliasCRUDAndValidation(t *testing.T) {
	env := newEnv(t)
	cookie := readyLogin(t, env)
	for i, name := range []string{"alpha", "beta", "off"} {
		body, _ := json.Marshal(map[string]any{
			"name": name, "type": "openai-compatible", "base_url": "https://example.com/v1",
			"models": []string{"m"},
		})
		if code, resp, _ := env.req(t, "POST", "/admin/api/channels", cookie, string(body)); code != 200 {
			t.Fatalf("create channel %d: %d %s", i, code, resp)
		}
	}
	var alpha, beta, off store.Channel
	items := []struct {
		name string
		dest *store.Channel
	}{{"alpha", &alpha}, {"beta", &beta}, {"off", &off}}
	for _, item := range items {
		if err := env.db.Where("name = ?", item.name).First(item.dest).Error; err != nil {
			t.Fatal(err)
		}
	}
	// 停用渠道走 toggle（创建接口固定 enabled=true）
	if code, resp, _ := env.req(t, "POST", "/admin/api/channels/"+strconv.FormatInt(off.ID, 10)+"/toggle", cookie, `{"enabled":false}`); code != 200 {
		t.Fatalf("disable channel off: %d %s", code, resp)
	}

	// 非法别名 / 空绑定 / 渠道不存在 / 渠道停用 / 重复绑定
	cases := []struct {
		payload map[string]any
		want    string
	}{
		{map[string]any{"name": "bad name", "bindings": []any{map[string]any{"channel_id": alpha.ID, "upstream_model": "x"}}}, "alias_invalid"},
		{map[string]any{"name": "no-binding", "bindings": []any{}}, "alias_invalid"},
		{map[string]any{"name": "ghost", "bindings": []any{map[string]any{"channel_id": 9999, "upstream_model": "x"}}}, "alias_invalid"},
		{map[string]any{"name": "disabled", "bindings": []any{map[string]any{"channel_id": off.ID, "upstream_model": "x"}}}, "alias_invalid"},
		{map[string]any{"name": "dup", "bindings": []any{
			map[string]any{"channel_id": alpha.ID, "upstream_model": "x"},
			map[string]any{"channel_id": alpha.ID, "upstream_model": "x"},
		}}, "alias_invalid"},
	}
	for _, tc := range cases {
		body, _ := json.Marshal(tc.payload)
		code, resp, _ := env.req(t, "POST", "/admin/api/model-aliases", cookie, string(body))
		if code != http.StatusBadRequest || !strings.Contains(resp, tc.want) {
			t.Fatalf("payload %v: want 400 %s, got %d %s", tc.payload["name"], tc.want, code, resp)
		}
	}

	// 创建：priority / weight 缺省取渠道值
	body, _ := json.Marshal(map[string]any{
		"name": "gpt-4o",
		"bindings": []any{
			map[string]any{"channel_id": alpha.ID, "upstream_model": "vendor-a/gpt-4o"},
			map[string]any{"channel_id": beta.ID, "upstream_model": "vendor-b/gpt-4o", "priority": 5, "weight": 7},
		},
	})
	code, resp, _ := env.req(t, "POST", "/admin/api/model-aliases", cookie, string(body))
	if code != 200 {
		t.Fatalf("create alias: %d %s", code, resp)
	}
	var created struct {
		Data struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(resp), &created); err != nil {
		t.Fatal(err)
	}
	var bindings []store.ModelAliasBinding
	if err := env.db.Where("alias_id = ?", created.Data.ID).Order("priority asc").Find(&bindings).Error; err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 2 || bindings[0].Priority != 0 || bindings[0].Weight != 1 || bindings[1].Priority != 5 || bindings[1].Weight != 7 {
		t.Fatalf("bindings = %+v", bindings)
	}
	// 同名冲突
	if code, resp, _ := env.req(t, "POST", "/admin/api/model-aliases", cookie, string(body)); code != http.StatusConflict || !strings.Contains(resp, "alias_name_taken") {
		t.Fatalf("duplicate name: %d %s", code, resp)
	}

	// 列表：绑定带渠道名
	code, resp, _ = env.req(t, "GET", "/admin/api/model-aliases", cookie, "")
	if code != 200 || !strings.Contains(resp, `"channel_name":"alpha"`) || !strings.Contains(resp, `"vendor-b/gpt-4o"`) {
		t.Fatalf("list aliases: %d %s", code, resp)
	}

	// 更新：改名 + 停用 + 替换绑定
	update, _ := json.Marshal(map[string]any{
		"name": "gpt-4o-mini", "enabled": false,
		"bindings": []any{map[string]any{"channel_id": beta.ID, "upstream_model": "vendor-b/mini"}},
	})
	if code, resp, _ := env.req(t, "PUT", "/admin/api/model-aliases/"+strconv.FormatInt(created.Data.ID, 10), cookie, string(update)); code != 200 {
		t.Fatalf("update alias: %d %s", code, resp)
	}
	var alias store.ModelAlias
	if err := env.db.First(&alias, created.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	if alias.Name != "gpt-4o-mini" || alias.Enabled {
		t.Fatalf("alias after update = %+v", alias)
	}
	if err := env.db.Where("alias_id = ?", alias.ID).Find(&bindings).Error; err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 1 || bindings[0].UpstreamModel != "vendor-b/mini" {
		t.Fatalf("bindings after update = %+v", bindings)
	}

	// 删除：绑定级联
	if code, resp, _ := env.req(t, "DELETE", "/admin/api/model-aliases/"+strconv.FormatInt(created.Data.ID, 10), cookie, ""); code != 200 {
		t.Fatalf("delete alias: %d %s", code, resp)
	}
	var count int64
	if err := env.db.Model(&store.ModelAliasBinding{}).Where("alias_id = ?", created.Data.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("bindings should be cascaded, count=%d", count)
	}
	if code, resp, _ := env.req(t, "GET", "/admin/api/model-aliases/999999", cookie, ""); code != 404 {
		t.Fatalf("missing alias should 404: %d %s", code, resp)
	}
}

// 验收 8：配置导出含 model_aliases；导入到新环境往返一致；v1 文件无该段则不碰现有别名。
func TestConfigExportImportModelAliases(t *testing.T) {
	env := newEnv(t)
	cookie := readyLogin(t, env)
	for _, name := range []string{"alpha", "beta"} {
		body, _ := json.Marshal(map[string]any{
			"name": name, "type": "openai-compatible", "base_url": "https://example.com/v1", "models": []string{"m"},
		})
		if code, resp, _ := env.req(t, "POST", "/admin/api/channels", cookie, string(body)); code != 200 {
			t.Fatalf("create channel: %d %s", code, resp)
		}
	}
	var alpha, beta store.Channel
	if err := env.db.Where("name = ?", "alpha").First(&alpha).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Where("name = ?", "beta").First(&beta).Error; err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{
		"name": "gpt-4o",
		"bindings": []any{
			map[string]any{"channel_id": alpha.ID, "upstream_model": "vendor-a/gpt-4o", "priority": 1, "weight": 2},
			map[string]any{"channel_id": beta.ID, "upstream_model": "vendor-b/gpt-4o"},
		},
	})
	if code, resp, _ := env.req(t, "POST", "/admin/api/model-aliases", cookie, string(body)); code != 200 {
		t.Fatalf("create alias: %d %s", code, resp)
	}
	code, exported, _ := env.req(t, "GET", "/admin/api/config/export", cookie, "")
	if code != 200 || !strings.Contains(exported, `"version":2`) || !strings.Contains(exported, `"model_aliases":[`) {
		t.Fatalf("export: %d %s", code, exported)
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(exported), &envelope); err != nil {
		t.Fatal(err)
	}

	dst := newEnv(t)
	dcookie := readyCookie(t, dst)
	if code, resp, _ := dst.req(t, "POST", "/admin/api/config/import", dcookie, string(envelope.Data)); code != 200 {
		t.Fatalf("import: %d %s", code, resp)
	}
	code, resp, _ := dst.req(t, "GET", "/admin/api/model-aliases", dcookie, "")
	if code != 200 || !strings.Contains(resp, `"name":"gpt-4o"`) || !strings.Contains(resp, `"channel_name":"alpha"`) ||
		!strings.Contains(resp, `"vendor-b/gpt-4o"`) || !strings.Contains(resp, `"priority":1`) || !strings.Contains(resp, `"weight":2`) {
		t.Fatalf("imported aliases: %d %s", code, resp)
	}

	// v1 文件（无 model_aliases 段）导入后现有别名保留
	var v1 map[string]any
	if err := json.Unmarshal(envelope.Data, &v1); err != nil {
		t.Fatal(err)
	}
	v1["version"] = 1
	delete(v1, "model_aliases")
	v1Raw, _ := json.Marshal(v1)
	if code, resp, _ := dst.req(t, "POST", "/admin/api/config/import", dcookie, string(v1Raw)); code != 200 {
		t.Fatalf("import v1: %d %s", code, resp)
	}
	if code, resp, _ := dst.req(t, "GET", "/admin/api/model-aliases", dcookie, ""); code != 200 || !strings.Contains(resp, `"name":"gpt-4o"`) {
		t.Fatalf("v1 import must keep aliases: %d %s", code, resp)
	}

	// v2 导入引用不存在的渠道 → 400 整体拒绝
	var bad map[string]any
	_ = json.Unmarshal(envelope.Data, &bad)
	bad["model_aliases"] = []any{map[string]any{
		"name": "ghost", "enabled": true, "bindings": []any{map[string]any{"channel_name": "nope", "upstream_model": "x"}},
	}}
	badRaw, _ := json.Marshal(bad)
	if code, resp, _ := dst.req(t, "POST", "/admin/api/config/import", dcookie, string(badRaw)); code != 400 || !strings.Contains(resp, "config_aliases_invalid") {
		t.Fatalf("import with ghost channel should 400: %d %s", code, resp)
	}
}
