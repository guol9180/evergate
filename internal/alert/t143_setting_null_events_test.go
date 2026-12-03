package alert

import (
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"evergate/internal/store"
)

// 旧版本把空事件列表持久化为 JSON null；读出时必须归一为空切片，API 契约（events 是数组）对历史数据同样成立。
func TestSettingNormalizesLegacyNullEvents(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "alert.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	m := New(db, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return time.Unix(3000, 0).UTC() }, nil)
	if err := db.Create(&store.AlertSetting{ID: settingRowID, Enabled: false, Preset: PresetGeneric, URL: "", Events: nil}).Error; err != nil {
		t.Fatalf("seed legacy row: %v", err)
	}

	setting, err := m.Setting()
	if err != nil {
		t.Fatalf("setting: %v", err)
	}
	if setting.Events == nil || len(setting.Events) != 0 {
		t.Fatalf("events = %#v, want empty non-nil slice", setting.Events)
	}
	raw, err := json.Marshal(setting)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"events":[]`) {
		t.Fatalf("json must carry an empty array, got %s", raw)
	}
}
