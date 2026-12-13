package server

import (
	"context"
	"net/http"
	"sync"
	"time"

	"bothside/internal/mutagen"
	"bothside/internal/sessions"
)

// SessionLister 读取全部同步会话。正式运行时就是 *mutagen.Client。
type SessionLister interface {
	List(ctx context.Context) ([]mutagen.Session, error)
}

const (
	// 多个页面同时查询时，避免频繁启动 mutagen 进程。
	sessionCacheTTL = time.Second
	listTimeout     = 15 * time.Second
)

// sessionCache 缓存最近一次查询结果。同一时间只运行一个查询，其他请求等它的结果。
type sessionCache struct {
	lister SessionLister

	mu   sync.Mutex
	at   time.Time
	list []mutagen.Session
	err  error
}

func (c *sessionCache) invalidate() {
	c.mu.Lock()
	c.at = time.Time{}
	c.mu.Unlock()
}

func (c *sessionCache) get(ctx context.Context) ([]mutagen.Session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && time.Since(c.at) < sessionCacheTTL {
		return c.list, c.err
	}
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	c.list, c.err = c.lister.List(ctx)
	c.at = time.Now()
	return c.list, c.err
}

type sessionsResponse struct {
	Sessions []sessions.View  `json:"sessions"`
	Summary  sessions.Summary `json:"summary"`
}

func (s *Server) sessionState(list []mutagen.Session) sessionsResponse {
	views := sessions.Views(list, s.opts.Store.Get())
	return sessionsResponse{Sessions: views, Summary: sessions.Summarize(views)}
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
	for ctx.Err() == nil {
		// 同步服务重启期间由页面的定时查询兜底。
		m.Monitor(ctx, func(list []mutagen.Session) {
			c := s.sessionCache
			c.mu.Lock()
			defer c.mu.Unlock()
			if ctx.Err() != nil {
				return
			}
			c.list, c.err, c.at = list, nil, time.Now()
			s.hub.publish("sessionState", s.sessionState(list))
		})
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
	if s.sessionCache == nil {
		writeError(w, http.StatusServiceUnavailable, "找不到内置的 Mutagen，无法读取同步会话。请检查 bothside 安装文件夹里是否有 mutagen.exe。")
		return
	}
	list, err := s.sessionCache.get(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, "读取同步会话失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.sessionState(list))
}
