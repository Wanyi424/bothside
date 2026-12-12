package install

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// hiddenDetached 让子进程不显示命令行窗口，并且在 bothside 退出后继续运行。
func hiddenDetached() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP,
	}
}
