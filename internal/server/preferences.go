package server

import (
	"bothside/internal/config"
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
		writeError(w, 400, "请选择是否允许远程访问")
		return
	}
	if *req.Enabled && s.opts.Store.Get().Panel.PasswordHash == "" {
		writeError(w, 400, "请先设置访问密码")
		return
	}
	if err := s.opts.Store.Update(func(c *config.Config) { c.Panel.RemoteDisabled = !*req.Enabled }); err != nil {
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
	if err := s.opts.Store.Update(func(c *config.Config) {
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
		writeError(w, 503, "找不到 Mutagen")
		return
	}
	s.startOp(w, "daemon", "停止同步服务", 2*time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
		op.Step("停止 Mutagen，保留会话和文件")
		return nil, s.opts.Daemon.DaemonStop(ctx)
	})
}
func (s *Server) handleExit(w http.ResponseWriter, r *http.Request) {
	if s.opts.Quit == nil {
		writeError(w, 503, "请从托盘菜单退出")
		return
	}
	writeOK(w)
	s.opts.Quit()
}
