package winsys

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"bothside/internal/i18n"
	"bothside/internal/proc"
)

// PowerShell 返回 Windows PowerShell 的完整路径。
func PowerShell() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
}

// RunPowerShell 运行一段 PowerShell 脚本并返回输出。脚本以 Base64 编码传入，避免引号转义问题；
// 输出统一为 UTF-8，避免中文系统上的乱码。
func RunPowerShell(ctx context.Context, script string) (string, error) {
	full := "[Console]::OutputEncoding = [System.Text.Encoding]::UTF8\n$ErrorActionPreference = 'Stop'\n" + script
	var stdout, stderr bytes.Buffer
	cmd := proc.Command(ctx, PowerShell(), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", encodePS(full))
	// 命令行上是编码后的脚本，记录时换成脚本原文。
	cmd.Display = "powershell -NoProfile -NonInteractive -ExecutionPolicy Bypass -EncodedCommand " + i18n.T(ctx, "<下面的脚本>", "<script below>")
	cmd.Script = strings.TrimSpace(script)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		return stdout.String(), fmt.Errorf(i18n.T(ctx, "%w：%s", "%w: %s"), err, msg)
	}
	return stdout.String(), nil
}

func encodePS(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, len(u)*2)
	for i, v := range u {
		b[2*i] = byte(v)
		b[2*i+1] = byte(v >> 8)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// PSQuote 把字符串写成 PowerShell 的单引号字面量。
func PSQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// ---- 开机自启 ----

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// Autostart 返回 bothside 是否设置了开机自启。
// 只有启动项指向正在运行的这个 bothside.exe 才算开启：从开发版换成安装版（或换了安装位置）后，
// 旧的启动项会启动另一个程序，这时显示为未开启，重新开启就会指向当前程序。
func Autostart() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	value, _, err := k.GetStringValue("bothside")
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	want, err := autostartCommand()
	if err != nil {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(value), want), nil
}

func autostartCommand() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`"%s" --background`, exe), nil
}

// SetAutostart 设置或取消开机自启：登录 Windows 后以 --background 启动 bothside，不打开浏览器。
// 写在当前用户的注册表里，不需要管理员权限。
func SetAutostart(enabled bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enabled {
		if err := k.DeleteValue("bothside"); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	cmd, err := autostartCommand()
	if err != nil {
		return err
	}
	return k.SetStringValue("bothside", cmd)
}

// ---- Windows SSH 服务的默认命令行 ----

// DefaultShell 返回 Mac 通过 SSH 登录这台 Windows 后使用的命令行：cmd、powershell，或者其他程序的路径。
func DefaultShell() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\OpenSSH`, registry.QUERY_VALUE)
	if err != nil {
		return "cmd"
	}
	defer k.Close()
	v, _, err := k.GetStringValue("DefaultShell")
	if err != nil || v == "" {
		return "cmd"
	}
	if strings.EqualFold(filepath.Base(v), "powershell.exe") {
		return "powershell"
	}
	return v
}

// ---- 服务状态 ----

// ServiceInfo 是一个 Windows 服务的状态。
type ServiceInfo struct {
	Installed bool `json:"installed"`
	Automatic bool `json:"automatic"`
	Running   bool `json:"running"`
}

// QueryService 查询服务状态，只需要普通用户权限。
func QueryService(name string) ServiceInfo {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return ServiceInfo{}
	}
	defer windows.CloseServiceHandle(scm)
	n, _ := windows.UTF16PtrFromString(name)
	h, err := windows.OpenService(scm, n, windows.SERVICE_QUERY_CONFIG|windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return ServiceInfo{}
	}
	s := &mgr.Service{Name: name, Handle: h}
	defer s.Close()
	info := ServiceInfo{Installed: true}
	if cfg, err := s.Config(); err == nil {
		info.Automatic = cfg.StartType == mgr.StartAutomatic
	}
	if st, err := s.Query(); err == nil {
		info.Running = st.State == svc.Running
	}
	return info
}

// ---- 防火墙 ----

// FirewallRulesKey 是本机防火墙规则在注册表 HKEY_LOCAL_MACHINE 下的位置。
const FirewallRulesKey = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\FirewallRules`

// ReadFirewallRule 读取一条本机防火墙规则在注册表里的原文，只需要普通用户权限。
// 规则不存在时 ok 为 false。
func ReadFirewallRule(name string) (raw string, ok bool, err error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, FirewallRulesKey, registry.QUERY_VALUE)
	if err != nil {
		return "", false, err
	}
	defer k.Close()
	raw, _, err = k.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return raw, true, nil
}

// ---- 管理员操作 ----

// ErrElevationCanceled 表示用户在管理员确认框里点了"否"。
var ErrElevationCanceled = errors.New("你取消了管理员确认，操作没有执行")

// RunElevated 以管理员身份运行程序并等它结束。Windows 会弹出管理员确认框。
func RunElevated(ctx context.Context, exe string, args ...string) error {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = PSQuote(`"` + a + `"`)
	}
	script := fmt.Sprintf(`$p = Start-Process -FilePath %s -ArgumentList @(%s) -Verb RunAs -Wait -PassThru -WindowStyle Hidden
exit $p.ExitCode`, PSQuote(exe), strings.Join(quoted, ","))
	_, err := RunPowerShell(ctx, script)
	// 英文系统提示 "The operation was canceled by the user"，中文系统提示"操作已被用户取消"。
	if err != nil && (strings.Contains(err.Error(), "canceled by the user") || strings.Contains(err.Error(), "用户取消")) {
		return ErrElevationCanceled
	}
	return err
}

// ---- 当前用户 ----

// UserInfo 是当前 Windows 用户的信息。
type UserInfo struct {
	// Name 是不带计算机名的用户名，Mac 通过 SSH 登录时用它。
	Name string
	SID  string
	Home string
}

// CurrentUser 返回当前用户的信息。
func CurrentUser() (UserInfo, error) {
	u, err := user.Current()
	if err != nil {
		return UserInfo{}, err
	}
	name := u.Username
	if i := strings.LastIndex(name, `\`); i >= 0 {
		name = name[i+1:]
	}
	return UserInfo{Name: name, SID: u.Uid, Home: u.HomeDir}, nil
}

// RunCommand 运行一个命令行程序，返回它的全部输出（不弹出命令行窗口）。
func RunCommand(ctx context.Context, exe string, args ...string) (string, error) {
	out, err := proc.Command(ctx, exe, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// RestrictToUser 让文件只有指定用户（SID）能访问。Windows 的 OpenSSH 要求私钥文件不能被其他用户读取。
func RestrictToUser(file, sid string) error {
	icacls := filepath.Join(os.Getenv("SystemRoot"), "System32", "icacls.exe")
	if out, err := RunCommand(context.Background(), icacls, file, "/inheritance:r", "/grant:r", "*"+sid+":F"); err != nil {
		return fmt.Errorf("设置文件权限失败：%v：%s", err, out)
	}
	return nil
}

// ---- 其他 ----

// OpenFolder 在资源管理器中打开文件夹。
func OpenFolder(dir string) error {
	return proc.Command(context.Background(), filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), dir).Start()
}

// Notify 弹出 Windows 系统通知。通知借用 Windows PowerShell 的身份显示，失败时返回错误，调用方记日志即可。
func Notify(ctx context.Context, title, body string) error {
	xml := fmt.Sprintf(`<toast><visual><binding template="ToastGeneric"><text>%s</text><text>%s</text></binding></visual></toast>`,
		xmlEscape(title), xmlEscape(body))
	_, err := RunPowerShell(ctx, fmt.Sprintf(`
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] > $null
$xml = New-Object Windows.Data.Xml.Dom.XmlDocument
$xml.LoadXml(%s)
$toast = [Windows.UI.Notifications.ToastNotification]::new($xml)
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe').Show($toast)`,
		PSQuote(xml)))
	return err
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	return r.Replace(s)
}
