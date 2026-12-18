package sessions

import (
	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/mutagen"
	"fmt"
	"strings"
)

// Resolve 只把登录方式能原样重现的端点关联到已保存的设备。
// 由命令行创建的其他端点仍可显示，但不自动授予文件浏览或重新创建连接的权限。
func Resolve(e mutagen.Endpoint, cfg config.Config) (config.Device, bool) {
	if e.Protocol == "local" {
		return cfg.Device(config.LocalID)
	}
	if mac, ok := cfg.Device(config.LegacyMacID); ok && e.Protocol == "ssh" && strings.EqualFold(mac.Alias, e.Host) && e.User == "" && e.Port == 0 {
		return mac, true
	}
	for _, d := range cfg.Devices {
		switch e.Protocol {
		case "ssh":
			if d.Method != "ssh" && d.Method != "tailscale" {
				continue
			}
			if d.Alias != "" {
				if strings.EqualFold(d.Alias, e.Host) && e.User == "" && e.Port == 0 {
					return d, true
				}
			} else if strings.EqualFold(d.Host, e.Host) && d.User == e.User && (d.Port == e.Port || e.Port == 0 && d.Port == 22) {
				return d, true
			}
		case "docker":
			if d.Method == "docker" && d.Alias == e.Host && d.User == e.User {
				return d, true
			}
		}
	}
	return config.Device{}, false
}

// AdoptBlockReason 说明不能接管的原因，说明文字是中文；可以接管时返回空字符串。
func AdoptBlockReason(s mutagen.Session, cfg config.Config) string {
	return AdoptBlockReasonIn(s, cfg, i18n.Zh)
}

// AdoptBlockReasonIn 和 AdoptBlockReason 相同，说明文字用指定的语言。
func AdoptBlockReasonIn(s mutagen.Session, cfg config.Config, lang i18n.Lang) string {
	if s.Name == "" {
		return lang.T("这个会话没有名称，bothside 无法按原样重建它。", "bothside can’t recreate an unnamed session.")
	}
	if len(s.UnsupportedSettings) > 0 {
		return lang.F("这个会话用了 bothside 无法原样还原的设置：%s。接管后这些设置会丢失。",
			"bothside can’t take over this session without losing these settings: %s.",
			lang.Join(s.UnsupportedSettings))
	}
	if _, ok := cfg.FindShare(s.Name); ok && !s.Managed() {
		return lang.T("已有同名的任务配置，请先处理该配置。", "A task with this name already exists. Check the existing task first.")
	}
	for _, ep := range []mutagen.Endpoint{s.Alpha, s.Beta} {
		if _, ok := Resolve(ep, cfg); !ok {
			if ep.Host == "" {
				return lang.T("端点不完整，无法识别 Windows 本机或远程连接。", "The session is missing the details needed to identify this PC or a saved connection.")
			}
			if cfg.Mac.SSHAlias == "" && len(cfg.Devices) == 0 {
				return lang.T("请先在「管理连接」中添加该设备，也可使用双机新手向导。", "Add this device in “Manage connections” or run the Windows and Mac setup wizard.")
			}
			return lang.F("会话地址 %s 和已保存的连接不一致，请先添加匹配的连接。",
				"No saved connection matches %s. Add a matching connection first.", remoteAddress(ep))
		}
	}
	return ""
}
func remoteAddress(e mutagen.Endpoint) string {
	addr := e.Host
	if e.User != "" {
		addr = e.User + "@" + addr
	}
	if e.Port != 0 {
		addr = fmt.Sprintf("%s:%d", addr, e.Port)
	}
	return addr
}

// EndpointURL 保留原始远程用户、端口和两端顺序，供重建和失败回滚共用。
func EndpointURL(e mutagen.Endpoint) string {
	switch e.Protocol {
	case "local":
		return e.Path
	case "docker":
		return "docker://" + remoteAddress(e) + e.Path
	case "ssh":
		return remoteAddress(e) + ":" + e.Path
	}
	return ""
}
