package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"evergate/internal/pool"
	"evergate/internal/provider"
	"evergate/internal/store"
)

func TestComputeCatalogDiffRespectsMappingAndDedupes(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	ch := &store.Channel{Models: []string{"a", "b"}, ModelMapping: map[string]string{"b": "b-up"}}

	diff := ComputeCatalogDiff(ch, []string{"a", "b-up", "c", "c", " "}, now)
	if strings.Join(diff.Added, ",") != "c" || len(diff.Removed) != 0 || diff.UpstreamCount != 3 {
		t.Fatalf("diff = %+v", diff)
	}
	if !diff.CheckedAt.Equal(now) {
		t.Fatalf("checked_at = %v", diff.CheckedAt)
	}

	// 上游目录里 b-up 消失 → 渠道声明的 b 疑似下线（按上游名比较）
	diff = ComputeCatalogDiff(ch, []string{"a"}, now)
	if strings.Join(diff.Removed, ",") != "b-up" || len(diff.Added) != 0 {
		t.Fatalf("removed diff = %+v", diff)
	}
}

// 同步只写 catalog_diff，不改渠道模型列表，也不影响 key 状态机。
func TestSyncChannelCatalogPersistsDiffWithoutTouchingModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "keep"}, {"id": "brand-new"}}})
	}))
	t.Cleanup(server.Close)

	db, err := store.Open(filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	master, _ := store.GenerateRandomKey()
	clock := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	pl := pool.NewManager(3, pool.DefaultCooldownSchedule, func() time.Time { return clock })
	ch := &store.Channel{
		Name: "cat", Type: "openai-compatible", BaseURL: server.URL + "/v1",
		Models: []string{"keep", "gone"}, Enabled: true, Status: store.ChannelStatusActive,
	}
	if err := db.Create(ch).Error; err != nil {
		t.Fatal(err)
	}
	cipher, _ := store.Encrypt("sk-cat", master)
	key := &store.ChannelKey{ChannelID: ch.ID, KeyCipher: cipher, Enabled: true, Weight: 1, State: store.KeyStateActive}
	if err := db.Create(key).Error; err != nil {
		t.Fatal(err)
	}
	opt := CatalogSyncOptions{
		DB: db, MasterKey: master, Pool: pl, Client: server.Client(),
		Now: func() time.Time { return clock }, Timeout: func() time.Duration { return 2 * time.Second },
	}

	diff, err := SyncChannelCatalog(context.Background(), opt, ch)
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if strings.Join(diff.Added, ",") != "brand-new" || strings.Join(diff.Removed, ",") != "gone" || diff.UpstreamCount != 2 {
		t.Fatalf("diff = %+v", diff)
	}

	var stored store.Channel
	if err := db.First(&stored, ch.ID).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Join(stored.Models, ",") != "keep,gone" {
		t.Fatalf("channel models must not be rewritten: %v", stored.Models)
	}
	if len(stored.CatalogDiff.Added) != 1 || stored.CatalogDiff.Added[0] != "brand-new" || !stored.CatalogDiff.CheckedAt.Equal(clock) {
		t.Fatalf("persisted diff = %+v", stored.CatalogDiff)
	}
	if state := pl.StateMachine().State(key.ID); state != store.KeyStateActive {
		t.Fatalf("catalog sync must not change key state, got %s", state)
	}

	// 没有 key 的渠道：跳过并返回明确错误，不写 diff
	if err := db.Model(&store.ChannelKey{}).Where("id = ?", key.ID).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	pl.Reset(key.ID)
	if _, err := SyncChannelCatalog(context.Background(), opt, ch); err != ErrNoKeyForCatalog {
		t.Fatalf("no-key sync err = %v", err)
	}
}

// 首把 key 已 401 时其余 key 仍可用：按池顺序逐把尝试；只有全部被拒才汇总失败；与 key 无关的错误不换 key。
func TestFetchCatalogTriesEveryEligibleKey(t *testing.T) {
	var seen []string
	var mode atomic.Int32 // 0 = 拒绝 sk-bad、放行 sk-good；1 = 全部 401；2 = 全部 500
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		switch mode.Load() {
		case 1:
			http.Error(w, `{"error":{"message":"invalid api key"}}`, http.StatusUnauthorized)
		case 2:
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			if r.Header.Get("Authorization") == "Bearer sk-bad" {
				http.Error(w, `{"error":{"message":"invalid api key"}}`, http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "m1"}}})
		}
	}))
	t.Cleanup(server.Close)

	db, err := store.Open(filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	master, _ := store.GenerateRandomKey()
	clock := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	pl := pool.NewManager(3, pool.DefaultCooldownSchedule, func() time.Time { return clock })
	ch := &store.Channel{Name: "multi", Type: "openai-compatible", BaseURL: server.URL + "/v1", Enabled: true}
	if err := db.Create(ch).Error; err != nil {
		t.Fatal(err)
	}
	// 权重高的 bad 排在前面：首把失败后必须轮到 good
	for _, k := range []struct {
		plain  string
		weight int
	}{{"sk-bad", 5}, {"sk-good", 1}} {
		cipher, _ := store.Encrypt(k.plain, master)
		if err := db.Create(&store.ChannelKey{ChannelID: ch.ID, KeyCipher: cipher, Enabled: true, Weight: k.weight, State: store.KeyStateActive}).Error; err != nil {
			t.Fatal(err)
		}
	}
	opt := CatalogSyncOptions{
		DB: db, MasterKey: master, Pool: pl, Client: server.Client(),
		Now: func() time.Time { return clock }, Timeout: func() time.Duration { return 2 * time.Second },
	}

	result, err := FetchCatalog(context.Background(), opt, ch)
	if err != nil || len(result.Models) != 1 || result.Models[0] != "m1" {
		t.Fatalf("first key rejected should fall through to the next: result=%+v err=%v", result, err)
	}
	if len(seen) != 2 || seen[0] != "Bearer sk-bad" || seen[1] != "Bearer sk-good" {
		t.Fatalf("keys must be tried in weight order: %v", seen)
	}
	var keys []store.ChannelKey
	if err := db.Where("channel_id = ?", ch.ID).Find(&keys).Error; err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		if state := pl.StateMachine().State(key.ID); state != store.KeyStateActive {
			t.Fatalf("catalog fetch must not change key state, got %s", state)
		}
	}

	seen = nil
	mode.Store(1)
	_, err = FetchCatalog(context.Background(), opt, ch)
	var rejected *AllKeysRejectedError
	if !errors.As(err, &rejected) || len(rejected.Reasons) != 2 || len(seen) != 2 {
		t.Fatalf("all keys rejected should aggregate reasons: %v seen=%v", err, seen)
	}
	if !strings.Contains(rejected.Error(), "鉴权失败（HTTP 401）") {
		t.Fatalf("reason should be human readable: %v", rejected)
	}

	seen = nil
	mode.Store(2)
	_, err = FetchCatalog(context.Background(), opt, ch)
	var statusErr *provider.StatusError
	if !errors.As(err, &statusErr) || statusErr.StatusCode != 500 || len(seen) != 1 {
		t.Fatalf("non-key errors must return immediately without trying other keys: %v seen=%v", err, seen)
	}
}
