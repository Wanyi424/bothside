package wizard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"bothside/internal/config"
	"bothside/internal/ops"
	"bothside/internal/sshconf"
)

// SetReverse 在当前 Mac 的连接上配置回连。不会把它替换成旧版向导中的主机，也不打开面板端口。
func (w *Wizard) SetReverse(ctx context.Context, d config.Device, enabled bool) error {
	if d.OS != "mac" || w.SSH == nil {
		return errors.New("此连接不支持 Mac 回连")
	}
	alias, key := "", ""
	if enabled {
		addr, err := (&net.Dialer{}).DialContext(ctx, "udp4", net.JoinHostPort(d.Host, "22"))
		if err != nil {
			return fmt.Errorf("无法确认本机到 Mac 的网络地址：%w", err)
		}
		localIP, peerIP := addr.LocalAddr().(*net.UDPAddr).IP, addr.RemoteAddr().(*net.UDPAddr).IP
		addr.Close()
		if localIP.IsLoopback() || !peerIP.IsGlobalUnicast() {
			return errors.New("请使用局域网或 Tailscale 上可直接访问的 Mac 地址")
		}
		user, err := w.System.User()
		if err != nil {
			return err
		}
		log := ops.From(ctx)
		log.Step("准备 Mac 上用于回连的密钥")
		out, err := w.SSH.Run(ctx, d.SSHAddress(), genMacKeyScript)
		if err != nil {
			return err
		}
		key = strings.TrimSpace(string(out))
		if !strings.HasPrefix(key, "/") || strings.ContainsAny(key, "\n\r\"") {
			return errors.New("Mac 上的密钥路径无效")
		}
		cfg := config.Config{Mac: config.Mac{SSHAlias: d.SSHAddress(), TailscaleIP: peerIP.String()}, Windows: config.Windows{TailscaleIP: localIP.String(), User: user.Name, MacSideKey: key}}
		alias = d.ReverseAlias
		if alias == "" {
			alias = defaultWinAlias
		}
		if err := sshconf.CheckAlias(alias); err != nil {
			return err
		}
		if err := w.configureWindowsSSH(ctx, cfg, false, "keep", false); err != nil {
			return err
		}
		if err := w.configureMacAlias(ctx, cfg, alias); err != nil {
			return err
		}
	}
	return w.Store.Update(func(c *config.Config) {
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
