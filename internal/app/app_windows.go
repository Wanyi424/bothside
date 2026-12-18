// Package app 把 bothside 的各个部分组装起来。
// 启动流程见 docs/design.md 第 16.1 节，退出方式见第 16.2 节。
package app

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"bothside/internal/config"
	"bothside/internal/health"
	"bothside/internal/i18n"
	"bothside/internal/install"
	"bothside/internal/mutagen"
	"bothside/internal/ops"
	"bothside/internal/remote"
	"bothside/internal/server"
	"bothside/internal/shares"
	"bothside/internal/tailscale"
	"bothside/internal/tray"
	"bothside/internal/winsys"
	"bothside/internal/wizard"
)

// Options 是启动 bothside 的参数。
type Options struct {
	// Background 为 true 表示开机自启：启动后不打开浏览器。
	Background bool
	Version    string
	// Static 是编译好的页面文件。
	Static fs.FS
}

const maxLogBytes = 5 << 20

// Run 启动 bothside，一直运行到用户从托盘菜单退出。
func Run(opts Options) error {
	lang := i18n.System()
	startupTitle := lang.T("bothside 无法启动", "Could not start bothside")
	configFile, logFile, err := filePaths(lang)
	if err != nil {
		_ = winsys.Alert(startupTitle, err.Error())
		return err
	}
	logger, closeLog, err := openLog(logFile, lang)
	if err != nil {
		_ = winsys.Alert(startupTitle, err.Error())
		return err
	}
	defer closeLog()

	store, firstRun, err := config.OpenWithLang(configFile, lang)
	if err != nil {
		logger.Error("读取配置文件失败", "错误", err)
		alert(logger, startupTitle, err.Error())
		return err
	}
	port := store.Get().Panel.Port
	panelURL := fmt.Sprintf("http://127.0.0.1:%d/", port)

	release, alreadyRunning, err := winsys.AcquireSingleInstance(install.InstanceName)
	if err != nil {
		logger.Error("检查是否重复运行失败", "错误", err)
		return err
	}
	if alreadyRunning {
		// 已有 bothside 在运行：手动启动时只打开控制面板；开机自启时什么都不做。
		logger.Info("bothside 已在运行", "开机自启", opts.Background)
		if !opts.Background {
			openPanel(panelURL, logger)
		}
		return nil
	}
	defer release()
	logger.Info("bothside 启动", "版本", opts.Version, "配置文件", store.Path(), "第一次使用", firstRun)

	sshClient, err := remote.FindSSH()
	if err != nil {
		logger.Error("找不到 ssh 程序，SSH 相关功能不可用", "错误", err)
	}
	mut := startMutagen(logger, sshClient)
	srv := buildServer(opts, store, mut, sshClient, configFile, logFile, logger)
	if err := srv.StartLocal(); err != nil {
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		logger.Error("无法开启控制面板", "地址", addr, "错误", err)
		alert(logger, startupTitle, portErrorMessage(addr, port, err, configFile, logFile, lang))
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.RunRemote(ctx)

	tray.Run(tray.Options{
		Language: store.Get().TrayLanguage,
		SaveLanguage: func(next i18n.Lang) error {
			return store.UpdateWithLang(tray.Language(), func(c *config.Config) { c.TrayLanguage = next })
		},
		KeepRunning: func() bool { return !store.Get().StopOnExit },
		OnReady: func() {
			go monitor(ctx, srv.SessionReader(), store, logger)
			if !opts.Background {
				openPanel(panelURL, logger)
			}
		},
		OnOpen: func() { openPanel(panelURL, logger) },
		OnQuit: func() {
			cancel()
			shutdownCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
			srv.Shutdown(shutdownCtx)
			done()
			if store.Get().StopOnExit {
				stopMutagen(mut, logger)
			}
			logger.Info("bothside 已退出")
		},
	})
	return nil
}

// filePaths 返回配置文件和日志文件的位置，见 docs/design.md 第 14 节。
func filePaths(lang i18n.Lang) (configFile, logFile string, err error) {
	roaming, err := os.UserConfigDir() // %APPDATA%
	if err != nil {
		return "", "", fmt.Errorf(lang.T("找不到用户配置文件夹：%w", "Could not locate your configuration folder: %w"), err)
	}
	local, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		return "", "", fmt.Errorf(lang.T("找不到用户本地数据文件夹：%w", "Could not locate your local app data folder: %w"), err)
	}
	return filepath.Join(roaming, "bothside", "config.yaml"),
		filepath.Join(local, "bothside", "logs", "bothside.log"), nil
}

// openLog 打开日志文件。超过 5MB 时，把旧日志改名为 bothside.log.1，只保留这一份旧日志。
func openLog(path string, lang i18n.Lang) (*slog.Logger, func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, nil, fmt.Errorf(lang.T("创建日志文件夹失败：%w", "Could not create the log folder: %w"), err)
	}
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogBytes {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf(lang.T("打开日志文件失败：%w", "Could not open the log file: %w"), err)
	}
	// 用到的第三方库（比如托盘）会用标准 log 输出，一并写进日志文件。
	log.SetOutput(f)
	return slog.New(slog.NewTextHandler(f, nil)), func() { _ = f.Close() }, nil
}

// alert 弹出错误提示框；弹窗本身失败时记进日志。
func alert(logger *slog.Logger, title, text string) {
	if err := winsys.Alert(title, text); err != nil {
		logger.Error("无法弹出提示框", "错误", err)
	}
}

func openPanel(url string, logger *slog.Logger) {
	if err := winsys.OpenURL(url); err != nil {
		logger.Error("打开浏览器失败", "网址", url, "错误", err)
	}
}

// startMutagen 启动 Mutagen 的后台同步服务。失败时只记录日志，控制面板照常开启，
// 以便在总览页上看到问题并处理。
func startMutagen(logger *slog.Logger, sshClient *remote.SSH) *mutagen.Client {
	mut, err := mutagen.Locate()
	if err != nil {
		logger.Error("找不到内置的 Mutagen，同步功能不可用", "错误", err)
		return nil
	}
	if sshClient != nil {
		// 让 Mutagen 使用和 bothside 相同的 ssh 程序（值是 ssh 所在的文件夹），
		// 两者共用同一套 SSH 配置（见 docs/design.md 第 16.6 节）。
		mut.Env = []string{"MUTAGEN_SSH_PATH=" + filepath.Dir(sshClient.Path())}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := mut.DaemonStart(ctx); err != nil {
		logger.Error("启动 Mutagen 同步服务失败", "错误", err)
	} else {
		logger.Info("Mutagen 同步服务已就绪", "程序", mut.Path())
	}
	return mut
}

func stopMutagen(mut *mutagen.Client, logger *slog.Logger) {
	if mut == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := mut.DaemonStop(ctx); err != nil {
		logger.Error("停止 Mutagen 同步服务失败", "错误", err)
		return
	}
	logger.Info("已停止 Mutagen 同步服务")
}

// buildServer 组装网页服务和它用到的各个组件。找不到 Mutagen 或 ssh 时，相关组件保持 nil，
// 页面上会显示说明（注意不能把值为 nil 的指针赋给接口，否则接口本身不为 nil）。
func buildServer(opts Options, store *config.Store, mut *mutagen.Client, sshClient *remote.SSH,
	configFile, logFile string, logger *slog.Logger) *server.Server {
	exe, _ := os.Executable()
	hostname, _ := os.Hostname()
	sys := windowsSystem{}

	so := server.Options{
		Quit:        tray.RequestQuit,
		Store:       store,
		Static:      opts.Static,
		Version:     opts.Version,
		Hostname:    hostname,
		TailscaleIP: tailscale.LocalIPv4,
		OpenLogin:   winsys.OpenURL,
		Logger:      logger,
		System:      sys,
		ConfigFile:  configFile,
		LogDir:      filepath.Dir(logFile),
	}
	deps := health.Deps{Store: store, Tailscale: tailscale.ReadStatus}
	wz := &wizard.Wizard{Store: store, Tailscale: tailscale.ReadStatus, System: sys, Port: store.Get().Panel.Port, Exe: exe}
	var sharesSvc *shares.Service
	if mut != nil {
		so.Sessions, so.Daemon = mut, mut
		wz.Daemon = mut
		sharesSvc = &shares.Service{Store: store, Mutagen: mut, Folders: remote.Files{SSH: sshClient}}
		so.Shares = sharesSvc
	}
	if sshClient != nil {
		so.Files.SSH, deps.SSH, wz.SSH = sshClient, sshClient, sshClient
	}
	so.Health = func(ctx context.Context, lister server.SessionLister, report health.Progress) health.Overview {
		d := deps
		d.Mutagen = lister
		return health.Check(ctx, d, report)
	}
	so.Ops = ops.NewManager(logger)
	so.Wizard = wz

	srv := server.New(so)
	if sharesSvc != nil {
		sharesSvc.OnChange = srv.InvalidateSessions
	}
	return srv
}
