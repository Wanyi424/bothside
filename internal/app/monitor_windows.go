package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/mutagen"
	"bothside/internal/server"
	"bothside/internal/sessions"
	"bothside/internal/tray"
	"bothside/internal/winsys"
)

type conflictKey struct{ session, path string }

// monitor 每 10 秒检查一次同步状态，更新托盘图标；发现新的冲突时弹出一次系统通知（见 docs/design.md 第 19 节）。
func monitor(ctx context.Context, mut server.SessionLister, store *config.Store, logger *slog.Logger) {
	if mut == nil {
		tray.SetStatus(tray.Stopped, "找不到内置的 Mutagen", "Bundled copy of Mutagen not found")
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
		tray.SetStatus(tray.Stopped, "同步服务未运行", "Sync service stopped")
		return
	case err != nil:
		tray.SetStatus(tray.Stopped, "无法读取同步状态", "Could not check sync status")
		return
	}

	lang := tray.Language()
	views := sessions.ViewsIn(list, store.Get(), lang)
	zh := sessions.SummarizeIn(views, i18n.Zh)
	en := sessions.SummarizeIn(views, i18n.En)
	level := tray.Warning
	switch zh.State {
	case "synced", "syncing":
		level = tray.Normal
	case "paused", "empty":
		level = tray.Idle
	case "halted":
		level = tray.Stopped
	}
	tray.SetStatus(level, zh.Text, en.Text)
	if title, body := conflictNotice(list, notified, lang); body != "" {
		go func() {
			nctx, done := context.WithTimeout(context.Background(), 20*time.Second)
			defer done()
			if err := winsys.Notify(nctx, title, body); err != nil {
				logger.Warn("弹出系统通知失败", "错误", err)
			}
		}()
	}
}

// 所有新冲突都计数并标记为已提醒，只拼接通知中展示的前三条。
// 用 Mutagen 原始路径去重，避免切换语言后把同一个根目录冲突当作新冲突。
func conflictNotice(list []mutagen.Session, notified map[conflictKey]bool, lang i18n.Lang) (title, body string) {
	var first [3]string
	count := 0
	for _, v := range list {
		for _, c := range v.Conflicts {
			key := conflictKey{v.Identifier, c.Root}
			if notified[key] {
				continue
			}
			notified[key] = true
			if count < len(first) {
				name := v.Name
				if name == "" {
					name = lang.T("未命名", "Untitled")
				}
				first[count] = lang.F("%s：%s", "%s · %s", name, sessions.DisplayPath(c.Root, lang))
			}
			count++
		}
	}
	if count == 0 {
		return "", ""
	}
	title = lang.P(int64(count), "bothside · 发现 %d 个新冲突", "bothside · %d new sync conflict", "bothside · %d new sync conflicts")
	return title, strings.Join(first[:min(count, len(first))], "\n")
}
