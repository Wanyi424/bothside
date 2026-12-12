package app

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
)

// Windows 网络错误码。
const (
	wsaeacces     syscall.Errno = 10013 // 系统禁止使用这个地址或端口
	wsaeaddrinuse syscall.Errno = 10048 // 地址或端口已被占用
)

// portErrorMessage 生成控制面板端口无法使用时的提示内容。
// bothside 不会自动更换端口（见 docs/design.md 第 16.1 节），所以要把完整的错误、原因、
// 排查方法和修改端口的方法都告诉用户。
func portErrorMessage(addr string, port int, err error, configFile, logFile string) string {
	detail := err.Error()
	reason := "原因不明，请根据上面的错误信息排查。"

	var errno syscall.Errno
	if errors.As(err, &errno) {
		detail += fmt.Sprintf("（Windows 错误码 %d）", int(errno))
		switch errno {
		case wsaeaddrinuse:
			reason = "这个端口已被占用。可能是其他程序正在使用它；也可能是系统或其他软件（如虚拟化、VPN、安全软件）" +
				"占用了包含它的一段端口，这种情况下用 netstat 也看不到占用者。"
		case wsaeacces:
			reason = "系统禁止使用这个端口。通常是因为它落在系统保留的端口范围内（例如 Hyper-V、WSL 或 Docker 保留的端口），" +
				"也可能是被安全软件拦截了。"
		}
	}

	example := port + 1
	if example > 65535 {
		example = port - 1
	}

	var b strings.Builder
	fmt.Fprintf(&b, "无法在 %s 上开启控制面板，bothside 没有启动。\n\n", addr)
	fmt.Fprintf(&b, "【错误信息】\n%s\n\n", detail)
	fmt.Fprintf(&b, "【原因】\n%s\n\n", reason)
	fmt.Fprintf(&b, "【排查方法】在 PowerShell 中执行：\n")
	fmt.Fprintf(&b, "· 查看谁在使用这个端口：\n  netstat -ano | findstr :%d\n", port)
	fmt.Fprintf(&b, "· 查看系统保留的端口范围：\n  netsh interface ipv4 show excludedportrange protocol=tcp\n\n")
	fmt.Fprintf(&b, "【修改端口】\n用记事本打开配置文件：\n%s\n", configFile)
	fmt.Fprintf(&b, "把 panel 下面的 port 改成其他端口（例如 %d），保存后重新启动 bothside。\n", example)
	fmt.Fprintf(&b, "如果这个文件还不存在，就新建它，写入下面两行：\npanel:\n  port: %d\n", example)
	fmt.Fprintf(&b, "注意：修改端口后，从 Mac 访问控制面板的地址也会跟着改变。\n\n")
	fmt.Fprintf(&b, "【日志文件】\n%s\n\n", logFile)
	fmt.Fprintf(&b, "提示：按 Ctrl+C 可以复制这个窗口里的全部文字。")
	return b.String()
}
