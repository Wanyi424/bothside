package elevated

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bothside/internal/ops"
	"bothside/internal/winsys"
)

// Execute 以管理员身份执行任务：写任务文件，弹出管理员确认框运行 bothside 自身，再读回结果。
func Execute(ctx context.Context, task Task) (Result, error) {
	exe, err := os.Executable()
	if err != nil {
		return Result{}, err
	}
	dir, err := os.MkdirTemp("", "bothside-elevated-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(dir)
	taskFile := filepath.Join(dir, "task.json")
	data, _ := json.Marshal(task)
	if err := os.WriteFile(taskFile, data, 0o600); err != nil {
		return Result{}, err
	}
	// 过程文件由这里先建好，管理员进程只往里追加。
	if err := os.WriteFile(logFile(taskFile), nil, 0o600); err != nil {
		return Result{}, err
	}
	stop := make(chan struct{})
	followed := make(chan struct{})
	go func() {
		follow(logFile(taskFile), ops.From(ctx), stop)
		close(followed)
	}()
	err = winsys.RunElevated(ctx, exe, "--elevated-task", taskFile)
	close(stop)
	<-followed
	if err != nil {
		if errors.Is(err, winsys.ErrElevationCanceled) {
			return Result{}, err
		}
		// 进程以非零退出时也可能已经写了结果，先尝试读取。
		if r, readErr := readResult(taskFile); readErr == nil {
			return r, nil
		}
		return Result{}, fmt.Errorf("管理员操作没有完成：%w", err)
	}
	return readResult(taskFile)
}

func readResult(taskFile string) (Result, error) {
	data, err := os.ReadFile(resultFile(taskFile))
	if err != nil {
		return Result{}, fmt.Errorf("读取管理员操作的结果失败：%w", err)
	}
	var r Result
	if err := json.Unmarshal(data, &r); err != nil {
		return Result{}, fmt.Errorf("管理员操作的结果格式不对：%w", err)
	}
	return r, nil
}

func resultFile(taskFile string) string { return taskFile + ".result.json" }

// RunTaskFile 在管理员进程里执行任务文件，把结果写到旁边的结果文件。由 bothside.exe --elevated-task 调用。
func RunTaskFile(taskFile string) error {
	data, err := os.ReadFile(taskFile)
	if err != nil {
		return err
	}
	var task Task
	if err := json.Unmarshal(data, &task); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if f, err := os.OpenFile(logFile(taskFile), os.O_APPEND|os.O_WRONLY, 0); err == nil {
		defer f.Close()
		ctx = ops.With(ctx, &fileLogger{f: f})
	}
	out, _ := json.Marshal(run(ctx, task))
	return os.WriteFile(resultFile(taskFile), out, 0o600)
}

func run(ctx context.Context, t Task) Result {
	var r Result
	log := ops.From(ctx)
	add := func(name string, err error) {
		s := Step{Name: name, OK: err == nil}
		if err != nil {
			s.Message = err.Error()
			log.Log(ops.KindError, name+"失败："+s.Message)
		}
		r.Steps = append(r.Steps, s)
	}
	log.Step("已获得管理员权限，开始执行")
	log.Log(ops.KindInfo, "管理员进程："+os.Args[0])

	if t.InstallSSHServer {
		log.Step("安装 Windows SSH 服务（通常需要几分钟，期间没有输出）")
		_, err := winsys.RunPowerShell(ctx, `Add-WindowsCapability -Online -Name OpenSSH.Server~~~~0.0.1.0 | Out-Null`)
		add("安装 Windows SSH 服务", err)
	}
	if t.ConfigureSSHD {
		log.Step("把 SSH 服务设为开机自动启动并启动")
		_, err := winsys.RunPowerShell(ctx, `Set-Service -Name sshd -StartupType Automatic
Start-Service -Name sshd`)
		add("把 SSH 服务设为开机自动启动并启动", err)
	}
	if t.MacPublicKey != "" {
		log.Step("授权 Mac 的密钥登录这台 Windows")
		add("授权 Mac 的密钥登录这台 Windows", authorizeKey(ctx, t))
	}
	if t.SSHRule == "restrict" {
		log.Step("SSH 防火墙规则：只允许 Mac 访问")
		// 规则存在就收紧；不存在（比如安装 SSH 服务时没有自动创建）就新建一条只允许 Mac 的规则。
		_, err := winsys.RunPowerShell(ctx, fmt.Sprintf(
			`$mac = %s
if (Get-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -ErrorAction SilentlyContinue) {
  Set-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -Enabled True -RemoteAddress $mac
} else {
  New-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -DisplayName 'OpenSSH Server (sshd)' -Enabled True -Direction Inbound -Protocol TCP -Action Allow -LocalPort 22 -RemoteAddress $mac | Out-Null
}`, winsys.PSQuote(t.MacIP)))
		add("SSH 防火墙规则：只允许 Mac 访问", err)
	}
	if t.SSHRule == "allow-peer" {
		log.Step("仅为此设备添加 SSH 入站规则")
		_, err := winsys.RunPowerShell(ctx, fmt.Sprintf(`$peer = %s
$name = "bothside-ssh-$peer"
if (-not (Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue)) {
 New-NetFirewallRule -Name $name -DisplayName "bothside SSH $peer" -Direction Inbound -Action Allow -Protocol TCP -LocalPort 22 -RemoteAddress $peer | Out-Null
}`, winsys.PSQuote(t.MacIP)))
		add("允许此设备访问 SSH", err)
	}
	if p := t.PanelRule; p != nil {
		log.Step(fmt.Sprintf("控制面板防火墙规则：端口 %d 只允许 Mac 访问", p.Port))
		_, err := winsys.RunPowerShell(ctx, fmt.Sprintf(
			`Remove-NetFirewallRule -Name 'bothside-panel' -ErrorAction SilentlyContinue
New-NetFirewallRule -Name 'bothside-panel' -DisplayName 'bothside 控制面板' -Direction Inbound -Action Allow -Protocol TCP -LocalPort %d -RemoteAddress %s -Program %s | Out-Null`,
			p.Port, winsys.PSQuote(t.MacIP), winsys.PSQuote(p.Program)))
		add(fmt.Sprintf("控制面板防火墙规则：端口 %d 只允许 Mac 访问", p.Port), err)
	}
	switch t.DefaultShell {
	case "powershell":
		log.Step("Mac 登录后默认使用 PowerShell")
		_, err := winsys.RunPowerShell(ctx, fmt.Sprintf(
			`New-Item -Path 'HKLM:\SOFTWARE\OpenSSH' -Force | Out-Null
New-ItemProperty -Path 'HKLM:\SOFTWARE\OpenSSH' -Name DefaultShell -Value %s -PropertyType String -Force | Out-Null`,
			winsys.PSQuote(winsys.PowerShell())))
		add("Mac 登录后默认使用 PowerShell", err)
	case "cmd":
		log.Step("Mac 登录后默认使用 CMD（系统默认）")
		_, err := winsys.RunPowerShell(ctx,
			`Remove-ItemProperty -Path 'HKLM:\SOFTWARE\OpenSSH' -Name DefaultShell -ErrorAction SilentlyContinue`)
		add("Mac 登录后默认使用 CMD（系统默认）", err)
	}
	return r
}

// authorizeKey 把 Mac 的公钥加进授权文件。原用户是管理员时，Windows 的 SSH 服务只读取
// C:\ProgramData\ssh\administrators_authorized_keys，并要求这个文件只有 Administrators 和 SYSTEM 能访问。
func authorizeKey(ctx context.Context, t Task) error {
	log := ops.From(ctx)
	me, err := winsys.CurrentUser()
	if err != nil {
		return err
	}
	if me.SID == t.UserSID {
		file := filepath.Join(os.Getenv("ProgramData"), "ssh", "administrators_authorized_keys")
		log.Log(ops.KindInfo, "你的账户是管理员，Windows SSH 服务只读取 "+file)
		log.Log(ops.KindInfo, "追加公钥："+t.MacPublicKey)
		if err := appendLine(file, t.MacPublicKey); err != nil {
			return err
		}
		out, err := runIcacls(ctx, file, "/inheritance:r", "/grant", "*S-1-5-32-544:F", "/grant", "*S-1-5-18:F")
		if err != nil {
			return fmt.Errorf("设置授权文件权限失败：%v：%s", err, out)
		}
		return nil
	}
	// 原用户不是管理员（确认框里用了另一个管理员账户）：写进原用户自己的授权文件。
	file := filepath.Join(t.UserHome, ".ssh", "authorized_keys")
	log.Log(ops.KindInfo, "追加公钥到 "+file+"："+t.MacPublicKey)
	return appendLine(file, t.MacPublicKey)
}

// appendLine 在文件末尾追加一行；已经有同样的内容时什么都不做。
func appendLine(file, line string) error {
	line = strings.TrimSpace(line)
	existing, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, l := range strings.Split(string(existing), "\n") {
		if strings.TrimSpace(l) == line {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	prefix := ""
	if len(existing) > 0 && !strings.HasSuffix(string(existing), "\n") {
		prefix = "\r\n"
	}
	_, err = f.WriteString(prefix + line + "\r\n")
	return err
}

func runIcacls(ctx context.Context, args ...string) (string, error) {
	out, err := winsys.RunCommand(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "icacls.exe"), args...)
	return out, err
}
