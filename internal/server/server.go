// Package server 提供控制面板的网页服务：页面文件、接口、登录和访问控制。
//
// 同一套页面和接口在两个地址上提供：
//   - 本机地址 127.0.0.1：总是开启，不需要密码；
//   - Tailscale 地址：设置访问密码后才开启，需要登录。
//
// 访问控制规则见 docs/design.md 第 16.3 节。
package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"bothside/internal/config"
	"bothside/internal/health"
	"bothside/internal/i18n"
	"bothside/internal/ops"
	"bothside/internal/remote"
	"bothside/internal/shares"
	"bothside/internal/system"
	"bothside/internal/wizard"
)

// Options 是创建 Server 需要的参数。
type Options struct {
	Store *config.Store
	// Static 是编译好的页面文件，根目录下应有 index.html。
	Static  fs.FS
	Version string
	// Hostname 是本机的计算机名。Mac 通过 Tailscale 设备名访问时，用它校验访问地址。
	Hostname string
	// TailscaleIP 返回本机当前的 Tailscale 地址；Tailscale 未连接时返回 false。
	TailscaleIP func() (netip.Addr, bool)
	OpenLogin   func(string) error
	Logger      *slog.Logger

	// 以下组件在找不到 Mutagen 或 ssh 程序时为 nil，相关接口会返回说明。

	// Sessions 读取同步会话。
	Sessions SessionLister
	// Shares 执行共享目录的各种操作。
	Shares *shares.Service
	// Daemon 启动和停止 Mutagen 同步服务。
	Daemon DaemonControl
	Files  remote.Files

	// Health 检测整条链路的状态，手动测试时逐项报告结果。
	Health func(ctx context.Context, lister SessionLister, report health.Progress) health.Overview
	// Ops 记录耗时操作的过程，页面实时显示。
	Ops    *ops.Manager
	Wizard *wizard.Wizard
	System system.System
	// ConfigFile、LogDir 显示在设置页上。
	ConfigFile string
	LogDir     string
	Quit       func()
}

// Server 是控制面板的网页服务。
type Server struct {
	opts         Options
	port         int
	sessions     *sessionStore
	sessionCache *sessionCache
	watch        sessionWatch

	devices  deviceRegistry
	overview overviewCache
	hub      *hub

	closing   chan struct{} // 关闭时通知正在推送的连接结束
	closeOnce sync.Once

	mu        sync.Mutex
	local     *http.Server
	remote    *http.Server
	remoteIP  netip.Addr // 正在监听的 Tailscale 地址
	remoteErr string     // 最近一次开启 Tailscale 访问失败的原因
}

// New 创建网页服务。端口取自当前配置，修改端口后要重启 bothside 才生效。
func New(opts Options) *Server {
	if opts.Ops == nil {
		opts.Ops = ops.NewManager(opts.Logger)
	}
	s := &Server{
		opts:     opts,
		port:     opts.Store.Get().Panel.Port,
		sessions: newSessionStore(),
		hub:      newHub(),
		closing:  make(chan struct{}),
	}
	if opts.Sessions != nil {
		s.sessionCache = &sessionCache{lister: opts.Sessions}
	}
	// 在网页服务开始之前接好通知，之后操作和向导的变化都会实时推送给页面。
	opts.Ops.OnChange = s.publishOps
	s.publishOps()
	if opts.Wizard != nil {
		opts.Wizard.Ops = opts.Ops
		opts.Wizard.OnChange = func(wizard.State) { s.publishWizard() }
		s.publishWizard()
	}
	return s
}

// publishWizard 按每种语言的页面分别生成向导状态。
func (s *Server) publishWizard() {
	if s.opts.Wizard == nil {
		return
	}
	s.hub.publishFunc("wizard", func(lang i18n.Lang) any { return s.opts.Wizard.State(lang) })
}

// StartLocal 在 127.0.0.1 上开始提供服务。端口被占用时返回错误。
func (s *Server) StartLocal() error {
	addr := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(s.port))
	ln, err := net.Listen("tcp", addr.String())
	if err != nil {
		return err
	}
	srv := s.newHTTPServer(false)
	s.mu.Lock()
	s.local = srv
	s.mu.Unlock()
	go s.serve(srv, ln, "本机")
	s.opts.Logger.Info("控制面板已在本机开启", "地址", addr.String())
	return nil
}

// RunRemote 负责 Tailscale 地址上的服务，一直运行到 ctx 结束。
// 设置了访问密码、并且 Tailscale 已连接时开启；每 30 秒检查一次，
// Tailscale 断开时关闭，地址变化时换到新地址上。
func (s *Server) RunRemote(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		s.syncRemote()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Shutdown 停止全部网页服务。
func (s *Server) Shutdown(ctx context.Context) {
	// 正在推送的连接不会自己结束，先通知它们，否则 Shutdown 要一直等到超时。
	s.closeOnce.Do(func() { close(s.closing) })
	s.mu.Lock()
	servers := []*http.Server{s.local, s.remote}
	s.mu.Unlock()
	for _, srv := range servers {
		if srv != nil {
			_ = srv.Shutdown(ctx)
		}
	}
}

// syncRemote 让 Tailscale 地址上的服务和当前情况保持一致。
func (s *Server) syncRemote() {
	panel := s.opts.Store.Get().Panel
	passwordSet := !panel.RemoteDisabled && panel.PasswordHash != ""
	var ip netip.Addr
	var ok bool
	if passwordSet && s.opts.TailscaleIP != nil {
		ip, ok = s.opts.TailscaleIP()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.remote != nil {
		if passwordSet && ok && ip == s.remoteIP {
			return
		}
		_ = s.remote.Close()
		s.remote = nil
		s.remoteIP = netip.Addr{}
		s.opts.Logger.Info("已关闭 Tailscale 地址上的控制面板")
	}
	s.remoteErr = ""
	if !passwordSet || !ok {
		return
	}

	addr := netip.AddrPortFrom(ip, uint16(s.port))
	ln, err := net.Listen("tcp", addr.String())
	if err != nil {
		s.remoteErr = err.Error()
		s.opts.Logger.Warn("无法在 Tailscale 地址上开启控制面板", "地址", addr.String(), "错误", err)
		return
	}
	srv := s.newHTTPServer(true)
	s.remote = srv
	s.remoteIP = ip
	go s.serve(srv, ln, "Tailscale")
	s.opts.Logger.Info("控制面板已在 Tailscale 地址上开启", "地址", addr.String())
}

// remoteStatus 是 Tailscale 访问的当前状态，显示在设置页上。
type remoteStatus struct {
	// State 取值：disabled（没设密码，未开启）、waiting（等待 Tailscale 连接）、
	// listening（已开启）、error（开启失败）。
	State string `json:"state"`
	URL   string `json:"url,omitempty"`
	Error string `json:"error,omitempty"`
}

func (s *Server) remoteStatus() remoteStatus {
	panel := s.opts.Store.Get().Panel
	passwordSet := !panel.RemoteDisabled && panel.PasswordHash != ""
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.remote != nil:
		return remoteStatus{State: "listening", URL: fmt.Sprintf("http://%s:%d/", s.remoteIP, s.port)}
	case !passwordSet:
		return remoteStatus{State: "disabled"}
	case s.remoteErr != "":
		return remoteStatus{State: "error", Error: s.remoteErr}
	default:
		return remoteStatus{State: "waiting"}
	}
}

func (s *Server) newHTTPServer(remote bool) *http.Server {
	return &http.Server{
		Handler:           s.handler(remote),
		ReadHeaderTimeout: 10 * time.Second,
	}
}

func (s *Server) serve(srv *http.Server, ln net.Listener, label string) {
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		s.opts.Logger.Error("网页服务异常停止", "位置", label, "错误", err)
	}
}

// handler 组装全部路由。remote 表示这是 Tailscale 地址上的服务。
func (s *Server) handler(remote bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/session", s.handleSession)
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	mux.HandleFunc("PUT /api/settings/password", localOnly(s.handleSetPassword))
	s.routeSessions(mux)
	s.routeFS(mux)
	s.routeOverview(mux)
	s.routeSettings(mux)
	s.routeWizard(mux)
	s.routeDevices(mux)
	s.routeOps(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, r, http.StatusNotFound, "接口不存在", "This API endpoint does not exist")
	})
	mux.Handle("/", s.staticHandler())
	return s.guard(remote, mux)
}

// staticHandler 提供编译好的页面文件。
func (s *Server) staticHandler() http.Handler {
	if s.opts.Static == nil {
		return missingPage()
	}
	if _, err := fs.Stat(s.opts.Static, "index.html"); err != nil {
		return missingPage()
	}
	return http.FileServerFS(s.opts.Static)
}

func missingPage() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, i18n.T(r.Context(), "页面文件没有编译进程序，请用 scripts/build.sh 重新构建。",
			"The web interface is missing. Rebuild bothside with scripts/build.sh."), http.StatusInternalServerError)
	})
}
