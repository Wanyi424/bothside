package wizard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"bothside/internal/config"
	"bothside/internal/elevated"
	"bothside/internal/i18n"
	"bothside/internal/ops"
	"bothside/internal/system"
)

// ---- 第 7 步：Windows 的 SSH 服务和防火墙（需要管理员权限）----

// WindowsSSHData 是第 7 步的检测结果，页面据此显示每一项是否已完成。
type WindowsSSHData struct {
	SSHD          system.Service `json:"sshd"`
	KeyAuthorized bool           `json:"keyAuthorized"`
	// SSHRule：restricted 已只允许 Mac；broad 允许更多地址（收紧前要先问用户）；
	// disabled 规则被停用；missing 没有规则。
	SSHRule       string   `json:"sshRule"`
	SSHRuleRemote []string `json:"sshRuleRemote"`
	PanelRuleOK   bool     `json:"panelRuleOk"`
	// PanelRuleProblem 说明控制面板规则哪里不对（规则存在但不符合要求时）。
	PanelRuleProblem string `json:"panelRuleProblem,omitempty"`
	// problem 是 PanelRuleProblem 的两种语言，页面读取时（in）再按语言生成。
	problem text

	DefaultShell string `json:"defaultShell"`
	MacIP        string `json:"macIp"`
	Port         int    `json:"port"`
}

// in 返回这份结果在 lang 下的文字。
func (d WindowsSSHData) in(lang i18n.Lang) WindowsSSHData {
	d.PanelRuleProblem = d.problem.in(lang)
	return d
}

const keyProbeScript = `ssh -n -o BatchMode=yes -o IdentitiesOnly=yes -o ConnectTimeout=5 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -i "$3" "$1@$2" echo ok 2>/dev/null | grep -q ok && echo yes || echo no`

// LocalStatus 返回这台 Windows 上 SSH 服务和防火墙的现状。只读本机信息、不登录 Mac，很快，供连接页显示。
func (w *Wizard) LocalStatus(ctx context.Context) (WindowsSSHData, error) {
	return w.inspectLocal(ctx, w.Store.Get())
}

func (w *Wizard) inspectWindowsSSH(ctx context.Context, cfg config.Config) (WindowsSSHData, error) {
	d, err := w.inspectLocal(ctx, cfg)
	if err != nil {
		return d, err
	}
	// 从 Mac 用 Mac 端的密钥试登录一次，确认 Mac 的公钥已经被这台 Windows 授权。
	if d.SSHD.Running {
		ops.From(ctx).Log(ops.KindInfo, i18n.T(ctx, "从 Mac 用密钥试登录这台 Windows：", "Testing SSH from Mac to Windows with this key:"))
		out, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, keyProbeScript, cfg.Windows.User, cfg.Windows.TailscaleIP, cfg.Windows.MacSideKey)
		if err != nil {
			return d, fmt.Errorf(i18n.T(ctx, "无法从 Mac 测试登录 Windows：%w", "Could not test SSH from Mac to Windows: %w"), err)
		}
		d.KeyAuthorized = strings.TrimSpace(string(out)) == "yes"
	}
	return d, nil
}

func (w *Wizard) inspectLocal(ctx context.Context, cfg config.Config) (WindowsSSHData, error) {
	d := WindowsSSHData{
		SSHD:         w.System.SSHD(),
		DefaultShell: w.System.DefaultShell(),
		MacIP:        cfg.Mac.TailscaleIP,
		Port:         w.Port,
	}
	lang := i18n.From(ctx)
	log := ops.From(ctx)
	log.Log(ops.KindInfo, lang.F("Windows SSH 服务：已安装 %s，开机自动启动 %s，正在运行 %s",
		"Windows SSH service: installed %s, starts at boot %s, running %s", yesNo(d.SSHD.Installed, lang), yesNo(d.SSHD.Automatic, lang), yesNo(d.SSHD.Running, lang)))
	fw, err := w.System.Firewall(ctx)
	if err != nil {
		return d, err
	}
	d.SSHRuleRemote = fw.SSH.Remote
	switch {
	case !fw.SSH.Exists:
		d.SSHRule = "missing"
	case !fw.SSH.Enabled:
		d.SSHRule = "disabled"
	case onlyAddress(fw.SSH.Remote, cfg.Mac.TailscaleIP):
		d.SSHRule = "restricted"
	default:
		d.SSHRule = "broad"
	}
	d.problem = panelRuleProblem(fw.Panel, cfg.Mac.TailscaleIP, w.Port, w.Exe)
	d.PanelRuleOK = fw.Panel.Exists && d.problem.in(i18n.Zh) == ""
	return d.in(lang), nil
}

// panelRuleProblem 检查控制面板的防火墙规则：必须启用、只允许 Mac、端口一致，并且绑定的是
// 正在运行的这个 bothside.exe（规则只对它绑定的程序生效，换了安装位置就不起作用了）。
// 返回的文字为空表示没有问题。
func panelRuleProblem(r system.FirewallRule, macIP string, port int, exe string) text {
	switch {
	case !r.Exists:
		return text{}
	case !r.Enabled:
		return tr("规则被停用了", "The rule is disabled")
	case !onlyAddress(r.Remote, macIP):
		return byLang(func(lang i18n.Lang) string {
			return lang.F("允许访问的地址是 %s，不是只有 Mac", "The rule allows other devices in addition to the Mac (%s).", lang.Join(r.Remote))
		})
	case !slices.Contains(r.Ports, strconv.Itoa(port)):
		return byLang(func(lang i18n.Lang) string {
			return lang.F("端口是 %s，控制面板现在用的是 %s", "The rule allows ports %s, but the control panel is now using %s", lang.Join(r.Ports), strconv.Itoa(port))
		})
	case exe != "" && !strings.EqualFold(filepath.Clean(r.Program), filepath.Clean(exe)):
		return tr("规则绑定的程序是 %s，不是现在运行的 %s", "The rule is bound to %s, not the %s that is running now", r.Program, exe)
	}
	return text{}
}

func onlyAddress(list []string, ip string) bool {
	return len(list) == 1 && list[0] == ip
}

func yesNo(b bool, lang i18n.Lang) string {
	if b {
		return lang.T("是", "yes")
	}
	return lang.T("否", "no")
}

// missingItems 列出还需要以管理员身份完成的设置。
func missingItems(d WindowsSSHData, port int, lang i18n.Lang) []string {
	var missing []string
	if !d.SSHD.Installed {
		missing = append(missing, lang.T("安装 Windows SSH 服务", "Install the Windows SSH service"))
	} else if !d.SSHD.Automatic || !d.SSHD.Running {
		missing = append(missing, lang.T("把 SSH 服务设为开机自动启动并启动", "Start the SSH service and set it to start with Windows"))
	}
	if !d.KeyAuthorized {
		missing = append(missing, lang.T("授权 Mac 的密钥登录这台 Windows", "Authorize the Mac’s SSH key on this PC"))
	}
	switch d.SSHRule {
	case "missing":
		missing = append(missing, lang.T("新建只允许 Mac 访问的 SSH 防火墙规则", "Create an SSH firewall rule that allows only the Mac"))
	case "disabled":
		missing = append(missing, lang.T("启用 SSH 防火墙规则，并只允许 Mac 访问", "Enable the SSH firewall rule and allow only the Mac"))
	case "broad":
		missing = append(missing, lang.T("（可选）收紧 SSH 防火墙规则，只允许 Mac 访问", "(optional) Tighten the SSH firewall rule to allow only the Mac"))
	}
	if !d.PanelRuleOK {
		if d.PanelRuleProblem == "" {
			missing = append(missing, lang.F("新建控制面板（端口 %d）只允许 Mac 访问的防火墙规则",
				"Create a firewall rule that allows only the Mac to reach the control panel (port %d)", port))
		} else {
			missing = append(missing, lang.F("更新控制面板（端口 %d）的防火墙规则：%s",
				"Update the firewall rule for the control panel (port %d): %s", port, d.PanelRuleProblem))
		}
	}
	return missing
}

func (w *Wizard) checkWindowsSSH(ctx context.Context) StepState {
	cfg := w.Store.Get()
	if cfg.Windows.MacSideKey == "" {
		return blocked(tr("请先完成前一项：Mac 端的密钥", "Complete “SSH key on Mac” first."))
	}
	d, err := w.inspectWindowsSSH(ctx, cfg)
	// 页面按语言读取这一步时，重新生成检查结果里的文字和"还缺哪些设置"的列表。
	renderData := func(withMissing bool) func(i18n.Lang) any {
		return func(lang i18n.Lang) any {
			dd := d.in(lang)
			data := map[string]any{"inspect": dd}
			if withMissing {
				data["missing"] = missingItems(dd, w.Port, lang)
			}
			return data
		}
	}
	if err != nil {
		return (StepState{Status: StatusError, text: tr("检测失败", "Check failed"), detail: plain(err.Error()), renderData: renderData(false)}).in(i18n.Zh)
	}
	missing := missingItems(d.in(i18n.Zh), w.Port, i18n.Zh)
	s := StepState{renderData: renderData(true)}
	switch {
	case len(missing) == 0:
		s.Status, s.text = StatusDone, tr("SSH 服务和防火墙都已配置好", "The SSH service and firewall are all set up")
	case len(missing) == 1 && d.SSHRule == "broad":
		s.Status, s.text = StatusDone, tr("SSH 服务和防火墙已可以使用；SSH 防火墙规则允许的地址比 Mac 多，可以选择收紧",
			"SSH and the firewall are ready. You can restrict SSH access to the Mac.")
	default:
		s.Status, s.text = StatusTodo, tr("需要以管理员身份完成以下设置", "These changes require administrator privileges.")
		s.detail = tr(`点"执行"后 Windows 会弹出一次管理员确认框。安装 SSH 服务可能需要几分钟。`,
			"Click “Run as administrator” and approve the Windows prompt. Installing the SSH service may take a few minutes.")
	}
	return s.in(i18n.Zh)
}

func (w *Wizard) runWindowsSSH(ctx context.Context, input json.RawMessage) error {
	var in struct {
		// TightenSSH：现有 SSH 防火墙规则允许更多地址时，用户同意收紧才收紧。
		TightenSSH bool `json:"tightenSsh"`
		// DefaultShell：keep 不改，cmd 或 powershell。
		DefaultShell string `json:"defaultShell"`
	}
	if err := decode(ctx, input, &in); err != nil {
		return err
	}
	return w.configureWindowsSSH(ctx, w.Store.Get(), in.TightenSSH, in.DefaultShell, true)
}

func (w *Wizard) configureWindowsSSH(ctx context.Context, cfg config.Config, tighten bool, shell string, panel bool) error {
	if cfg.Windows.MacSideKey == "" {
		return inputErr(ctx, "请先完成前一项：Mac 端的密钥", "Complete “SSH key on Mac” first.")
	}
	log := ops.From(ctx)
	log.Step(i18n.T(ctx, "检查 SSH 服务和防火墙的现状", "Check the current state of the SSH service and firewall"))
	d, err := w.inspectWindowsSSH(ctx, cfg)
	if err != nil && !d.SSHD.Installed {
		// SSH 服务还没安装时，从 Mac 试登录必然失败，不影响继续。
		err = nil
	}
	if err != nil {
		return err
	}
	user, err := w.System.User()
	if err != nil {
		return err
	}

	task := elevated.Task{
		UserSID:          user.SID,
		UserHome:         user.Home,
		Lang:             i18n.From(ctx),
		InstallSSHServer: !d.SSHD.Installed,
		ConfigureSSHD:    !d.SSHD.Installed || !d.SSHD.Automatic || !d.SSHD.Running,
		MacIP:            cfg.Mac.TailscaleIP,
	}
	if !d.KeyAuthorized {
		log.Step(i18n.T(ctx, "读取 Mac 上的公钥", "Read the public key on the Mac"))
		out, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, `cat "$1.pub"`, cfg.Windows.MacSideKey)
		if err != nil {
			return fmt.Errorf(i18n.T(ctx, "读取 Mac 上的公钥失败：%w", "Could not read the public key on the Mac: %w"), err)
		}
		task.MacPublicKey = strings.TrimSpace(string(out))
	}
	if d.SSHRule == "missing" || d.SSHRule == "disabled" || (d.SSHRule == "broad" && tighten) {
		task.SSHRule = "restrict"
	}
	if !panel && d.SSHD.Installed && d.SSHRule != "restricted" {
		task.SSHRule = "allow-peer"
	}
	if panel && !d.PanelRuleOK {
		task.PanelRule = &elevated.PanelRule{Port: w.Port, Program: w.Exe}
	}
	if shell == "cmd" || shell == "powershell" {
		task.DefaultShell = shell
	}
	if !task.InstallSSHServer && !task.ConfigureSSHD && task.MacPublicKey == "" && task.SSHRule == "" &&
		task.PanelRule == nil && task.DefaultShell == "" {
		log.Log(ops.KindInfo, i18n.T(ctx, "所有设置都已经是要求的状态，不需要管理员操作", "Everything is ready. No administrator approval needed."))
		return nil
	}

	log.Step(i18n.T(ctx, "等待你在 Windows 上点「是」（管理员确认）", "Waiting for administrator approval on Windows"))
	result, err := w.System.Elevate(ctx, task)
	if err != nil {
		return err
	}
	if failed := result.Failed(); len(failed) > 0 {
		var msgs []string
		for _, f := range failed {
			msgs = append(msgs, i18n.F(ctx, "%s：%s", "%s: %s", f.Name, f.Message))
		}
		return errors.New(i18n.T(ctx, "以下操作没有成功：\n", "The following actions did not succeed:\n") + strings.Join(msgs, "\n"))
	}
	return nil
}
