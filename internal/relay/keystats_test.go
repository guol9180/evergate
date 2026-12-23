package relay

import (
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/gorm"

	"evergate/internal/store"
)

func newKeyStatsFixture(tb testing.TB) (*gorm.DB, int64) {
	tb.Helper()
	db, err := store.Open(filepath.Join(tb.TempDir(), "keystats.db"))
	if err != nil {
		tb.Fatalf("open db: %v", err)
	}
	if err := store.Migrate(db); err != nil {
		tb.Fatalf("migrate: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		tb.Cleanup(func() { _ = sqlDB.Close() })
	}
	ch := &store.Channel{Name: "stats", Type: "openai-compatible", BaseURL: "http://127.0.0.1:1/v1", Models: []string{"m"}, Enabled: true}
	if err := db.Create(ch).Error; err != nil {
		tb.Fatalf("create channel: %v", err)
	}
	key := &store.ChannelKey{ChannelID: ch.ID, KeyCipher: "cipher", Enabled: true, Weight: 1, State: store.KeyStateActive}
	if err := db.Create(key).Error; err != nil {
		tb.Fatalf("create key: %v", err)
	}
	return db, key.ID
}

func TestKeyStatsWriterMergesAndFlushes(t *testing.T) {
	db, keyID := newKeyStatsFixture(t)
	w := newKeyStatsWriter(db, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now)

	w.Add(keyID, true, "")
	w.Add(keyID, true, "")
	w.Add(keyID, false, "boom")
	w.Flush()

	var row store.ChannelKey
	if err := db.First(&row, keyID).Error; err != nil {
		t.Fatalf("reload key: %v", err)
	}
	if row.SuccessCount != 2 || row.FailCount != 1 || row.LastError != "boom" || row.LastUsedAt == nil {
		t.Fatalf("merged stats = %#v", row)
	}

	// 成功会把 last_error 清空（与逐条写入的最终状态一致）。
	w.Add(keyID, true, "")
	w.Flush()
	if err := db.First(&row, keyID).Error; err != nil {
		t.Fatalf("reload key: %v", err)
	}
	if row.SuccessCount != 3 || row.FailCount != 1 || row.LastError != "" {
		t.Fatalf("stats after success = %#v", row)
	}
	w.Close()
}

func TestKeyStatsWriterCloseFlushesPending(t *testing.T) {
	db, keyID := newKeyStatsFixture(t)
	w := newKeyStatsWriter(db, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now)
	w.Add(keyID, false, "offline")
	w.Close() // 停机会停协程并刷掉最后一批

	var row store.ChannelKey
	if err := db.First(&row, keyID).Error; err != nil {
		t.Fatalf("reload key: %v", err)
	}
	if row.FailCount != 1 || row.LastError != "offline" {
		t.Fatalf("close did not flush pending stats: %#v", row)
	}
}

func TestKeyStatsWriterBatchPreservesPerKeyDeltas(t *testing.T) {
	db, firstID := newKeyStatsFixture(t)
	var first store.ChannelKey
	if err := db.First(&first, firstID).Error; err != nil {
		t.Fatalf("read first key: %v", err)
	}
	keys := make([]store.ChannelKey, 0, 12)
	keys = append(keys, first)
	for i := 1; i < cap(keys); i++ {
		keys = append(keys, store.ChannelKey{
			ChannelID: first.ChannelID, KeyCipher: "cipher", Enabled: true, Weight: 1, State: store.KeyStateActive,
		})
	}
	if err := db.Create(keys[1:]).Error; err != nil {
		t.Fatalf("create keys: %v", err)
	}
	clock := time.Unix(1_700_000_000, 0).UTC()
	w := newKeyStatsWriter(db, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return clock })
	for i := range keys {
		w.Add(keys[i].ID, true, "")
		w.Add(keys[i].ID, true, "")
		if i%2 == 0 {
			w.Add(keys[i].ID, false, "failure-"+string(rune('a'+i)))
		} else {
			w.Add(keys[i].ID, true, "cleared")
		}
	}
	w.Flush()

	var rows []store.ChannelKey
	if err := db.Order("id asc").Find(&rows).Error; err != nil {
		t.Fatalf("reload keys: %v", err)
	}
	for i, row := range rows {
		wantFail := int64(0)
		wantError := ""
		if i%2 == 0 {
			wantFail = 1
			wantError = "failure-" + string(rune('a'+i))
		}
		wantSuccess := int64(3)
		if i%2 == 0 {
			wantSuccess = 2
		}
		if row.SuccessCount != wantSuccess || row.FailCount != wantFail || row.LastError != wantError ||
			row.LastUsedAt == nil || !row.LastUsedAt.Equal(clock) {
			t.Fatalf("key %d stats = %#v, want success=%d fail=%d error=%q", row.ID, row, wantSuccess, wantFail, wantError)
		}
	}
	w.Close()
}

// 对比旧路径（每次尝试同步 UPDATE）与现在（只入队）的单次成本。
func BenchmarkKeyStatsPersistence(b *testing.B) {
	db, keyID := newKeyStatsFixture(b)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	b.Run("sync-update", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			err := db.Model(&store.ChannelKey{}).Where("id = ?", keyID).Updates(map[string]any{
				"success_count": gorm.Expr("success_count + 1"),
				"last_used_at":  time.Now().UTC(),
				"last_error":    "",
			}).Error
			if err != nil {
				b.Fatalf("update: %v", err)
			}
		}
	})

	b.Run("async-enqueue", func(b *testing.B) {
		w := newKeyStatsWriter(db, logger, time.Now)
		defer w.Close()
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			w.Add(keyID, true, "")
		}
		b.StopTimer()
		w.Flush()
	})
}

func BenchmarkKeyStatsBatchFlush(b *testing.B) {
	db, firstKeyID := newKeyStatsFixture(b)
	var first store.ChannelKey
	if err := db.First(&first, firstKeyID).Error; err != nil {
		b.Fatalf("read first key: %v", err)
	}
	batch := make([]store.ChannelKey, 0, 100)
	batch = append(batch, first)
	for i := 1; i < cap(batch); i++ {
		batch = append(batch, store.ChannelKey{
			ChannelID: first.ChannelID, KeyCipher: "cipher", Enabled: true, Weight: 1, State: store.KeyStateActive,
		})
	}
	if err := db.Create(batch[1:]).Error; err != nil {
		b.Fatalf("create keys: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	b.Run("per-key-updates", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			for j := range batch {
				keyID := batch[j].ID
				if err := db.Model(&store.ChannelKey{}).Where("id = ?", keyID).Updates(map[string]any{
					"success_count": gorm.Expr("success_count + 1"),
					"last_used_at":  time.Now().UTC(),
					"last_error":    "",
				}).Error; err != nil {
					b.Fatalf("update %d: %v", keyID, err)
				}
			}
		}
	})

	b.Run("batch-writer", func(b *testing.B) {
		w := newKeyStatsWriter(db, logger, time.Now)
		defer w.Close()
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			b.StopTimer()
			for j := range batch {
				w.Add(batch[j].ID, true, "")
			}
			b.StartTimer()
			w.Flush()
		}
	})
}
