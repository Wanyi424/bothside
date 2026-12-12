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
	// 页面每 2 秒刷新一次，查询结果缓存 1 秒，避免频繁启动 mutagen 进程。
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
	Sessions []sessions.View `json:"sessions"`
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
	writeJSON(w, http.StatusOK, sessionsResponse{Sessions: sessions.Views(list, s.opts.Store.Get())})
}
