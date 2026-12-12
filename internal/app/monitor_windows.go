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

// monitor 每 10 秒检查一次同步状态，更新托盘图标；发现新的冲突时弹出一次系统通知（见 docs/design.md 第 19 节）。
func monitor(ctx context.Context, mut *mutagen.Client, store *config.Store, logger *slog.Logger) {
	if mut == nil {
		tray.SetStatus(tray.Stopped, "找不到内置的 Mutagen")
		return
	}
	notified := map[string]bool{}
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

func updateTray(ctx context.Context, mut *mutagen.Client, store *config.Store, notified map[string]bool, logger *slog.Logger) {
	listCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	list, err := mut.List(listCtx)
	switch {
	case ctx.Err() != nil:
		return
	case errors.Is(err, mutagen.ErrDaemonNotRunning):
		tray.SetStatus(tray.Stopped, "同步服务没有运行")
		return
	case err != nil:
		tray.SetStatus(tray.Warning, "无法读取同步状态")
		return
	}

	views := sessions.Views(list, store.Get())
	conflicts, problems, halted := 0, 0, 0
	var fresh []string
	for _, v := range views {
		conflicts += len(v.Conflicts) + int(v.ExcludedConflicts)
		problems += len(v.Problems) + int(v.ExcludedProblems)
		if v.State == "halted" {
			halted++
		}
		for _, c := range v.Conflicts {
			key := v.ID + "\x00" + c.Path
			if !notified[key] {
				notified[key] = true
				fresh = append(fresh, fmt.Sprintf("%s：%s", v.Name, c.Path))
			}
		}
	}

	if conflicts+problems+halted == 0 {
		tray.SetStatus(tray.Normal, fmt.Sprintf("全部正常（%d 个共享目录）", len(views)))
	} else {
		var parts []string
		if conflicts > 0 {
			parts = append(parts, fmt.Sprintf("有冲突 %d 个", conflicts))
		}
		if problems > 0 {
			parts = append(parts, fmt.Sprintf("出错 %d 个", problems))
		}
		if halted > 0 {
			parts = append(parts, fmt.Sprintf("已停止 %d 个", halted))
		}
		tray.SetStatus(tray.Warning, strings.Join(parts, "，"))
	}

	if len(fresh) > 0 {
		body := strings.Join(fresh[:min(3, len(fresh))], "\n")
		if len(fresh) > 3 {
			body += fmt.Sprintf("\n……共 %d 个", len(fresh))
		}
		go func() {
			nctx, done := context.WithTimeout(context.Background(), 20*time.Second)
			defer done()
			if err := winsys.Notify(nctx, "bothside：发现新的冲突", body); err != nil {
				logger.Warn("弹出系统通知失败", "错误", err)
			}
		}()
	}
}
