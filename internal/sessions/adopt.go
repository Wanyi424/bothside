package sessions

import (
	"fmt"
	"strings"

	"bothside/internal/config"
	"bothside/internal/mutagen"
)

// AdoptBlockReason 判断手动创建的会话能否被 bothside "接管"，不能时返回原因（见 docs/design.md 第 16.4 节）。
// 接管会删除会话再按原样重建，所以只有 bothside 能完整还原的会话才允许接管。
func AdoptBlockReason(s mutagen.Session, cfg config.Config) string {
	switch {
	case s.Name == "":
		return "这个会话没有名称，bothside 无法按原样重建它。"
	case s.Alpha.Protocol != "local" || s.Beta.Protocol != "ssh":
		return "bothside 只能管理\"Windows 本机 ↔ Mac\"的会话，这个会话的两端不是这种组合。"
	case cfg.Mac.SSHAlias == "":
		return "请先完成新手向导：bothside 需要知道怎么连接 Mac。"
	case s.Beta.Host != cfg.Mac.SSHAlias || s.Beta.User != "" || s.Beta.Port != 0:
		return fmt.Sprintf("这个会话连接 Mac 的方式（%s）和向导里配置的不一致（SSH 别名 %s），重建后可能连到别处，所以不能接管。",
			remoteAddress(s.Beta), cfg.Mac.SSHAlias)
	case len(s.UnsupportedSettings) > 0:
		return "这个会话用了 bothside 无法原样还原的设置：" + strings.Join(s.UnsupportedSettings, "、") +
			"。接管后这些设置会丢失，所以不能接管。"
	default:
		return ""
	}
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
