package store

import (
	"path/filepath"
	"testing"
)

// 验收 2：上游名 ≠ 对外名的 mapping 归并为别名绑定（priority / weight 取渠道值），同名映射不生成，幂等。
func TestMigrateModelAliasesFromChannelMappings(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "alias.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&Channel{}, &ModelAlias{}, &ModelAliasBinding{}, &SchemaMeta{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	channels := []Channel{
		{
			Name: "a", Type: "openai-compatible", BaseURL: "https://a.example.com", Priority: 0, Weight: 3,
			Models: []string{"gpt-4o", "same"}, ModelMapping: map[string]string{"gpt-4o": "vendor-a/gpt-4o", "same": "same"},
		},
		{
			Name: "b", Type: "openai-compatible", BaseURL: "https://b.example.com", Priority: 5, Weight: 7,
			Models: []string{"gpt-4o", "only-b"}, ModelMapping: map[string]string{"gpt-4o": "vendor-b/gpt-4o", "only-b": "vendor-b/x"},
		},
	}
	if err := db.Create(&channels).Error; err != nil {
		t.Fatalf("create channels: %v", err)
	}
	// Open() 已对空库跑过一次迁移并写入标记；清掉标记以验证「有存量 mapping 的升级路径」。
	if err := db.Where("key = ?", aliasMigratedKey).Delete(&SchemaMeta{}).Error; err != nil {
		t.Fatal(err)
	}
	for run := 1; run <= 2; run++ {
		if err := MigrateModelAliases(db); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
	}
	var aliases []ModelAlias
	if err := db.Order("name asc").Find(&aliases).Error; err != nil {
		t.Fatal(err)
	}
	if len(aliases) != 2 || aliases[0].Name != "gpt-4o" || aliases[1].Name != "only-b" {
		t.Fatalf("aliases = %+v（同名映射不应生成，且幂等不重复）", aliases)
	}
	var bindings []ModelAliasBinding
	if err := db.Order("alias_id asc, channel_id asc").Find(&bindings).Error; err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 3 {
		t.Fatalf("bindings = %+v", bindings)
	}
	byKey := map[string]ModelAliasBinding{}
	channelName := map[int64]string{1: "a", 2: "b"}
	for _, b := range bindings {
		alias := "gpt-4o"
		if b.AliasID == aliases[1].ID {
			alias = "only-b"
		}
		byKey[alias+"/"+channelName[b.ChannelID]+"/"+b.UpstreamModel] = b
	}
	if a := byKey["gpt-4o/a/vendor-a/gpt-4o"]; a.Priority != 0 || a.Weight != 3 {
		t.Fatalf("绑定应取渠道 priority/weight: %+v", a)
	}
	if b := byKey["gpt-4o/b/vendor-b/gpt-4o"]; b.Priority != 5 || b.Weight != 7 {
		t.Fatalf("绑定应取渠道 priority/weight: %+v", b)
	}
	if _, ok := byKey["only-b/b/vendor-b/x"]; !ok {
		t.Fatalf("缺少 only-b 绑定: %+v", bindings)
	}
	if got, _ := GetSchemaMeta(db, aliasMigratedKey); got == "" {
		t.Fatal("应写入 alias_migrated 标记")
	}
}

func TestValidateAliasName(t *testing.T) {
	for _, bad := range []string{"", "has space", "has:colon", "tab\tname", string(make([]byte, 101))} {
		if err := ValidateAliasName(bad); err == nil {
			t.Fatalf("%q should be rejected", bad)
		}
	}
	for _, ok := range []string{"gpt-4o", "vendor/model", "a.b_c-1"} {
		if err := ValidateAliasName(ok); err != nil {
			t.Fatalf("%q should be accepted: %v", ok, err)
		}
	}
}
