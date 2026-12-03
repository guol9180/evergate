package httpproxy

import (
	"path/filepath"
	"testing"

	"evergate/internal/store"
)

func TestStoreSaveLoadRoundTripKeepsPasswordHidden(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "proxy.db"))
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
	key, _ := store.GenerateRandomKey()
	if err := db.Create(&store.RuntimeSetting{ID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	st, err := LoadStore(db, key, NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	if st.Registry().Config().Enabled() {
		t.Fatal("fresh install must be direct")
	}

	saved, err := st.Save(Saved{Enabled: true, Scheme: "http", Host: "proxy.internal", Port: "8080", Username: "alice", Bypass: "localhost, .corp"}, "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if !saved.HasPassword || saved.Bypass != "localhost, .corp" {
		t.Fatalf("saved = %+v", saved)
	}
	cfg := st.Registry().Config()
	if !cfg.Enabled() || cfg.URL.Host != "proxy.internal:8080" || cfg.URL.User.String() != "alice:s3cret" {
		t.Fatalf("registry cfg = %s", cfg.URL.String())
	}

	// 重新加载：模拟重启后从库恢复，密码仍在但 Load 不回显
	st2, err := LoadStore(db, key, NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := st2.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Username != "alice" || !loaded.HasPassword || loaded.Host != "proxy.internal" || loaded.Bypass != "localhost, .corp" {
		t.Fatalf("loaded = %+v", loaded)
	}
	if pw, _ := st2.Registry().Config().URL.User.Password(); pw != "s3cret" {
		t.Fatalf("password lost after reload: %q", pw)
	}

	// 只改主机、密码留空：必须沿用旧密码
	loaded.Host = "proxy2.internal"
	saved2, err := st2.Save(loaded, "")
	if err != nil {
		t.Fatal(err)
	}
	if !saved2.HasPassword {
		t.Fatal("empty password must keep the saved one")
	}
	if pw, _ := st2.Registry().Config().URL.User.Password(); pw != "s3cret" {
		t.Fatalf("password not preserved: %q", pw)
	}
}

func TestStoreDisableClearsCipherAndGoesDirect(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "proxy.db"))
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
	key, _ := store.GenerateRandomKey()
	if err := db.Create(&store.RuntimeSetting{ID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	st, _ := LoadStore(db, key, NewRegistry())
	if _, err := st.Save(Saved{Enabled: true, Scheme: "socks5", Host: "127.0.0.1", Port: "1080"}, "pw"); err != nil {
		t.Fatal(err)
	}
	saved, err := st.Save(Saved{Enabled: false}, "")
	if err != nil {
		t.Fatal(err)
	}
	if saved.Enabled || saved.HasPassword || st.Registry().Config().Enabled() {
		t.Fatalf("disable must go direct: %+v cfg=%v", saved, st.Registry().Config().Enabled())
	}
	var row store.RuntimeSetting
	if err := db.First(&row, "id = ?", 1).Error; err != nil {
		t.Fatal(err)
	}
	if row.ProxyEnabled || row.ProxyCipher != "" {
		t.Fatalf("cipher must be cleared on disable: %+v", row)
	}
}

func TestStoreRejectsInvalidConfigWithoutWriting(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "proxy.db"))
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
	key, _ := store.GenerateRandomKey()
	if err := db.Create(&store.RuntimeSetting{ID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	st, _ := LoadStore(db, key, NewRegistry())
	if _, err := st.Save(Saved{Enabled: true, Scheme: "ftp", Host: "x"}, ""); err == nil {
		t.Fatal("invalid scheme must be rejected")
	}
	var row store.RuntimeSetting
	_ = db.First(&row, "id = ?", 1).Error
	if row.ProxyEnabled {
		t.Fatal("rejected save must not touch db")
	}
}
