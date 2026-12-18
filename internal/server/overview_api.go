package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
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

// 全部正常时减少双向 SSH 登录次数，异常时仍按原频率检查恢复情况。
func overviewCacheTTL(v health.Overview) time.Duration {
	if v.Devices.State == "ok" && v.WindowsToMac.State == "ok" && v.MacToWindows.State == "ok" &&
		v.SyncService.State == "ok" && v.Shares != nil && v.Shares.Disconnected == 0 {
		return 2 * time.Minute
	}
	return 30 * time.Second
}

type overviewCache struct {
	auto       sync.Mutex
	mu         sync.Mutex
	at         time.Time
	value      health.Overview
	generation uint64
}

func (c *overviewCache) invalidate() {
	c.mu.Lock()
	c.at = time.Time{}
	c.generation++
	c.mu.Unlock()
}

// 调用方持有 overview.mu，保证缓存更新和推送的顺序一致。
func (s *Server) publishOverview(v health.Overview) {
	if v.CheckedAt.IsZero() {
		v.CheckedAt = time.Now()
	}
	s.overview.value, s.overview.at = v, time.Now()
	s.hub.publish("overview", v)
}

func (s *Server) routeOverview(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/overview", s.handleOverview)
	mux.HandleFunc("POST /api/overview/check", s.handleOverviewCheck)
	mux.HandleFunc("POST /api/daemon/start", localOnly(s.handleDaemon(false)))
	mux.HandleFunc("POST /api/daemon/restart", localOnly(s.handleDaemon(true)))
	mux.HandleFunc("POST /api/daemon/stop", localOnly(s.handleDaemonStop))
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	if s.opts.Health == nil {
		writeError(w, http.StatusServiceUnavailable, "链路检测不可用")
		return
	}
	c := &s.overview
	// 已有手动检测结果时，直接返回，不等较早启动的自动检测。
	c.mu.Lock()
	if c.value.Checking || (r.URL.Query().Get("fresh") != "1" && time.Since(c.at) < overviewCacheTTL(c.value)) {
		value := c.value
		c.mu.Unlock()
		writeJSON(w, http.StatusOK, value)
		return
	}
	requested := time.Now()
	c.mu.Unlock()
	c.auto.Lock()
	defer c.auto.Unlock()
	c.mu.Lock()
	for !c.value.Checking && c.at.Before(requested) {
		generation := c.generation
		c.mu.Unlock()
		v := s.opts.Health(r.Context(), s.SessionReader(), nil)
		if r.Context().Err() != nil {
			return
		}
		c.mu.Lock()
		if generation == c.generation {
			s.publishOverview(v)
		}
	}
	value := c.value
	c.mu.Unlock()
	writeJSON(w, http.StatusOK, value)
}

// handleOverviewCheck 是"测试连接"：按顺序逐项检测，页面实时显示过程。
func (s *Server) handleOverviewCheck(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength != 0 {
		var req struct {
			ID string `json:"id"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		if req.ID != "" {
			s.testDevice(w, r, req.ID)
			return
		}
	}
	if s.opts.Health == nil {
		writeError(w, http.StatusServiceUnavailable, "链路检测不可用")
		return
	}
	c := &s.overview
	c.mu.Lock()
	if c.value.Checking {
		c.mu.Unlock()
		writeError(w, http.StatusConflict, "正在测试连接")
		return
	}
	c.generation++
	s.publishOverview(health.Overview{Checking: true, SetupDone: s.opts.Store.Get().SetupDone()})
	c.mu.Unlock()
	s.startOp(w, "check", "测试连接", 2*time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
		var failures []string
		var v health.Overview
		// 在操作结束通知前发布结果，异常退出时也要解除检测状态。
		defer func() {
			c.mu.Lock()
			if v.CheckedAt.IsZero() {
				c.value = health.Overview{}
				c.at = time.Time{}
			} else {
				s.publishOverview(v)
			}
			c.mu.Unlock()
		}()
		v = s.opts.Health(ctx, s.opts.Sessions, func(partial health.Overview, item health.Item) {
			switch item.State {
			case "ok":
				op.FinishStep(ops.StepDone)
			case "skipped":
				op.FinishStep(ops.StepSkipped)
			default:
				op.FinishStep(ops.StepFailed)
				failures = append(failures, item.Text)
			}
			partial.Checking = true
			c.mu.Lock()
			s.publishOverview(partial)
			c.mu.Unlock()
		})
		if len(failures) > 0 {
			op.SetResult(v)
			return nil, fmt.Errorf("连接检测未通过：%s", strings.Join(failures, "、"))
		}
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
