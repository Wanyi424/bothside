package tailscale

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"
)

// FindCLI 查找 tailscale.exe。Tailscale 可以装在自定义位置，所以先从它的 Windows 服务配置里
// 读出安装文件夹（服务程序 tailscaled.exe 和命令行工具 tailscale.exe 在同一个文件夹），
// 找不到再查 PATH 和默认安装位置。
func FindCLI() (string, error) {
	if dir := serviceDir("Tailscale"); dir != "" {
		if p := filepath.Join(dir, "tailscale.exe"); exists(p) {
			return p, nil
		}
	}
	if p, err := exec.LookPath("tailscale.exe"); err == nil {
		return p, nil
	}
	if p := filepath.Join(os.Getenv("ProgramFiles"), "Tailscale", "tailscale.exe"); exists(p) {
		return p, nil
	}
	return "", ErrNotInstalled
}

// serviceDir 返回 Windows 服务程序所在的文件夹。只需要普通用户权限。
func serviceDir(name string) string {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return ""
	}
	defer windows.CloseServiceHandle(scm)
	n, _ := windows.UTF16PtrFromString(name)
	h, err := windows.OpenService(scm, n, windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return ""
	}
	s := &mgr.Service{Name: name, Handle: h}
	defer s.Close()
	cfg, err := s.Config()
	if err != nil {
		return ""
	}
	return filepath.Dir(executablePath(cfg.BinaryPathName))
}

// executablePath 从服务的启动命令里取出程序路径（可能带引号和参数）。
func executablePath(cmdline string) string {
	cmdline = strings.TrimSpace(cmdline)
	if strings.HasPrefix(cmdline, `"`) {
		if end := strings.Index(cmdline[1:], `"`); end >= 0 {
			return cmdline[1 : end+1]
		}
	}
	if i := strings.Index(strings.ToLower(cmdline), ".exe"); i >= 0 {
		return cmdline[:i+4]
	}
	return cmdline
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
