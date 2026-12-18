package app

import (
	"context"
	"fmt"

	"bothside/internal/elevated"
	"bothside/internal/i18n"
	"bothside/internal/ops"
	"bothside/internal/system"
	"bothside/internal/winsys"
)

// windowsSystem 用 internal/winsys 实现 system.System。
type windowsSystem struct{}

var _ system.System = windowsSystem{}

func (windowsSystem) User() (system.User, error) {
	u, err := winsys.CurrentUser()
	return system.User{Name: u.Name, SID: u.SID, Home: u.Home}, err
}

func (windowsSystem) RestrictToUser(file, sid string) error { return winsys.RestrictToUser(file, sid) }

func (windowsSystem) SSHD() system.Service {
	s := winsys.QueryService("sshd")
	return system.Service{Installed: s.Installed, Automatic: s.Automatic, Running: s.Running}
}

func (windowsSystem) Firewall(ctx context.Context) (system.Firewall, error) {
	var fw system.Firewall
	for _, r := range []struct {
		name string
		dest *system.FirewallRule
	}{{"OpenSSH-Server-In-TCP", &fw.SSH}, {"bothside-panel", &fw.Panel}} {
		ops.From(ctx).Log(ops.KindCommand, i18n.F(ctx, `读取注册表 HKLM\%s 中的 %s`, `Read HKLM\%s · %s`, winsys.FirewallRulesKey, r.name))
		raw, ok, err := winsys.ReadFirewallRule(r.name)
		if err != nil {
			return fw, fmt.Errorf(i18n.T(ctx, "读取防火墙规则 %s 失败：%w", "Could not read firewall rule %s: %w"), r.name, err)
		}
		if !ok {
			ops.From(ctx).Log(ops.KindStdout, i18n.T(ctx, "（没有这条规则）", "(Rule not found)"))
			continue
		}
		ops.From(ctx).Log(ops.KindStdout, raw)
		*r.dest = system.ParseFirewallRule(raw)
	}
	return fw, nil
}

func (windowsSystem) Elevate(ctx context.Context, task elevated.Task) (elevated.Result, error) {
	return elevated.Execute(ctx, task)
}

func (windowsSystem) Autostart() (bool, error)        { return winsys.Autostart() }
func (windowsSystem) SetAutostart(enabled bool) error { return winsys.SetAutostart(enabled) }
func (windowsSystem) DefaultShell() string            { return winsys.DefaultShell() }
func (windowsSystem) OpenFolder(dir string) error     { return winsys.OpenFolder(dir) }
