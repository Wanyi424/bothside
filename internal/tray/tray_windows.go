// Package tray 负责托盘图标和右键菜单，见 docs/design.md 第 19 节。
package tray

import (
	"sync"

	"fyne.io/systray"

	"bothside/internal/icon"
	"bothside/internal/winsys"
)

// Level 是托盘图标的状态。
type Level int

const (
	// Normal：一切正常。
	Normal Level = iota
	// Warning：有冲突或出错。
	Warning
	// Stopped：服务异常或保护性停止。
	Stopped
	// Idle：暂停、无共享或等待首次检查。
	Idle
)

// Options 是托盘需要的回调。
type Options struct {
	// OnReady 在托盘图标出现后调用。
	OnReady func()
	// OnOpen 在用户要打开控制面板时调用（左键单击图标，或点菜单）。
	OnOpen func()
	// OnQuit 在用户确认退出后调用，返回后托盘随即退出。
	OnQuit func()
}

const quitMessage = `退出 bothside 会停止全部同步，包括手动创建的同步会话。

同步会话和两边的文件都不会受影响。下次启动 bothside（包括开机自启）时，会自动恢复同步。

Windows 的 SSH 服务不会停止，Mac 仍然可以登录这台电脑。

确定要退出吗？`

var (
	mu         sync.Mutex
	statusItem *systray.MenuItem
	current    = struct {
		level Level
		text  string
	}{Idle, "正在检查同步状态"}
)

// Run 显示托盘图标，一直运行到用户从菜单退出为止。必须在主 goroutine 中调用。
func Run(opts Options) {
	systray.Run(func() { onReady(opts) }, nil)
}

// SetStatus 更新托盘图标的颜色、鼠标悬停提示和菜单里的状态摘要。可以在任何 goroutine 中调用。
func SetStatus(level Level, text string) {
	mu.Lock()
	defer mu.Unlock()
	current.level, current.text = level, text
	if statusItem != nil {
		apply()
	}
}

// apply 把 current 显示到托盘上，调用前要持有 mu。
func apply() {
	colors := map[Level][]byte{
		Normal:  icon.ICO(icon.Normal),
		Warning: icon.ICO(icon.Warning),
		Stopped: icon.ICO(icon.Stopped),
		Idle:    icon.ICO(icon.Idle),
	}
	systray.SetIcon(colors[current.level])
	systray.SetTooltip("bothside：" + current.text)
	statusItem.SetTitle(current.text)
}

func onReady(opts Options) {
	systray.SetOnTapped(opts.OnOpen)

	open := systray.AddMenuItem("打开控制面板", "")
	status := systray.AddMenuItem("", "")
	status.Disable()
	systray.AddSeparator()
	quit := systray.AddMenuItem("退出 bothside", "")

	mu.Lock()
	statusItem = status
	apply()
	mu.Unlock()

	go func() {
		for {
			select {
			case <-open.ClickedCh:
				opts.OnOpen()
			case <-quit.ClickedCh:
				if winsys.Confirm("退出 bothside", quitMessage) {
					opts.OnQuit()
					systray.Quit()
					return
				}
			}
		}
	}()

	if opts.OnReady != nil {
		opts.OnReady()
	}
}
