// Package elevated 处理需要管理员权限的操作（见 docs/design.md 第 18 节第 7 步）。
//
// 做法：把要做的事写进一个任务文件，以管理员身份再启动一次 bothside 自身
// （bothside.exe --elevated-task 任务文件），由它执行任务并把结果写回结果文件。
// 这样所有管理员操作只弹一次确认框。
package elevated

import "bothside/internal/i18n"

// Task 是要以管理员身份执行的操作。没有设置的项不执行。
type Task struct {
	// Lang 是发起操作的页面所用的语言，管理员过程里的步骤名称和说明都用它。
	Lang i18n.Lang `json:"lang,omitempty"`

	// UserSID、UserHome 是发起操作的原用户。管理员进程用它判断原用户是不是管理员：
	// 以管理员身份运行后仍是同一个账户，说明原用户就在管理员组里。
	UserSID  string `json:"userSid"`
	UserHome string `json:"userHome"`

	// InstallSSHServer 安装 Windows 的 OpenSSH 服务器（可选功能）。
	InstallSSHServer bool `json:"installSshServer"`
	// ConfigureSSHD 把 SSH 服务设为自动启动并启动它。
	ConfigureSSHD bool `json:"configureSshd"`
	// MacPublicKey 授权 Mac 的公钥登录这台 Windows。
	MacPublicKey string `json:"macPublicKey,omitempty"`
	// MacIP 是 Mac 的 Tailscale 地址，防火墙规则只允许它访问。
	MacIP string `json:"macIp,omitempty"`
	// SSHRule 为 restrict 时，把 SSH 防火墙规则设为只允许 Mac 访问：规则存在就收紧，不存在就新建。
	SSHRule string `json:"sshRule,omitempty"`
	// PanelRule 为控制面板端口建立只允许 Mac 访问的防火墙规则。
	PanelRule *PanelRule `json:"panelRule,omitempty"`
	// DefaultShell 设置 Mac 登录后使用的命令行：cmd 或 powershell。为空表示不改。
	DefaultShell string `json:"defaultShell,omitempty"`
}

// PanelRule 是控制面板的防火墙规则。
type PanelRule struct {
	Port    int    `json:"port"`
	Program string `json:"program"`
}

// Result 是每一项操作的结果。
type Result struct {
	Steps []Step `json:"steps"`
}

// Step 是一项操作的结果。
type Step struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
}

// Failed 返回失败的操作。
func (r Result) Failed() []Step {
	var failed []Step
	for _, s := range r.Steps {
		if !s.OK {
			failed = append(failed, s)
		}
	}
	return failed
}
