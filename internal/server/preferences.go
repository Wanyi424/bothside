package server

import (
	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/ops"
	"context"
	"net/http"
	"time"
)

func (s *Server) handlePanelAccess(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Enabled == nil {
		writeErr(w, r, 400, "请选择是否允许远程访问", "Choose whether to allow remote access")
		return
	}
	if *req.Enabled && s.opts.Store.Get().Panel.PasswordHash == "" {
		writeErr(w, r, 400, "请先设置访问密码", "Set an access password first")
		return
	}
	if err := s.opts.Store.UpdateWithLang(i18n.From(r.Context()), func(c *config.Config) { c.Panel.RemoteDisabled = !*req.Enabled }); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	if !*req.Enabled {
		s.sessions.clear()
	}
	s.syncRemote()
	writeOK(w)
}
func (s *Server) handleBackground(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Keep *bool `json:"keepRunning"`
		Wait *bool `json:"waitForSync"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.opts.Store.UpdateWithLang(i18n.From(r.Context()), func(c *config.Config) {
		if req.Keep != nil {
			c.StopOnExit = !*req.Keep
		}
		if req.Wait != nil {
			c.WaitForSync = *req.Wait
		}
	}); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeOK(w)
}
func (s *Server) handleDaemonStop(w http.ResponseWriter, r *http.Request) {
	if s.opts.Daemon == nil {
		writeErr(w, r, 503, "找不到 Mutagen", "Mutagen could not be found")
		return
	}
	s.startOp(w, r, "daemon", "停止同步服务", "Stop sync service", 2*time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
		op.Step(i18n.T(ctx, "停止 Mutagen，保留会话和文件", "Stopping Mutagen without removing sessions or files"))
		return nil, s.opts.Daemon.DaemonStop(ctx)
	})
}
func (s *Server) handleExit(w http.ResponseWriter, r *http.Request) {
	if s.opts.Quit == nil {
		writeErr(w, r, 503, "请从托盘菜单退出", "Quit bothside from the system tray.")
		return
	}
	writeOK(w)
	s.opts.Quit()
}
