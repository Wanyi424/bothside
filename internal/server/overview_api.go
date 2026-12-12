package server

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"bothside/internal/health"
	"bothside/internal/ops"
)

// DaemonControl 启动和停止 Mutagen 同步服务（正式运行时就是 *mutagen.Client）。
type DaemonControl interface {
	DaemonStart(ctx context.Context) error
	DaemonStop(ctx context.Context) error
}

// 链路检测要登录 Mac 等，比较慢。结果超过 30 秒后，下一次读取时先返回已有的结果，
// 同时在后台重新检测；页面定时读取，就能看到新结果。
const overviewCacheTTL = 30 * time.Second

type overviewCache struct {
	mu         sync.Mutex
	at         time.Time
	value      health.Overview
	refreshing bool
}

func (c *overviewCache) invalidate() {
	c.mu.Lock()
	c.at = time.Time{}
	c.mu.Unlock()
}

func (c *overviewCache) set(v health.Overview) {
	c.mu.Lock()
	c.value, c.at = v, time.Now()
	c.mu.Unlock()
}

func (s *Server) routeOverview(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/overview", s.handleOverview)
	mux.HandleFunc("POST /api/overview/check", s.handleOverviewCheck)
	mux.HandleFunc("POST /api/daemon/start", s.handleDaemon(false))
	mux.HandleFunc("POST /api/daemon/restart", s.handleDaemon(true))
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	if s.opts.Health == nil {
		writeError(w, http.StatusServiceUnavailable, "链路检测不可用")
		return
	}
	c := &s.overview
	c.mu.Lock()
	if c.value.CheckedAt.IsZero() {
		// 第一次读取：没有可返回的结果，只能等检测完成。
		c.mu.Unlock()
		v := s.opts.Health(r.Context(), false)
		c.set(v)
		writeJSON(w, http.StatusOK, v)
		return
	}
	value := c.value
	if time.Since(c.at) > overviewCacheTTL && !c.refreshing {
		c.refreshing = true
		go func() {
			v := s.opts.Health(context.Background(), false)
			c.mu.Lock()
			c.value, c.at, c.refreshing = v, time.Now(), false
			c.mu.Unlock()
		}()
	}
	c.mu.Unlock()
	writeJSON(w, http.StatusOK, value)
}

// handleOverviewCheck 是"测试连接"：按顺序逐项检测，页面实时显示过程。
func (s *Server) handleOverviewCheck(w http.ResponseWriter, r *http.Request) {
	if s.opts.Health == nil {
		writeError(w, http.StatusServiceUnavailable, "链路检测不可用")
		return
	}
	s.startOp(w, "check", "测试连接", 2*time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
		v := s.opts.Health(ctx, true)
		s.overview.set(v)
		return v, nil
	})
}

// handleDaemon 启动同步服务；restart 为 true 时先停止再启动（用内置版本替换正在运行的其他版本）。
func (s *Server) handleDaemon(restart bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.opts.Daemon == nil {
			writeError(w, http.StatusServiceUnavailable, "找不到内置的 Mutagen，请重新安装 bothside")
			return
		}
		title := "启动同步服务"
		if restart {
			title = "用内置版本重启同步服务"
		}
		s.startOp(w, "daemon", title, 2*time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
			if restart {
				op.Step("停止正在运行的同步服务")
				if err := s.opts.Daemon.DaemonStop(ctx); err != nil {
					return nil, fmt.Errorf("停止正在运行的同步服务失败：%w", err)
				}
			}
			op.Step("启动 bothside 内置的同步服务")
			if err := s.opts.Daemon.DaemonStart(ctx); err != nil {
				return nil, fmt.Errorf("启动同步服务失败：%w", err)
			}
			s.overview.invalidate()
			s.opts.Logger.Info("同步服务已启动", "重启", restart)
			return nil, nil
		})
	}
}
