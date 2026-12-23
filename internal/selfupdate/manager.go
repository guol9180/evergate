// Package selfupdate 实现标准发行包更新：Windows/macOS 下载版本化安装器，
// Linux 下载版本化 tar.gz 后安全提取并原位置换。
package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"evergate/internal/npmregistry"
	"evergate/internal/store"
	"evergate/internal/update"
	"gorm.io/gorm"
)

const (
	StageDownloading = "downloading"
	StageVerifying   = "verifying"
	StageInstalling  = "installing"
	StageRestarting  = "restarting"
	StageFailed      = "failed"

	jobTimeout = 10 * time.Minute
)

var versionPattern = regexp.MustCompile(`^v?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)$`)

// ErrBusy 表示已有更新任务在执行。
var ErrBusy = errors.New("已有更新任务在进行中")

// Options 是 selfupdate 装配依赖。
type Options struct {
	CurrentVersion string
	Executable     string // 为空时取 os.Executable()
	Args           []string
	WorkDir        string
	Registries     []string
	Latest         func(context.Context) (update.Status, error)
	Client         *http.Client
	Logger         *slog.Logger
	Now            func() time.Time
	RequestRestart func()
	// DB 启用后，重启前的任务状态写入 SQLite；进程退出后新进程可识别未完成更新。
	DB *gorm.DB
	// OnFailure 在更新任务失败时回调（用于告警），调用时已释放内部锁。
	OnFailure func(message string)
	GOOS      string
	GOARCH    string
}

// Capability 描述当前安装是否允许自更新，用于管理台提前提示。
type Capability struct {
	Available  bool   `json:"available"`
	Reason     string `json:"reason,omitempty"`
	Executable string `json:"executable,omitempty"`
	Platform   string `json:"platform"`
	Dev        bool   `json:"dev"`
}

// Job 是一次更新任务的可轮询状态。
type Job struct {
	ID            string `json:"id"`
	Stage         string `json:"stage"`
	Progress      int    `json:"progress"`
	Source        string `json:"source,omitempty"`
	TargetVersion string `json:"target_version"`
	Message       string `json:"message,omitempty"`
	Error         string `json:"error,omitempty"`
	FailedStage   string `json:"failed_stage,omitempty"`
	BackupPath    string `json:"backup_path,omitempty"`
	Cancelable    bool   `json:"cancelable"`
	// RestartRequestedAt 是重启信号发出时间；重启失败后保留，便于用户重试。
	RestartRequestedAt *time.Time `json:"restart_requested_at,omitempty"`
	// RestartFailed 表示重启编排失败且当前进程仍在运行；可调用 Restart 重试。
	RestartFailed bool      `json:"restart_failed,omitempty"`
	StartedAt     time.Time `json:"started_at"`
	UpdatedAt     time.Time `json:"updated_at"`

	launchPath string
	launchArgs []string
	launchDir  string
}

func (j Job) clone() Job {
	out := j
	out.launchArgs = append([]string(nil), j.launchArgs...)
	return out
}

// LaunchSpec 是新进程启动参数（重启前由 main 消费）。
type LaunchSpec struct {
	Path string
	Args []string
	Dir  string
}

// Manager 串行执行更新任务；同一时刻只允许一个活动任务。
type Manager struct {
	opt Options

	mu      sync.Mutex
	job     *Job
	pending *LaunchSpec
	cancel  context.CancelFunc
	restart func() error
}

// New 创建 Manager。
func New(opt Options) *Manager {
	if opt.Logger == nil {
		opt.Logger = slog.Default()
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if len(opt.Registries) == 0 {
		opt.Registries = npmregistry.Default()
	}
	opt.Registries = npmregistry.Normalize(opt.Registries)
	if opt.Client == nil {
		opt.Client = &http.Client{Timeout: downloadTimeout}
	}
	if opt.GOOS == "" {
		opt.GOOS = runtime.GOOS
	}
	if opt.GOARCH == "" {
		opt.GOARCH = runtime.GOARCH
	}
	if opt.Executable == "" {
		if exe, err := os.Executable(); err == nil {
			opt.Executable = exe
		}
	}
	if opt.WorkDir == "" {
		if wd, err := os.Getwd(); err == nil {
			opt.WorkDir = wd
		}
	}
	opt.Args = append([]string(nil), opt.Args...)
	return &Manager{opt: opt}
}

// Capability 返回当前安装的可更新能力；不可用时 Reason 给出可操作提示。
func (m *Manager) Capability() Capability {
	cap := Capability{
		Executable: m.opt.Executable,
		Platform:   m.opt.GOOS + "/" + m.opt.GOARCH,
	}
	if m.devVersion() {
		cap.Dev = true
		cap.Reason = "开发版本（dev/dirty/git describe）不支持自动更新，请使用正式 Release 版本"
		return cap
	}
	if m.opt.Executable == "" {
		cap.Reason = "无法定位当前可执行文件"
		return cap
	}
	lower := strings.ToLower(filepath.Clean(m.opt.Executable))
	if strings.Contains(lower, "go-build") || strings.Contains(lower, "\\temp\\go-build") {
		cap.Reason = "go run 临时可执行文件不支持自动更新，请使用正式安装的二进制"
		return cap
	}
	if err := validateInstallation(m.opt.GOOS, m.opt.Executable); err != nil {
		cap.Reason = err.Error()
		return cap
	}
	cap.Available = true
	return cap
}

// Start 创建并异步执行更新任务。version 为空时使用 Latest 返回的最新版本。
// source 仅接受 github / auto；npm 包由 npm 独立更新。
func (m *Manager) Start(version, source string) (*Job, error) {
	if m.opt.RequestRestart == nil {
		return nil, errors.New("重启编排未配置")
	}
	cap := m.Capability()
	if !cap.Available {
		return nil, errors.New(cap.Reason)
	}
	source = strings.ToLower(strings.TrimSpace(source))
	switch source {
	case "", "auto":
		source = "auto"
	case "npm", "github":
	default:
		return nil, fmt.Errorf("标准安装包更新不支持通道 %q", source)
	}

	target, err := m.resolveTarget(version)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	if m.job != nil && m.job.Stage != StageFailed {
		m.mu.Unlock()
		return nil, ErrBusy
	}
	job := &Job{
		ID:            fmt.Sprintf("%d", m.opt.Now().UnixNano()),
		Stage:         StageDownloading,
		Progress:      5,
		TargetVersion: target,
		Message:       "准备下载平台安装包…",
		Cancelable:    true,
		StartedAt:     m.opt.Now(),
		UpdatedAt:     m.opt.Now(),
	}
	m.job = job
	ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)
	m.cancel = cancel
	out := job.clone()
	m.mu.Unlock()

	go m.run(ctx, cancel, job.ID, target, source)
	return &out, nil
}

func (m *Manager) resolveTarget(version string) (string, error) {
	version = strings.TrimSpace(version)
	if version == "" {
		if m.opt.Latest == nil {
			return "", errors.New("无法获取最新版本")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		status, err := m.opt.Latest(ctx)
		if err != nil {
			return "", fmt.Errorf("查询最新版本失败: %w", err)
		}
		version = status.LatestVersion
	}
	match := versionPattern.FindStringSubmatch(version)
	if match == nil {
		return "", fmt.Errorf("非法版本号 %q", version)
	}
	target := match[1]
	if update.CompareVersions(m.opt.CurrentVersion, target) >= 0 {
		return "", fmt.Errorf("当前版本 %s 已不低于目标版本 %s", m.opt.CurrentVersion, target)
	}
	return target, nil
}

func (m *Manager) run(ctx context.Context, cancel context.CancelFunc, id, target, source string) {
	defer cancel()
	defer m.clearCancel()

	m.setStage(id, StageDownloading, 15, "正在下载平台安装包…")
	artifact, usedSource, err := m.download(ctx, target, source)
	if err != nil {
		m.fail(id, "下载或校验失败："+err.Error())
		return
	}
	m.setStageWithSource(id, StageVerifying, 55, usedSource, "下载完成，正在校验 SHA256 与平台签名…")
	if err := m.verifyArtifact(ctx, artifact); err != nil {
		m.fail(id, "平台安装包校验失败："+err.Error())
		return
	}

	m.setStageWithSource(id, StageInstalling, 75, usedSource, installMessage(m.opt.GOOS))
	spec, backup, err := m.installArtifact(ctx, target, artifact)
	if err != nil {
		m.fail(id, "准备安装失败："+err.Error())
		return
	}

	m.mu.Lock()
	if m.job != nil && m.job.ID == id {
		m.job.Source = usedSource
		m.job.BackupPath = backup
		m.job.Stage = StageRestarting
		m.job.Progress = 95
		m.job.Message = "正在优雅退出并进入安装流程…"
		m.job.Cancelable = false
		m.job.UpdatedAt = m.opt.Now()
		m.job.launchPath = spec.Path
		m.job.launchArgs = append([]string(nil), spec.Args...)
		m.job.launchDir = spec.Dir
	}
	m.pending = &spec
	m.persistRecoveryLocked(m.job)
	m.mu.Unlock()

	m.opt.Logger.Info("self-update prepared platform installer and restart",
		slog.String("target", target), slog.String("source", usedSource), slog.String("backup", backup))
	time.Sleep(600 * time.Millisecond)
	m.requestRestart(id)
}

// requestRestart 发出重启请求；调用方负责在失败时保留可重试的安装参数。
func (m *Manager) requestRestart(id string) {
	m.opt.RequestRestart()
	m.mu.Lock()
	if m.job == nil || m.job.ID != id {
		m.mu.Unlock()
		return
	}
	now := m.opt.Now()
	if m.job.RestartRequestedAt == nil {
		m.job.RestartRequestedAt = &now
	}
	m.job.Stage = StageRestarting
	m.job.RestartFailed = false
	m.job.UpdatedAt = now
	m.persistRecoveryLocked(m.job)
	m.mu.Unlock()
}

// Restart 重试上一次已安装但尚未完成重启的更新。
func (m *Manager) Restart() error {
	m.mu.Lock()
	if m.job == nil {
		m.mu.Unlock()
		return errors.New("没有可重试的更新任务")
	}
	if m.job.Stage != StageRestarting && !(m.job.Stage == StageFailed && m.job.RestartFailed) {
		m.mu.Unlock()
		return errors.New("当前更新任务没有可重试的重启")
	}
	if m.opt.RequestRestart == nil {
		m.mu.Unlock()
		return errors.New("重启编排未配置")
	}
	id := m.job.ID
	m.job.RestartFailed = false
	m.job.Error = ""
	m.job.FailedStage = ""
	m.job.Stage = StageRestarting
	m.job.Message = "正在重试启动新版本…"
	m.job.UpdatedAt = m.opt.Now()
	m.mu.Unlock()
	m.requestRestart(id)
	return nil
}

// MarkRestartFailed 在当前进程内记录重启编排失败；只有成功安装后的重启阶段可标记。
func (m *Manager) MarkRestartFailed(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil || m.job.Stage != StageRestarting || m.job.launchPath == "" {
		return
	}
	m.job.RestartFailed = true
	m.job.FailedStage = StageRestarting
	m.job.Stage = StageFailed
	m.job.Error = "重启编排失败：" + err.Error()
	m.job.Message = "新版本已安装，但启动失败；可重试重启或手动运行程序"
	m.job.Cancelable = false
	m.job.UpdatedAt = m.opt.Now()
	m.persistRecoveryLocked(m.job)
}

// LoadRecovery 在进程启动时恢复上一次更新任务；已到达目标版本的请求视为完成。
func (m *Manager) LoadRecovery() {
	if m.opt.DB == nil {
		return
	}
	var row store.UpdateRecovery
	if err := m.opt.DB.Order("updated_at DESC").First(&row).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			m.opt.Logger.Warn("load self-update recovery failed", slog.Any("error", err))
		}
		return
	}
	now := m.opt.Now()
	stage := row.Stage
	if stage == "" {
		stage = StageRestarting
	}
	message := "更新已完成，等待新版本接管"
	if stage == StageFailed {
		message = "上次更新未完成重启，可重试重启或手动运行程序"
	}
	job := &Job{
		ID:                 row.ID,
		Stage:              stage,
		Progress:           95,
		TargetVersion:      row.TargetVersion,
		Error:              row.Error,
		FailedStage:        StageRestarting,
		RestartRequestedAt: &row.RestartRequestedAt,
		RestartFailed:      stage == StageFailed,
		Message:            message,
		StartedAt:          row.UpdatedAt,
		UpdatedAt:          now,
		launchPath:         row.LaunchPath,
		launchDir:          row.LaunchDir,
	}
	if row.LaunchArgs != "" {
		_ = json.Unmarshal([]byte(row.LaunchArgs), &job.launchArgs)
	}
	if m.job == nil {
		m.mu.Lock()
		m.job = job
		if job.launchPath != "" {
			spec := LaunchSpec{Path: job.launchPath, Args: append([]string(nil), job.launchArgs...), Dir: job.launchDir}
			m.pending = &spec
		}
		m.mu.Unlock()
	}
}

func (m *Manager) persistRecoveryLocked(job *Job) {
	if m.opt.DB == nil || job == nil || job.launchPath == "" {
		return
	}
	args, _ := json.Marshal(job.launchArgs)
	requested := m.opt.Now().UTC()
	if job.RestartRequestedAt != nil {
		requested = job.RestartRequestedAt.UTC()
	}
	row := store.UpdateRecovery{
		ID:                 job.ID,
		TargetVersion:      job.TargetVersion,
		Stage:              job.Stage,
		Error:              job.Error,
		RestartRequestedAt: requested,
		LaunchPath:         job.launchPath,
		LaunchDir:          job.launchDir,
		LaunchArgs:         string(args),
		UpdatedAt:          m.opt.Now().UTC(),
	}
	if err := m.opt.DB.Save(&row).Error; err != nil {
		m.opt.Logger.Warn("persist self-update recovery failed", slog.Any("error", err))
	}
}

// MarkRecoveryConsumed 在目标版本确认启动后清理恢复记录。
func (m *Manager) MarkRecoveryConsumed() {
	if m.opt.DB == nil {
		return
	}
	m.mu.Lock()
	id := ""
	if m.job != nil {
		id = m.job.ID
	}
	m.mu.Unlock()
	if id != "" {
		if err := m.opt.DB.Delete(&store.UpdateRecovery{}, "id = ?", id).Error; err != nil {
			m.opt.Logger.Warn("delete self-update recovery failed", slog.Any("error", err))
		}
	}
}

func (m *Manager) setStage(id, stage string, progress int, message string) {
	m.setStageWithSource(id, stage, progress, "", message)
}

func (m *Manager) setStageWithSource(id, stage string, progress int, source, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil || m.job.ID != id || m.job.Stage == StageFailed {
		return
	}
	m.job.Stage = stage
	m.job.Progress = progress
	m.job.Message = message
	if source != "" {
		m.job.Source = source
	}
	m.job.UpdatedAt = m.opt.Now()
	if m.job.Stage != StageDownloading && m.job.Stage != StageVerifying {
		m.job.Cancelable = false
	}
}

func (m *Manager) fail(id, message string) {
	m.mu.Lock()
	if m.job == nil || m.job.ID != id {
		m.mu.Unlock()
		return
	}
	m.job.FailedStage = m.job.Stage
	m.job.Stage = StageFailed
	m.job.Error = message
	m.job.Message = "更新已中止，当前版本仍可继续使用"
	m.job.Cancelable = false
	m.job.UpdatedAt = m.opt.Now()
	m.mu.Unlock()
	m.opt.Logger.Warn("self-update failed", slog.String("error", message))
	if m.opt.OnFailure != nil {
		m.opt.OnFailure(message)
	}
}

// Cancel 中止尚未进入安装器阶段的更新任务。
func (m *Manager) Cancel() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil || (m.job.Stage != StageDownloading && m.job.Stage != StageVerifying) {
		return errors.New("当前更新阶段不可取消")
	}
	if m.cancel == nil {
		return errors.New("更新任务缺少取消句柄")
	}
	m.cancel()
	return nil
}

func (m *Manager) clearCancel() {
	m.mu.Lock()
	m.cancel = nil
	m.mu.Unlock()
}

// Snapshot 返回当前任务副本；无任务时返回 nil。
func (m *Manager) Snapshot() *Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil {
		return nil
	}
	out := m.job.clone()
	return &out
}

// PendingLaunch 返回替换成功后的新进程启动参数。
func (m *Manager) PendingLaunch() (LaunchSpec, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending == nil {
		return LaunchSpec{}, false
	}
	spec := *m.pending
	spec.Args = append([]string(nil), m.pending.Args...)
	return spec, true
}

func (m *Manager) devVersion() bool {
	return update.IsDevelopmentVersion(m.opt.CurrentVersion)
}

// CurrentVersion 返回当前进程版本，供重启后的进度轮询确认目标版本是否已生效。
func (m *Manager) CurrentVersion() string { return m.opt.CurrentVersion }

// Executable 返回当前可执行文件路径（启动清理备份用）。
func (m *Manager) Executable() string { return m.opt.Executable }
