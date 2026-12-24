package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"evergate/internal/browser"
	"evergate/internal/desktop"
	"evergate/internal/selfupdate"
)

// stopSignals 汇总 OS 信号之外的三类停止来源：自更新重启、托盘重启、托盘退出。
type stopSignals struct {
	update  <-chan struct{}
	restart <-chan struct{}
	exit    <-chan struct{}

	requestUpdate  func()
	requestRestart func()
	requestExit    func()
}

func newStopSignals() *stopSignals {
	updateCh, restartCh, exitCh := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var updateOnce, restartOnce, exitOnce sync.Once
	return &stopSignals{
		update:  updateCh,
		restart: restartCh,
		exit:    exitCh,
		requestUpdate: func() {
			updateOnce.Do(func() { close(updateCh) })
		},
		requestRestart: func() {
			restartOnce.Do(func() { close(restartCh) })
		},
		requestExit: func() {
			exitOnce.Do(func() { close(exitCh) })
		},
	}
}

// serve 启动监听与托盘，等待任一停止来源后优雅排空，并按需拉起新进程。
func serve(b *bootstrapped, rt *runtime) error {
	logger := rt.logger
	cfg := rt.cfg
	errCh := make(chan error, 1)
	go func() {
		if err := rt.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	logger.Info("evergate started",
		slog.String("version", version),
		slog.String("addr", rt.server.Addr),
		slog.String("base_path", cfg.Server.BasePath),
		slog.String("config", rt.paths.ConfigPath),
		slog.String("config_source", rt.paths.Source),
		slog.String("data_dir", rt.paths.DataDir),
		slog.String("db", rt.sqlitePath),
		slog.Bool("autostart", b.autostart),
	)
	adminURL := browser.AdminURL(cfg.Server.Port, cfg.Server.BasePath)
	openAdmin := func() {
		if err := browser.WaitUntilReady(adminURL, browser.OpenOrFocus, 100*time.Millisecond); err != nil {
			logger.Warn("open admin UI failed", slog.Any("error", err), slog.String("url", adminURL))
		}
	}
	if shouldOpenBrowser(cfg.Server, b.autostart) {
		go openAdmin()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	type runtimeStop struct {
		reason string
		err    error
	}
	runtimeStopped := make(chan runtimeStop, 1)
	go func() {
		select {
		case err := <-errCh:
			desktop.StopTray()
			runtimeStopped <- runtimeStop{reason: "http server error", err: err}
		case <-ctx.Done():
			desktop.StopTray()
			runtimeStopped <- runtimeStop{reason: "shutdown signal"}
		}
	}()

	stopTray, err := desktop.StartTray(desktop.TrayActions{
		OpenAdmin: openAdmin,
		OpenData: func() {
			if err := desktop.OpenDirectory(rt.paths.DataDir); err != nil {
				logger.Warn("open data directory failed",
					slog.Any("error", err), slog.String("path", rt.paths.DataDir))
			}
		},
		OpenConfig: func() {
			if err := desktop.RevealPath(rt.paths.ConfigPath); err != nil {
				logger.Warn("reveal config file failed",
					slog.Any("error", err), slog.String("path", rt.paths.ConfigPath))
			}
		},
		Restart: rt.signals.requestRestart,
		Exit:    rt.signals.requestExit,
	})
	if err != nil {
		return fmt.Errorf("start system tray: %w", err)
	}
	defer stopTray()

	// Windows 下以 Ctrl+C（SIGINT）为主，SIGTERM 兜底；最长 30s 排空（任务书 4.9）。
	manualRestartRequested := false
	select {
	case stopped := <-runtimeStopped:
		if stopped.err != nil {
			return fmt.Errorf("%s: %w", stopped.reason, stopped.err)
		}
		logger.Info("shutdown signal received, draining requests (max 30s)")
	case <-rt.signals.update:
		logger.Info("self-update restart requested, draining requests (max 30s)")
	case <-rt.signals.restart:
		manualRestartRequested = true
		logger.Info("tray restart requested, draining requests (max 30s)")
	case <-rt.signals.exit:
		logger.Info("tray exit requested, draining requests (max 30s)")
	}
	shutdownServer(rt.server, 30*time.Second, logger)
	b.releaseInstance()
	workingDir, _ := os.Getwd()
	current := selfupdate.LaunchSpec{Path: rt.updater.Executable(), Args: append([]string(nil), os.Args[1:]...), Dir: workingDir}
	if spec, ok := rt.updater.PendingLaunch(); ok {
		if err := launchOrRelaunch(logger, "new version", spec, current); err != nil {
			rt.updater.MarkRestartFailed(err)
		}
	} else if manualRestartRequested {
		_ = launchOrRelaunch(logger, "tray restart", current, current)
	}
	logger.Info("evergate stopped")
	return nil
}

// launchOrRelaunch 拉起目标进程；失败时先重新拉起当前版本再弹窗说明；
// 应用此时已排空退出，不兜底会让用户面对「应用消失、没有安装器、没有提示」。
func launchOrRelaunch(logger *slog.Logger, what string, target, fallback selfupdate.LaunchSpec) error {
	if err := selfupdate.Spawn(target); err != nil {
		logger.Error("launch failed, relaunching current version", slog.String("what", what), slog.Any("error", err), slog.String("path", target.Path))
		if fbErr := selfupdate.Spawn(fallback); fbErr != nil {
			logger.Error("relaunch current version failed", slog.Any("error", fbErr), slog.String("path", fallback.Path))
		} else {
			logger.Info("current version relaunched", slog.String("path", fallback.Path))
		}
		desktop.ShowError("EverGate 重启失败", fmt.Sprintf("%s 启动失败：%v\n\n目标：%s\n\n已尝试重新启动当前版本；若仍未启动，请手动运行上面的文件。", what, err, target.Path))
		return err
	}
	logger.Info(what+" launched", slog.String("path", target.Path))
	return nil
}

// shutdownServer 优雅排空在途请求；超过 timeout 后强制关闭残留连接（长连接客户端可能永不返回），
// 停机超时属于可预期情况，只记录告警，不再作为启动失败返回。
func shutdownServer(srv *http.Server, timeout time.Duration, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Warn("graceful shutdown timed out, closing remaining connections", slog.Any("error", err))
		_ = srv.Close()
	}
}
