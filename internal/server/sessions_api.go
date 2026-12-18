package server

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/mutagen"
	"bothside/internal/sessions"
)

// SessionLister 读取全部同步会话。
type SessionLister interface {
	List(ctx context.Context) ([]mutagen.Session, error)
}

const (
	// 收到监视进程的首份快照后，空闲时每 30 秒核对一次。没有推送时只合并短时间内的查询。
	sessionCacheTTL = time.Second
	monitorCacheTTL = 30 * time.Second
	listTimeout     = 15 * time.Second
)

// sessionCache 缓存最近一次查询结果。同一时间只运行一个查询，其他请求等它的结果。
type sessionCache struct {
	lister SessionLister

	mu       sync.Mutex
	monitor  context.Context // 提供最新快照的监视进程，退出后立即恢复短缓存
	at       time.Time
	list     []mutagen.Session
	lastGood []mutagen.Session
	err      error
}

// SessionReader 让托盘、面板和自动连接检查共用状态。变更操作和手动测试仍直接查询 Mutagen。
func (s *Server) SessionReader() SessionLister {
	if s.sessionCache == nil {
		return nil
	}
	return s.sessionCache
}

func (c *sessionCache) invalidate() {
	c.mu.Lock()
	c.clearLocked()
	c.mu.Unlock()
}

func (c *sessionCache) clearLocked() {
	c.at, c.list, c.err = time.Time{}, nil, nil
}

func (c *sessionCache) List(ctx context.Context) ([]mutagen.Session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ttl := sessionCacheTTL
	if c.monitor != nil && c.monitor.Err() == nil && c.err == nil {
		ttl = monitorCacheTTL
	}
	if time.Since(c.at) < ttl {
		return c.list, c.err
	}
	listCtx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	list, err := c.lister.List(listCtx)
	// 页面关闭引起的取消不应把托盘或其他页面的状态改成失败。
	if ctx.Err() == nil {
		c.list, c.err, c.at = list, err, time.Now()
		if err == nil {
			c.lastGood = list
		}
	}
	return list, err
}

type sessionsResponse struct {
	Sessions []sessions.View  `json:"sessions"`
	Summary  sessions.Summary `json:"summary"`
}

func (s *Server) sessionState(list []mutagen.Session, lang i18n.Lang) sessionsResponse {
	views := sessions.ViewsIn(list, s.opts.Store.Get(), lang)
	return sessionsResponse{Sessions: views, Summary: sessions.SummarizeIn(views, lang)}
}

// 服务停止时保留最后一份任务，说明文字按语言给出。
func stoppedState(last []mutagen.Session, cfg config.Config, lang i18n.Lang) sessionsResponse {
	views := sessions.ViewsIn(last, cfg, lang)
	for i := range views {
		v := &views[i]
		v.Missing = false
		v.State, v.StateText, v.StateHint = "disconnected",
			lang.T("服务已停止", "Service stopped"),
			lang.T("启动 Mutagen 后继续同步。", "Syncing will resume when Mutagen starts.")
		v.RawStatus = "daemon-stopped"
		v.Alpha.Connected, v.Beta.Connected = false, false
		v.Alpha.Scanned, v.Beta.Scanned = false, false
		v.Alpha.Staging, v.Beta.Staging = nil, nil
	}
	return sessionsResponse{Sessions: views, Summary: sessions.SummarizeIn(views, lang)}
}

type sessionMonitor interface {
	Monitor(context.Context, func([]mutagen.Session)) error
}

// 所有打开的控制面板共用一个监视进程，最后一个页面断开时结束。
type sessionWatch struct {
	mu     sync.Mutex
	users  int
	cancel context.CancelFunc
}

func (s *Server) watchSessions() func() {
	m, ok := s.opts.Sessions.(sessionMonitor)
	if !ok {
		return func() {}
	}
	w := &s.watch
	w.mu.Lock()
	w.users++
	if w.users == 1 {
		ctx, cancel := context.WithCancel(context.Background())
		w.cancel = cancel
		go s.streamSessions(ctx, m)
	}
	w.mu.Unlock()
	return func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.users--
		if w.users == 0 {
			w.cancel()
		}
	}
}

func (s *Server) streamSessions(ctx context.Context, m sessionMonitor) {
	c := s.sessionCache
	for ctx.Err() == nil {
		// 同步服务重启期间由页面的定时查询兜底。
		m.Monitor(ctx, func(list []mutagen.Session) {
			c.mu.Lock()
			defer c.mu.Unlock()
			if ctx.Err() != nil {
				return
			}
			if c.monitor != ctx {
				c.monitor = ctx
				s.hub.publish("sessionWatch", true)
			}
			c.list, c.err, c.at = list, nil, time.Now()
			c.lastGood = list
			s.hub.publishFunc("sessionState", func(lang i18n.Lang) any { return s.sessionState(list, lang) })
		})
		// 浏览器连接可能仍在。旧监视进程退出时不能清除新进程的快照。
		c.mu.Lock()
		if c.monitor == ctx {
			c.monitor = nil
			c.clearLocked()
			s.hub.publish("sessionWatch", false)
		}
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
}

// InvalidateSessions 清空会话列表的缓存，让页面下次刷新时看到最新状态。
func (s *Server) InvalidateSessions() {
	if s.sessionCache != nil {
		s.sessionCache.invalidate()
	}
	s.overview.invalidate()
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	lang := i18n.From(r.Context())
	if s.sessionCache == nil {
		writeErr(w, r, http.StatusServiceUnavailable, "找不到内置的 Mutagen，无法读取同步会话。请检查 bothside 安装文件夹里是否有 mutagen.exe。",
			"Mutagen is missing. Check that mutagen.exe is in the bothside installation folder.")
		return
	}
	list, err := s.sessionCache.List(r.Context())
	if errors.Is(err, mutagen.ErrDaemonNotRunning) {
		// 停止服务不等于会话已删除。保留最后一份任务，冷启动时从保存的目录恢复显示。
		s.sessionCache.mu.Lock()
		last := s.sessionCache.lastGood
		s.sessionCache.mu.Unlock()
		writeJSON(w, http.StatusOK, stoppedState(last, s.opts.Store.Get(), lang))
		return
	}
	if err != nil {
		writeErr(w, r, http.StatusBadGateway, "读取同步会话失败："+err.Error(), "Could not read the sync sessions: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.sessionState(list, lang))
}
