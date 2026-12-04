package selfupdate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanupTempArtifactsRemovesOnlyStaleInstallers(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	write := func(name string, age time.Duration) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		stamp := now.Add(-age)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		return path
	}
	stale := write("evergate-update-1234.exe", 48*time.Hour)
	fresh := write("evergate-update-5678.exe", 2*time.Hour)
	other := write("evergate-other.txt", 48*time.Hour)
	if err := os.Mkdir(filepath.Join(dir, "evergate-update-dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	cleanupTempArtifacts(dir, now, 24*time.Hour)

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale installer must be removed")
	}
	for _, kept := range []string{fresh, other, filepath.Join(dir, "evergate-update-dir")} {
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("%s must be kept: %v", kept, err)
		}
	}
}
