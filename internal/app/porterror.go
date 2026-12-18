package app

import (
	"errors"
	"fmt"
	"strings"
	"syscall"

	"bothside/internal/i18n"
)

// Windows 网络错误码。
const (
	wsaeacces     syscall.Errno = 10013 // 系统禁止使用这个地址或端口
	wsaeaddrinuse syscall.Errno = 10048 // 地址或端口已被占用
)

// portErrorMessage 生成控制面板端口无法使用时的提示内容。
// bothside 不会自动更换端口（见 docs/design.md 第 16.1 节），所以要把完整的错误、原因、
// 排查方法和修改端口的方法都告诉用户。
func portErrorMessage(addr string, port int, err error, configFile, logFile string, lang i18n.Lang) string {
	detail := err.Error()
	reason := lang.T("原因不明，请根据上面的错误信息排查。", "The cause is unknown. Check the error above for details.")

	var errno syscall.Errno
	if errors.As(err, &errno) {
		detail += lang.F("（Windows 错误码 %d）", " (Windows error %d)", int(errno))
		switch errno {
		case wsaeaddrinuse:
			reason = lang.T(
				"这个端口已被占用。可能有其他程序正在使用它，或者系统保留了包含它的一段端口，后一种情况用 netstat 也看不到占用者。",
				"This port is in use. Another program may be using it, or Windows may have reserved a range of ports that includes it. Reserved ports may not appear in netstat.")
		case wsaeacces:
			reason = lang.T(
				"系统禁止使用这个端口。它可能在系统保留的端口范围内（如 Hyper-V、WSL 或 Docker 保留的端口），也可能被安全软件拦截。",
				"Windows denied access to this port. Hyper-V, WSL, or Docker may have reserved it. Security software may also be blocking access.")
		}
	}

	example := port + 1
	if example > 65535 {
		example = port - 1
	}

	var b strings.Builder
	fmt.Fprintf(&b, lang.T("无法在 %s 上开启控制面板，bothside 没有启动。\n\n", "bothside could not start the dashboard at %s.\n\n"), addr)
	fmt.Fprintf(&b, lang.T("【错误信息】\n%s\n\n【原因】\n%s\n\n", "Error\n%s\n\nPossible cause\n%s\n\n"), detail, reason)
	b.WriteString(lang.T("【排查方法】在 PowerShell 中执行：\n", "Check the port in PowerShell\n"))
	b.WriteString(lang.T("· 查看谁在使用这个端口：\n", "• Find processes using this port\n"))
	fmt.Fprintf(&b, "  netstat -ano | findstr :%d\n", port)
	b.WriteString(lang.T("· 查看系统保留的端口范围：\n", "• List reserved port ranges\n"))
	b.WriteString("  netsh interface ipv4 show excludedportrange protocol=tcp\n\n")
	fmt.Fprintf(&b, lang.T("【修改端口】\n用记事本打开配置文件：\n%s\n", "Change the port\nOpen this file in Notepad:\n%s\n"), configFile)
	fmt.Fprintf(&b, lang.T(
		"把 panel 下面的 port 改成其他端口（例如 %d），保存后重新启动 bothside。\n如果文件还不存在，就新建它，写入下面两行：\n",
		"Under panel, change port to an available port such as %d. Save the file and restart bothside.\nIf the file doesn’t exist, create it with these two lines:\n"), example)
	fmt.Fprintf(&b, "panel:\n  port: %d\n\n", example)
	b.WriteString(lang.T("修改端口后，其他设备访问控制面板的地址也会改变。\n\n", "Update the dashboard URL on other devices to use the new port.\n\n"))
	fmt.Fprintf(&b, lang.T("【日志文件】\n%s\n\n", "Log file\n%s\n\n"), logFile)
	b.WriteString(lang.T("按 Ctrl+C 可以复制这个窗口里的全部文字。", "Press Ctrl+C to copy this message."))
	return b.String()
}
