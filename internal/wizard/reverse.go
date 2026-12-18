package wizard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/ops"
	"bothside/internal/sshconf"
)

// SetReverse 在当前 Mac 的连接上配置回连。不会把它替换成旧版向导中的主机，也不打开面板端口。
func (w *Wizard) SetReverse(ctx context.Context, d config.Device, enabled bool) error {
	if d.OS != "mac" || w.SSH == nil {
		return errors.New(i18n.T(ctx, "此连接不支持 Mac 回连", "This device doesn’t support SSH from Mac to Windows."))
	}
	alias, key := "", ""
	if enabled {
		addr, err := (&net.Dialer{}).DialContext(ctx, "udp4", net.JoinHostPort(d.Host, "22"))
		if err != nil {
			return fmt.Errorf(i18n.T(ctx, "无法确认本机到 Mac 的网络地址：%w", "Could not determine which IP address this PC uses to reach the Mac: %w"), err)
		}
		localIP, peerIP := addr.LocalAddr().(*net.UDPAddr).IP, addr.RemoteAddr().(*net.UDPAddr).IP
		addr.Close()
		if localIP.IsLoopback() || !peerIP.IsGlobalUnicast() {
			return errors.New(i18n.T(ctx, "请使用局域网或 Tailscale 上可直接访问的 Mac 地址", "Use an IP address for the Mac that this PC can reach over the local network or Tailscale."))
		}
		user, err := w.System.User()
		if err != nil {
			return err
		}
		log := ops.From(ctx)
		log.Step(i18n.T(ctx, "准备 Mac 上用于回连的密钥", "Prepare the SSH key on the Mac to connect to Windows"))
		out, err := w.SSH.Run(ctx, d.SSHAddress(), genMacKeyScript)
		if err != nil {
			return err
		}
		key = strings.TrimSpace(string(out))
		if !strings.HasPrefix(key, "/") || strings.ContainsAny(key, "\n\r\"") {
			return errors.New(i18n.T(ctx, "Mac 上的密钥路径无效", "The key path on the Mac is invalid"))
		}
		cfg := config.Config{Mac: config.Mac{SSHAlias: d.SSHAddress(), TailscaleIP: peerIP.String()}, Windows: config.Windows{TailscaleIP: localIP.String(), User: user.Name, MacSideKey: key}}
		alias = d.ReverseAlias
		if alias == "" {
			alias = defaultWinAlias
		}
		if err := sshconf.CheckAliasIn(alias, i18n.From(ctx)); err != nil {
			return err
		}
		if err := w.configureWindowsSSH(ctx, cfg, false, "keep", false); err != nil {
			return err
		}
		if err := w.configureMacAlias(ctx, cfg, alias); err != nil {
			return err
		}
	}
	return w.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) {
		if d.ID == config.LegacyMacID {
			if enabled {
				c.Windows.MacSideAlias = alias
				c.Windows.MacSideKey = key
			}
			c.Mac.ReverseDisabled = !enabled
			return
		}
		for i, h := range c.Devices {
			if h.ID == d.ID {
				c.Devices[i].ReverseAlias = alias
				c.Devices[i].ReverseKey = key
			}
		}
	})
}
