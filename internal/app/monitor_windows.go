package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"bothside/internal/config"
	"bothside/internal/mutagen"
	"bothside/internal/remote"
	"bothside/internal/server"
	"bothside/internal/sessions"
	"bothside/internal/tray"
	"bothside/internal/winsys"
)

// folders 让共享目录模块检查两边的文件夹。
type folders struct{ ssh *remote.SSH }

func (folders) LocalFolderState(dir string) (bool, bool, error) { return remote.LocalFolderState(dir) }

func (f folders) MacFolderState(ctx context.Context, host, dir string) (bool, bool, error) {
	if f.ssh == nil {
		return false, false, errors.New("找不到 ssh 程序，无法检查 Mac 上的文件夹")
	}
	return f.ssh.MacFolderState(ctx, host, dir)
}

type conflictKey struct{ session, path string }

// monitor 每 10 秒检查一次同步状态，更新托盘图标；发现新的冲突时弹出一次系统通知（见 docs/design.md 第 19 节）。
func monitor(ctx context.Context, mut server.SessionLister, store *config.Store, logger *slog.Logger) {
	if mut == nil {
		tray.SetStatus(tray.Stopped, "找不到内置的 Mutagen")
		return
	}
	notified := map[conflictKey]bool{}
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		updateTray(ctx, mut, store, notified, logger)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func updateTray(ctx context.Context, mut server.SessionLister, store *config.Store, notified map[conflictKey]bool, logger *slog.Logger) {
	list, err := mut.List(ctx)
	switch {
	case ctx.Err() != nil:
		return
	case errors.Is(err, mutagen.ErrDaemonNotRunning):
		tray.SetStatus(tray.Stopped, "同步服务没有运行")
		return
	case err != nil:
		tray.SetStatus(tray.Stopped, "无法读取同步状态")
		return
	}

	views := sessions.Views(list, store.Get())
	summary := sessions.Summarize(views)
	level := tray.Warning
	switch summary.State {
	case "synced", "syncing":
		level = tray.Normal
	case "paused", "empty":
		level = tray.Idle
	case "halted":
		level = tray.Stopped
	}
	tray.SetStatus(level, summary.Text)
	if body := conflictNotice(views, notified); body != "" {
		go func() {
			nctx, done := context.WithTimeout(context.Background(), 20*time.Second)
			defer done()
			if err := winsys.Notify(nctx, "bothside：发现新的冲突", body); err != nil {
				logger.Warn("弹出系统通知失败", "错误", err)
			}
		}()
	}
}

// 所有新冲突都计数并标记为已提醒，只拼接通知中展示的前三条。
func conflictNotice(views []sessions.View, notified map[conflictKey]bool) string {
	var first [3]string
	count := 0
	for _, v := range views {
		for _, c := range v.Conflicts {
			key := conflictKey{v.ID, c.Path}
			if notified[key] {
				continue
			}
			notified[key] = true
			if count < len(first) {
				first[count] = fmt.Sprintf("%s：%s", v.Name, c.Path)
			}
			count++
		}
	}
	body := strings.Join(first[:min(count, len(first))], "\n")
	if count > len(first) {
		body += fmt.Sprintf("\n……共 %d 个", count)
	}
	return body
}
