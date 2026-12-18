// Package winsys 封装 bothside 用到的 Windows 系统功能：防止重复运行、打开网址、弹窗。
package winsys

import (
	"errors"

	"golang.org/x/sys/windows"
)

// AcquireSingleInstance 确保同一时间只有一个 bothside 在运行。
// 已经有 bothside 在运行时，alreadyRunning 为 true。
// 返回的 release 在程序退出前调用；进程结束时系统也会自动释放。
func AcquireSingleInstance(name string) (release func(), alreadyRunning bool, err error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, false, err
	}
	h, err := windows.CreateMutex(nil, false, p)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		_ = windows.CloseHandle(h)
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	return func() { _ = windows.CloseHandle(h) }, false, nil
}

// OpenURL 用系统默认浏览器打开网址。
func OpenURL(url string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}

// idYes 是弹窗中用户点了"是"时的返回值（Windows 的 IDYES）。
const idYes = 6

// Confirm 弹出"是/否"确认框，用户点"是"时返回 true。
func Confirm(title, text string) bool {
	ret, _ := messageBox(title, text, windows.MB_YESNO|windows.MB_ICONQUESTION)
	return ret == idYes
}

// Inform 用于正常完成的提示。
func Inform(title, text string) error {
	_, err := messageBox(title, text, windows.MB_OK|windows.MB_ICONINFORMATION)
	return err
}

// Alert 弹出错误提示框，等用户关闭后返回。弹窗失败时返回错误。
func Alert(title, text string) error {
	_, err := messageBox(title, text, windows.MB_OK|windows.MB_ICONERROR)
	return err
}

func messageBox(title, text string, style uint32) (int32, error) {
	t, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return 0, err
	}
	m, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return 0, err
	}
	return windows.MessageBox(0, m, t, style|windows.MB_TOPMOST|windows.MB_SETFOREGROUND)
}
