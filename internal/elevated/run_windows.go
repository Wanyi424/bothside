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

	"bothside/internal/i18n"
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
			if i18n.From(ctx) == i18n.En {
				return Result{}, errors.New("Administrator approval canceled. The task did not run.")
			}
			return Result{}, err
		}
		// 进程以非零退出时也可能已经写了结果，先尝试读取。
		if r, readErr := readResult(taskFile, i18n.From(ctx)); readErr == nil {
			return r, nil
		}
		return Result{}, fmt.Errorf(i18n.T(ctx, "管理员操作没有完成：%w", "The administrator task did not finish: %w"), err)
	}
	return readResult(taskFile, i18n.From(ctx))
}

func readResult(taskFile string, lang i18n.Lang) (Result, error) {
	data, err := os.ReadFile(resultFile(taskFile))
	if err != nil {
		return Result{}, fmt.Errorf(lang.T("读取管理员操作的结果失败：%w", "Could not read the result of the administrator task: %w"), err)
	}
	var r Result
	if err := json.Unmarshal(data, &r); err != nil {
		return Result{}, fmt.Errorf(lang.T("管理员操作的结果格式不对：%w", "Invalid response from the administrator process: %w"), err)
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
	ctx = i18n.With(ctx, task.Lang)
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
	// step 记下这一步的名称，过程和结果里用同一种文字。
	step := func(zh, en string) string {
		name := i18n.T(ctx, zh, en)
		log.Step(name)
		return name
	}
	add := func(name string, err error) {
		s := Step{Name: name, OK: err == nil}
		if err != nil {
			s.Message = err.Error()
			log.Log(ops.KindError, i18n.F(ctx, "%s失败：%s", "%s failed: %s", name, s.Message))
		}
		r.Steps = append(r.Steps, s)
	}
	log.Step(i18n.T(ctx, "已获得管理员权限，开始执行", "Administrator access granted. Starting setup."))
	log.Log(ops.KindInfo, i18n.T(ctx, "管理员进程：", "Administrator process: ")+os.Args[0])

	if t.InstallSSHServer {
		log.Step(i18n.T(ctx, "安装 Windows SSH 服务（通常需要几分钟，期间没有输出）",
			"Install the Windows SSH service (this may take several minutes with no output)"))
		_, err := winsys.RunPowerShell(ctx, `Add-WindowsCapability -Online -Name OpenSSH.Server~~~~0.0.1.0 | Out-Null`)
		add(i18n.T(ctx, "安装 Windows SSH 服务", "Install the Windows SSH service"), err)
	}
	if t.ConfigureSSHD {
		name := step("把 SSH 服务设为开机自动启动并启动", "Start the SSH service and set it to start with Windows")
		_, err := winsys.RunPowerShell(ctx, `Set-Service -Name sshd -StartupType Automatic
Start-Service -Name sshd`)
		add(name, err)
	}
	if t.MacPublicKey != "" {
		name := step("授权 Mac 的密钥登录这台 Windows", "Authorize the Mac’s SSH key on this PC")
		add(name, authorizeKey(ctx, t))
	}
	if t.SSHRule == "restrict" {
		name := step("SSH 防火墙规则：只允许 Mac 访问", "SSH firewall rule: allow only the Mac")
		// 规则存在就收紧；不存在（比如安装 SSH 服务时没有自动创建）就新建一条只允许 Mac 的规则。
		_, err := winsys.RunPowerShell(ctx, fmt.Sprintf(
			`$mac = %s
if (Get-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -ErrorAction SilentlyContinue) {
  Set-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -Enabled True -RemoteAddress $mac
} else {
  New-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -DisplayName 'OpenSSH Server (sshd)' -Enabled True -Direction Inbound -Protocol TCP -Action Allow -LocalPort 22 -RemoteAddress $mac | Out-Null
}`, winsys.PSQuote(t.MacIP)))
		add(name, err)
	}
	if t.SSHRule == "allow-peer" {
		name := step("仅为此设备添加 SSH 入站规则", "Add an SSH inbound rule for this device only")
		_, err := winsys.RunPowerShell(ctx, fmt.Sprintf(`$peer = %s
$name = "bothside-ssh-$peer"
if (-not (Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue)) {
 New-NetFirewallRule -Name $name -DisplayName "bothside SSH $peer" -Direction Inbound -Action Allow -Protocol TCP -LocalPort 22 -RemoteAddress $peer | Out-Null
}`, winsys.PSQuote(t.MacIP)))
		add(name, err)
	}
	if p := t.PanelRule; p != nil {
		name := i18n.F(ctx, "控制面板防火墙规则：端口 %d 只允许 Mac 访问", "Control panel firewall rule: allow only the Mac on port %d", p.Port)
		log.Step(name)
		_, err := winsys.RunPowerShell(ctx, fmt.Sprintf(
			`Remove-NetFirewallRule -Name 'bothside-panel' -ErrorAction SilentlyContinue
New-NetFirewallRule -Name 'bothside-panel' -DisplayName 'bothside 控制面板' -Direction Inbound -Action Allow -Protocol TCP -LocalPort %d -RemoteAddress %s -Program %s | Out-Null`,
			p.Port, winsys.PSQuote(t.MacIP), winsys.PSQuote(p.Program)))
		add(name, err)
	}
	switch t.DefaultShell {
	case "powershell":
		name := step("Mac 登录后默认使用 PowerShell", "Use PowerShell for SSH sessions from the Mac")
		_, err := winsys.RunPowerShell(ctx, fmt.Sprintf(
			`New-Item -Path 'HKLM:\SOFTWARE\OpenSSH' -Force | Out-Null
New-ItemProperty -Path 'HKLM:\SOFTWARE\OpenSSH' -Name DefaultShell -Value %s -PropertyType String -Force | Out-Null`,
			winsys.PSQuote(winsys.PowerShell())))
		add(name, err)
	case "cmd":
		name := step("Mac 登录后默认使用 CMD（系统默认）", "Use Command Prompt for SSH sessions from the Mac (system default)")
		_, err := winsys.RunPowerShell(ctx,
			`Remove-ItemProperty -Path 'HKLM:\SOFTWARE\OpenSSH' -Name DefaultShell -ErrorAction SilentlyContinue`)
		add(name, err)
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
		log.Log(ops.KindInfo, i18n.T(ctx, "你的账户是管理员，Windows SSH 服务只读取 ", "Your account is an administrator, so the Windows SSH service only reads ")+file)
		log.Log(ops.KindInfo, i18n.T(ctx, "追加公钥：", "Append public key: ")+t.MacPublicKey)
		if err := appendLine(file, t.MacPublicKey); err != nil {
			return err
		}
		out, err := runIcacls(ctx, file, "/inheritance:r", "/grant", "*S-1-5-32-544:F", "/grant", "*S-1-5-18:F")
		if err != nil {
			return fmt.Errorf(i18n.T(ctx, "设置授权文件权限失败：%v：%s", "Could not set permissions on the authorized keys file: %v: %s"), err, out)
		}
		return nil
	}
	// 原用户不是管理员（确认框里用了另一个管理员账户）：写进原用户自己的授权文件。
	file := filepath.Join(t.UserHome, ".ssh", "authorized_keys")
	log.Log(ops.KindInfo, i18n.F(ctx, "追加公钥到 %s：%s", "Append the public key to %s: %s", file, t.MacPublicKey))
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
