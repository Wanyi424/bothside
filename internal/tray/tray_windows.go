// Package tray 负责托盘图标和右键菜单，见 docs/design.md 第 19 节。
package tray

import (
	"sync"

	"fyne.io/systray"

	"bothside/internal/i18n"
	"bothside/internal/icon"
	"bothside/internal/winsys"
)

// Level 是托盘图标的状态。
type Level int

const (
	Normal  Level = iota // 一切正常
	Warning              // 有冲突或出错
	Stopped              // 服务异常或保护性停止
	Idle                 // 暂停、无任务或等待首次检查
)

type Options struct {
	OnReady     func()
	OnOpen      func()
	OnQuit      func()
	KeepRunning func() bool

	// 空值表示跟随 Windows。先保存再更新菜单，避免保存失败时显示错误的勾选状态。
	Language     i18n.Lang
	SaveLanguage func(i18n.Lang) error
}

func quitMessage(lang i18n.Lang, keepRunning bool) string {
	if keepRunning {
		return lang.T(
			"确定退出 bothside 吗？\n\nMutagen 会继续在后台同步。",
			"Quit bothside?\n\nMutagen will keep syncing in the background.")
	}
	return lang.T(
		"确定退出 bothside 并停止所有同步吗？\n\n"+
			"所有 Mutagen 会话都会停止同步，包括命令行创建的会话。文件和会话都会保留。下次启动 bothside 时将恢复同步。\n\n"+
			"Windows 的 SSH 服务不会停止。",
		"Quit bothside and stop all syncing?\n\n"+
			"This stops all Mutagen sessions, including those created from the command line. Your files and sessions will be kept. Syncing will resume the next time you start bothside.\n\n"+
			"The Windows SSH service will keep running.")
}

var exitRequested = make(chan struct{}, 1)

// RequestQuit 由本机面板确认退出后调用，和托盘共用退出流程。
func RequestQuit() {
	select {
	case exitRequested <- struct{}{}:
	default:
	}
}

type status struct {
	level  Level
	zh, en string
}

var (
	icons = [...][]byte{
		Normal:  icon.ICO(icon.Normal),
		Warning: icon.ICO(icon.Warning),
		Stopped: icon.ICO(icon.Stopped),
		Idle:    icon.ICO(icon.Idle),
	}
	mu         sync.Mutex
	statusItem *systray.MenuItem
	language   i18n.Lang
	current    = status{Idle, "正在检查同步状态", "Checking sync status…"}
)

// Run 在主 goroutine 显示托盘，直到用户退出。
func Run(opts Options) {
	systray.Run(func() { onReady(opts) }, nil)
}

// Language 让后台通知使用与菜单一致的语言。
func Language() i18n.Lang {
	mu.Lock()
	defer mu.Unlock()
	return language
}

// SetStatus 保留两种语言的摘要，切换时无需重新查询 Mutagen。
func SetStatus(level Level, zh, en string) {
	mu.Lock()
	defer mu.Unlock()
	next := status{level, zh, en}
	if current == next {
		return
	}
	iconChanged := current.level != next.level
	current = next
	if statusItem != nil {
		if iconChanged {
			systray.SetIcon(icons[level])
		}
		renderStatus()
	}
}

// 调用时持有 mu。
func renderStatus() {
	text := language.T(current.zh, current.en)
	systray.SetTooltip(language.T("bothside：", "bothside · ") + text)
	statusItem.SetTitle(text)
}

func onReady(opts Options) {
	systray.SetOnTapped(opts.OnOpen)
	open := systray.AddMenuItem("", "")
	status := systray.AddMenuItem("", "")
	status.Disable()
	systray.AddSeparator()
	menu := systray.AddMenuItem("", "")
	auto := menu.AddSubMenuItemCheckbox("", "", false)
	zh := menu.AddSubMenuItemCheckbox("简体中文", "", false)
	en := menu.AddSubMenuItemCheckbox("English", "", false)
	quit := systray.AddMenuItem("", "")

	choices := map[i18n.Lang]*systray.MenuItem{"": auto, i18n.Zh: zh, i18n.En: en}
	preference := opts.Language
	if choices[preference] == nil {
		preference = ""
	}
	applyLanguage := func() {
		lang := preference
		if lang == "" {
			lang = i18n.System()
		}
		open.SetTitle(lang.T("打开控制面板", "Open dashboard"))
		menu.SetTitle(lang.T("语言", "Language"))
		auto.SetTitle(lang.T("跟随 Windows", "Use Windows display language"))
		quit.SetTitle(lang.T("退出 bothside", "Quit bothside"))
		choices[preference].Check()
		mu.Lock()
		language = lang
		if statusItem == nil {
			statusItem = status
			systray.SetIcon(icons[current.level])
		}
		renderStatus()
		mu.Unlock()
	}
	applyLanguage()

	changeLanguage := func(next i18n.Lang) {
		if next == preference {
			return
		}
		if err := opts.SaveLanguage(next); err != nil {
			_ = winsys.Alert(Language().T("无法保存托盘语言", "Could not save the tray language"), err.Error())
			return
		}
		choices[preference].Uncheck()
		preference = next
		applyLanguage()
	}

	go func() {
		for {
			select {
			case <-open.ClickedCh:
				opts.OnOpen()
			case <-auto.ClickedCh:
				changeLanguage("")
			case <-zh.ClickedCh:
				changeLanguage(i18n.Zh)
			case <-en.ClickedCh:
				changeLanguage(i18n.En)
			case <-quit.ClickedCh:
				lang := Language()
				if !winsys.Confirm(lang.T("退出 bothside", "Quit bothside"), quitMessage(lang, opts.KeepRunning())) {
					continue
				}
				RequestQuit()
			case <-exitRequested:
				opts.OnQuit()
				systray.Quit()
				return
			}
		}
	}()

	if opts.OnReady != nil {
		opts.OnReady()
	}
}
