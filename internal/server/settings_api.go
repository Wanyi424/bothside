package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"bothside/internal/config"
	"bothside/internal/elevated"
	"bothside/internal/i18n"
	"bothside/internal/ops"
	"bothside/internal/wizard"
)

func (s *Server) routeSettings(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings/port", localOnly(s.handleSetPort))
	mux.HandleFunc("PUT /api/settings/autostart", localOnly(s.handleSetAutostart))
	mux.HandleFunc("PUT /api/settings/default-shell", s.handleSetDefaultShell)
	mux.HandleFunc("POST /api/settings/open-logs", s.handleOpenLogs)
	mux.HandleFunc("PUT /api/settings/remote", localOnly(s.handlePanelAccess))
	mux.HandleFunc("PUT /api/settings/background", localOnly(s.handleBackground))
	mux.HandleFunc("POST /api/exit", localOnly(s.handleExit))
}

type settingsResponse struct {
	Devices       []deviceView   `json:"devices"`
	Tailscale     bool           `json:"tailscale"`
	KeepRunning   bool           `json:"keepRunning"`
	WaitForSync   bool           `json:"waitForSync"`
	RemoteEnabled bool           `json:"remoteEnabled"`
	Mac           config.Mac     `json:"mac"`
	Windows       config.Windows `json:"windows"`
	Port          int            `json:"port"`
	RunningPort   int            `json:"runningPort"`
	Autostart     bool           `json:"autostart"`
	DefaultShell  string         `json:"defaultShell"`
	ConfigFile    string         `json:"configFile"`
	LogDir        string         `json:"logDir"`
	// WindowsSSH 是这台 Windows 的 SSH 服务和防火墙的现状，连接页显示。
	WindowsSSH *wizard.WindowsSSHData `json:"windowsSsh,omitempty"`
	ExePath    string                 `json:"exePath,omitempty"`
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	cfg := s.opts.Store.Get()
	resp := settingsResponse{
		Devices:       s.deviceViews(cfg),
		KeepRunning:   !cfg.StopOnExit,
		WaitForSync:   cfg.WaitForSync,
		RemoteEnabled: !cfg.Panel.RemoteDisabled && cfg.Panel.PasswordHash != "",
		Mac:           cfg.Mac,
		Windows:       cfg.Windows,
		Port:          cfg.Panel.Port,
		RunningPort:   s.port,
		ConfigFile:    s.opts.ConfigFile,
		LogDir:        s.opts.LogDir,
	}
	if s.opts.TailscaleIP != nil {
		_, resp.Tailscale = s.opts.TailscaleIP()
	}
	if s.opts.System != nil {
		resp.Autostart, _ = s.opts.System.Autostart()
		resp.DefaultShell = s.opts.System.DefaultShell()
	}
	if s.opts.Wizard != nil {
		resp.ExePath = s.opts.Wizard.Exe
	}
	if s.opts.Wizard != nil && cfg.Mac.SSHAlias != "" {
		if d, err := s.opts.Wizard.LocalStatus(r.Context()); err == nil {
			resp.WindowsSSH = &d
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSetPort(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port int `json:"port"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.opts.Store.UpdateWithLang(i18n.From(r.Context()), func(c *config.Config) { c.Panel.Port = req.Port }); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.opts.Logger.Info("控制面板端口已修改，重启后生效", "端口", req.Port)
	writeOK(w)
}

func (s *Server) handleSetAutostart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if s.opts.System == nil {
		writeErr(w, r, http.StatusServiceUnavailable, "当前系统不支持", "Not supported on this system")
		return
	}
	if err := s.opts.System.SetAutostart(req.Enabled); err != nil {
		writeError(w, http.StatusInternalServerError, i18n.T(r.Context(), "设置开机自启失败：", "Could not change the startup setting: ")+err.Error())
		return
	}
	if err := s.opts.Store.UpdateWithLang(i18n.From(r.Context()), func(c *config.Config) { c.Autostart = req.Enabled }); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w)
}

// handleSetDefaultShell 修改 Mac 登录这台 Windows 后使用的命令行。需要管理员权限，
// 会在 Windows 上弹出确认框，所以只能在本机操作。
func (s *Server) handleSetDefaultShell(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Shell string `json:"shell"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Shell != "cmd" && req.Shell != "powershell" {
		writeErr(w, r, http.StatusBadRequest, "只能选择 CMD 或 PowerShell", "Choose CMD or PowerShell")
		return
	}
	if isRemote(r) {
		writeErr(w, r, http.StatusForbidden, "这项设置会在 Windows 上弹出管理员确认框，请在 Windows 本机上打开控制面板操作", "Change this setting on the Windows PC running bothside to approve the administrator prompt.")
		return
	}
	if s.opts.System == nil {
		writeErr(w, r, http.StatusServiceUnavailable, "当前系统不支持", "Not supported on this system")
		return
	}
	shellName := map[string]string{"cmd": "CMD", "powershell": "PowerShell"}[req.Shell]
	s.startOp(w, r, "settings", "Mac 登录后使用 "+shellName, "Use "+shellName+" for SSH sessions from the Mac", 5*time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
		op.Step(i18n.T(ctx, "等待你在 Windows 上点「是」（管理员确认）", "Waiting for administrator approval on Windows"))
		result, err := s.opts.System.Elevate(ctx, elevated.Task{DefaultShell: req.Shell, Lang: i18n.From(r.Context())})
		if err != nil {
			return nil, err
		}
		if failed := result.Failed(); len(failed) > 0 {
			var msgs []string
			for _, f := range failed {
				msgs = append(msgs, i18n.F(ctx, "%s：%s", "%s: %s", f.Name, f.Message))
			}
			return nil, errors.New(strings.Join(msgs, i18n.T(ctx, "；", "; ")))
		}
		return nil, nil
	})
}

func (s *Server) handleOpenLogs(w http.ResponseWriter, r *http.Request) {
	if isRemote(r) {
		writeError(w, http.StatusForbidden, i18n.T(r.Context(), "日志文件夹只能在 Windows 本机上打开，位置是：", "Open the log folder on the Windows PC running bothside. The path is ")+s.opts.LogDir)
		return
	}
	if s.opts.System == nil {
		writeErr(w, r, http.StatusServiceUnavailable, "当前系统不支持", "Not supported on this system")
		return
	}
	if err := s.opts.System.OpenFolder(s.opts.LogDir); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w)
}
