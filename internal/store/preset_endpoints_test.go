package store

import (
	"path/filepath"
	"testing"
)

func TestBackfillPresetEndpointsOnlyTouchesPristinePresetChannels(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "preset.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&Channel{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	channels := []Channel{
		{Name: "zhipu", Type: "openai-compatible", PresetID: "bigmodel", BaseURL: "https://open.bigmodel.cn/api/paas/v4", SupportsResponses: true},
		{Name: "zhipu-custom-base", Type: "openai-compatible", PresetID: "bigmodel", BaseURL: "https://proxy.example.com/api/paas/v4", SupportsResponses: true},
		{Name: "coding", Type: "openai-compatible", PresetID: "zai-coding", BaseURL: "https://api.z.ai/api/coding/paas/v4"},
		{Name: "manual", Type: "openai-compatible", PresetID: "", BaseURL: "https://api.z.ai/api/coding/paas/v4"},
	}
	if err := db.Create(&channels).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := BackfillPresetEndpoints(db); err != nil {
		t.Fatalf("backfill: %v", err)
	}

	load := func(name string) Channel {
		var ch Channel
		if err := db.Where("name = ?", name).First(&ch).Error; err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		return ch
	}
	zhipu := load("zhipu")
	if zhipu.ResponsesBaseURL != "https://open.bigmodel.cn/api/v1" || zhipu.MessagesBaseURL != "https://open.bigmodel.cn/api/anthropic" || !zhipu.SupportsAnthropic {
		t.Fatalf("zhipu backfill = %+v", zhipu)
	}
	untouched := load("zhipu-custom-base")
	if untouched.ResponsesBaseURL != "" || untouched.MessagesBaseURL != "" || untouched.SupportsAnthropic {
		t.Fatalf("custom base channel should stay untouched: %+v", untouched)
	}
	coding := load("coding")
	if coding.ResponsesBaseURL != "https://api.z.ai/api/v1" || coding.MessagesBaseURL != "https://api.z.ai/api/anthropic" ||
		!coding.SupportsResponses || !coding.SupportsAnthropic {
		t.Fatalf("coding backfill = %+v", coding)
	}
	manual := load("manual")
	if manual.ResponsesBaseURL != "" || manual.MessagesBaseURL != "" {
		t.Fatalf("non-preset channel should stay untouched: %+v", manual)
	}

	// 幂等：再次执行不会覆盖用户随后手改的协议地址
	if err := db.Model(&Channel{}).Where("name = ?", "zhipu").Updates(map[string]any{"messages_base_url": "https://proxy.example.com/anthropic"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := BackfillPresetEndpoints(db); err != nil {
		t.Fatalf("second backfill: %v", err)
	}
	if got := load("zhipu").MessagesBaseURL; got != "https://proxy.example.com/anthropic" {
		t.Fatalf("second backfill overrode user value: %s", got)
	}
}
