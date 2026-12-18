package shares

import (
	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/sessions"
	"context"
	"errors"
	"fmt"
	"slices"
)

// RemoveDevice 和创建、重建使用同一把锁。未运行的配置和命令行会话也要核对。
func (s *Service) RemoveDevice(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.Store.Get()
	d, ok := cfg.Device(id)
	if !ok || d.Method == "local" {
		return errors.New(i18n.T(ctx, "无法移除这台设备", "This device cannot be removed"))
	}
	for _, share := range cfg.Shares {
		a, b := share.Locations()
		if a.DeviceID == id || b.DeviceID == id {
			return fmt.Errorf("%s", i18n.F(ctx, "任务「%s」仍在使用这个连接", "The task \"%s\" still uses this connection", share.Name))
		}
	}
	list, err := s.Mutagen.List(ctx)
	if err != nil {
		return explain(ctx, "核对同步会话", "check sync sessions", err)
	}
	for _, session := range list {
		a, _ := sessions.Resolve(session.Alpha, cfg)
		b, _ := sessions.Resolve(session.Beta, cfg)
		if a.ID == id || b.ID == id {
			return fmt.Errorf("%s", i18n.F(ctx, "同步会话「%s」仍在使用这个连接", "The sync session \"%s\" still uses this connection", session.Name))
		}
	}
	return s.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) {
		if id == config.LegacyMacID {
			c.Mac = config.Mac{}
			c.Windows.MacSideAlias = ""
			c.Windows.MacSideKey = ""
		} else {
			c.Devices = slices.DeleteFunc(c.Devices, func(h config.Device) bool { return h.ID == id })
		}
	})
}
