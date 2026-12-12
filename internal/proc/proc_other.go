//go:build !windows

package proc

import "os/exec"

// 其他系统没有"闪出命令行窗口"的问题，什么都不用做。
func hideWindow(*exec.Cmd) {}

// decodeOutput 只在 Windows 上需要（按系统代码页输出的中文）。
func decodeOutput(b []byte) string { return string(b) }
