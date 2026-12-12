// Package system 定义向导和设置页用到的 Windows 系统功能。
// 具体实现在 internal/app（调用 internal/winsys），这里只有接口和数据结构，
// 这样向导和设置页的逻辑可以在 WSL 里测试。
package system

import (
	"context"

	"bothside/internal/elevated"
)

// User 是当前 Windows 用户。
type User struct {
	// Name 是不带计算机名的用户名，Mac 通过 SSH 登录这台 Windows 时用它。
	Name string
	SID  string
	Home string
}

// Service 是一个 Windows 服务的状态。
type Service struct {
	Installed bool `json:"installed"`
	Automatic bool `json:"automatic"`
	Running   bool `json:"running"`
}

// Firewall 是 bothside 关心的两条防火墙规则：Windows 安装 SSH 服务时创建的
// OpenSSH-Server-In-TCP，和 bothside 为控制面板创建的 bothside-panel。
type Firewall struct {
	SSH   FirewallRule `json:"ssh"`
	Panel FirewallRule `json:"panel"`
}

// System 是 Windows 系统功能。
type System interface {
	User() (User, error)
	// RestrictToUser 让文件只有指定用户能访问（Windows 的 OpenSSH 对私钥文件有这个要求）。
	RestrictToUser(file, sid string) error
	// SSHD 返回 Windows SSH 服务的状态。
	SSHD() Service
	Firewall(ctx context.Context) (Firewall, error)
	// Elevate 以管理员身份执行任务，会弹出管理员确认框。
	Elevate(ctx context.Context, task elevated.Task) (elevated.Result, error)
	Autostart() (bool, error)
	SetAutostart(enabled bool) error
	// DefaultShell 返回 Mac 登录后使用的命令行：cmd、powershell，或者其他程序的路径。
	DefaultShell() string
	OpenFolder(dir string) error
}
