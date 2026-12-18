package server

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"bothside/internal/health"
	"bothside/internal/i18n"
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

// overviewEntry 是某一种语言的检测结果。各语言分别缓存，互不影响。
type overviewEntry struct {
	at    time.Time
	value health.Overview
}

type overviewCache struct {
	auto sync.Mutex
	mu   sync.Mutex
	m    map[i18n.Lang]*overviewEntry
	// generation 在缓存失效时递增，用来丢弃失效之前开始、尚未完成的检测。
	generation uint64
}

func (c *overviewCache) entry(lang i18n.Lang) *overviewEntry {
	if c.m == nil {
		c.m = map[i18n.Lang]*overviewEntry{}
	}
	e := c.m[lang]
	if e == nil {
		e = &overviewEntry{}
		c.m[lang] = e
	}
	return e
}

func (c *overviewCache) invalidate() {
	c.mu.Lock()
	c.m = map[i18n.Lang]*overviewEntry{}
	c.generation++
	c.mu.Unlock()
}

// 调用方持有 overview.mu，保证缓存更新和推送的顺序一致。
// 结果记在 lang 的缓存里；其他语言的页面收到的是它们自己语言的缓存，只跟随检测状态。
func (s *Server) publishOverview(v health.Overview, lang i18n.Lang) {
	if v.CheckedAt.IsZero() {
		v.CheckedAt = time.Now()
	}
	e := s.overview.entry(lang)
	e.value, e.at = v, time.Now()
	s.hub.publishFunc("overview", func(l i18n.Lang) any {
		if l == lang {
			return v
		}
		own := s.overview.entry(l).value
		own.Checking, own.SetupDone = v.Checking, v.SetupDone
		return own
	})
}

func (s *Server) routeOverview(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/overview", s.handleOverview)
	mux.HandleFunc("POST /api/overview/check", s.handleOverviewCheck)
	mux.HandleFunc("POST /api/daemon/start", localOnly(s.handleDaemon(false)))
	mux.HandleFunc("POST /api/daemon/restart", localOnly(s.handleDaemon(true)))
	mux.HandleFunc("POST /api/daemon/stop", localOnly(s.handleDaemonStop))
}

// anyChecking 判断是否有检测正在进行，不论语言。
func (c *overviewCache) anyChecking() bool {
	for _, e := range c.m {
		if e.value.Checking {
			return true
		}
	}
	return false
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	if s.opts.Health == nil {
		writeErr(w, r, http.StatusServiceUnavailable, "链路检测不可用", "Connection checks are unavailable")
		return
	}
	lang := i18n.From(r.Context())
	c := &s.overview
	// 已有手动检测结果时，直接返回，不等较早启动的自动检测。
	c.mu.Lock()
	e := c.entry(lang)
	if c.anyChecking() || (r.URL.Query().Get("fresh") != "1" && time.Since(e.at) < overviewCacheTTL(e.value)) {
		value := e.value
		c.mu.Unlock()
		writeJSON(w, http.StatusOK, value)
		return
	}
	requested := time.Now()
	c.mu.Unlock()
	c.auto.Lock()
	defer c.auto.Unlock()
	c.mu.Lock()
	for {
		e = c.entry(lang)
		if c.anyChecking() || !e.at.Before(requested) {
			break
		}
		generation := c.generation
		c.mu.Unlock()
		v := s.opts.Health(i18n.With(r.Context(), lang), s.SessionReader(), nil)
		if r.Context().Err() != nil {
			return
		}
		c.mu.Lock()
		if generation == c.generation {
			s.publishOverview(v, lang)
		}
	}
	value := e.value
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
		writeErr(w, r, http.StatusServiceUnavailable, "链路检测不可用", "Connection checks are unavailable")
		return
	}
	c := &s.overview
	c.mu.Lock()
	if c.anyChecking() {
		c.mu.Unlock()
		writeErr(w, r, http.StatusConflict, "正在测试连接", "A connection test is already running")
		return
	}
	c.generation++
	s.publishOverview(health.Overview{Checking: true, SetupDone: s.opts.Store.Get().SetupDone()}, i18n.From(r.Context()))
	c.mu.Unlock()
	s.startOp(w, r, "check", "测试连接", "Test connection", 2*time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
		var failures []string
		var v health.Overview
		lang := i18n.From(ctx)
		// 在操作结束通知前发布结果，异常退出时也要解除检测状态。
		defer func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			if v.CheckedAt.IsZero() {
				c.entry(lang).value, c.entry(lang).at = health.Overview{}, time.Time{}
				return
			}
			s.publishOverview(v, lang)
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
			s.publishOverview(partial, lang)
			c.mu.Unlock()
		})
		if len(failures) > 0 {
			op.SetResult(v)
			return nil, fmt.Errorf("%s%s", lang.T("连接检测未通过：", "The connection test failed: "), lang.Join(failures))
		}
		return v, nil
	})
}

// handleDaemon 启动同步服务；restart 为 true 时先停止再启动（用内置版本替换正在运行的其他版本）。
func (s *Server) handleDaemon(restart bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.opts.Daemon == nil {
			writeErr(w, r, http.StatusServiceUnavailable, "找不到内置的 Mutagen，请重新安装 bothside", "Mutagen is missing. Reinstall bothside.")
			return
		}
		title, titleEn := "启动同步服务", "Start sync service"
		if restart {
			title, titleEn = "用内置版本重启同步服务", "Restart sync service with bundled Mutagen"
		}
		s.startOp(w, r, "daemon", title, titleEn, 2*time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
			if restart {
				op.Step(i18n.T(ctx, "停止正在运行的同步服务", "Stopping the sync service"))
				if err := s.opts.Daemon.DaemonStop(ctx); err != nil {
					return nil, fmt.Errorf(i18n.T(ctx, "停止正在运行的同步服务失败：%w", "Could not stop the sync service: %w"), err)
				}
			}
			op.Step(i18n.T(ctx, "启动 bothside 内置的同步服务", "Starting the bundled version of Mutagen"))
			if err := s.opts.Daemon.DaemonStart(ctx); err != nil {
				return nil, fmt.Errorf(i18n.T(ctx, "启动同步服务失败：%w", "Could not start the sync service: %w"), err)
			}
			s.overview.invalidate()
			s.opts.Logger.Info("同步服务已启动", "重启", restart)
			return nil, nil
		})
	}
}
