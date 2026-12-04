package selfupdate

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// tempArtifactPrefix 是自更新写入系统临时目录的安装包前缀（platform.go writeTemporaryArtifact）。
const tempArtifactPrefix = "evergate-update-"

// CleanupTempArtifacts 删除系统临时目录里残留的自更新安装包：自更新进程退出后没人清理，
// 每次更新会留下约 10MB。留 olderThan 宽限，避免删掉仍在运行的安装器。
func CleanupTempArtifacts(olderThan time.Duration) {
	cleanupTempArtifacts(os.TempDir(), time.Now(), olderThan)
}

func cleanupTempArtifacts(dir string, now time.Time, olderThan time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := now.Add(-olderThan)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), tempArtifactPrefix) {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
}
