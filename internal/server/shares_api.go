package server

import (
	"context"
	"net/http"
	"time"

	"bothside/internal/ops"
	"bothside/internal/sessions"
	"bothside/internal/shares"
)

// operationTimeout 是共享目录操作的最长时间。第一次连接 Mac 时 Mutagen 要在 Mac 上安装小助手，比较慢。
const operationTimeout = 5 * time.Minute

func (s *Server) routeSessions(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sessions", s.handleSessions)
	mux.HandleFunc("POST /api/sessions/preflight", s.handlePreflight)
	mux.HandleFunc("POST /api/sessions", s.handleCreateShare)
	mux.HandleFunc("POST /api/sessions/{id}/pause", s.quickAction("id", (*shares.Service).Pause))
	mux.HandleFunc("POST /api/sessions/{id}/resume", s.quickAction("id", (*shares.Service).Resume))
	mux.HandleFunc("POST /api/sessions/{id}/flush", s.quickAction("id", (*shares.Service).Flush))
	mux.HandleFunc("POST /api/sessions/{id}/wait", s.longAction("id", "同步并等待", "Sync and wait", (*shares.Service).FlushWait))
	mux.HandleFunc("POST /api/sessions/{id}/adopt", s.longAction("id", "接管", "Take over", (*shares.Service).Adopt))
	mux.HandleFunc("DELETE /api/sessions/{id}", s.longAction("id", "移除同步", "Remove sync", (*shares.Service).Delete))
	mux.HandleFunc("PUT /api/sessions/{id}/ignores", s.handleUpdateIgnores)
	mux.HandleFunc("POST /api/shares/{name}/recreate", s.longAction("name", "重新创建", "Recreate", (*shares.Service).Recreate))
	mux.HandleFunc("DELETE /api/shares/{name}", s.quickAction("name", (*shares.Service).RemoveMissing))
}

// sharesOrError 返回共享目录服务；找不到 Mutagen 时写好错误响应并返回 nil。
func (s *Server) sharesOrError(w http.ResponseWriter, r *http.Request) *shares.Service {
	if s.opts.Shares == nil {
		writeErr(w, r, http.StatusServiceUnavailable, "找不到内置的 Mutagen，无法操作同步会话。请检查 bothside 安装文件夹里是否有 mutagen.exe。", "Mutagen is missing. Check that mutagen.exe is in the bothside installation folder.")
	}
	return s.opts.Shares
}

func (s *Server) handlePreflight(w http.ResponseWriter, r *http.Request) {
	sv := s.sharesOrError(w, r)
	if sv == nil {
		return
	}
	var req shares.CreateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	check, err := sv.Preflight(ctx, req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, check)
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request) {
	sv := s.sharesOrError(w, r)
	if sv == nil {
		return
	}
	var req shares.CreateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	s.startOp(w, r, "share", "创建同步「"+req.Name+"」", "Create sync “"+req.Name+"”", operationTimeout, func(ctx context.Context, op *ops.Op) (any, error) {
		op.SetShareName(req.Name)
		if err := sv.Create(ctx, req); err != nil {
			return nil, err
		}
		s.opts.Logger.Info("已添加共享目录", "名称", req.Name, "左端", req.Alpha.DeviceID, "右端", req.Beta.DeviceID)
		return map[string]string{"name": req.Name}, nil
	})
}

func (s *Server) handleUpdateIgnores(w http.ResponseWriter, r *http.Request) {
	sv := s.sharesOrError(w, r)
	if sv == nil {
		return
	}
	var req struct {
		IgnoreVCS bool     `json:"ignoreVcs"`
		Ignores   []string `json:"ignores"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	if !s.allowTask(w, r, id) {
		return
	}
	name := s.sessionName(id)
	s.startOp(w, r, "share", "修改「"+name+"」的忽略规则", "Edit ignore rules for “"+name+"”", operationTimeout, func(ctx context.Context, op *ops.Op) (any, error) {
		op.SetShareName(name)
		return nil, sv.UpdateIgnores(ctx, id, req.IgnoreVCS, req.Ignores)
	})
}

// sessionName 返回会话的名称，用于操作标题；找不到时返回编号。
func (s *Server) sessionName(id string) string {
	if s.sessionCache != nil {
		if list, err := s.sessionCache.List(context.Background()); err == nil {
			for _, sess := range list {
				if sess.Identifier == id && sess.Name != "" {
					return sess.Name
				}
			}
		}
	}
	return id
}

// quickAction 是很快就能完成的操作（暂停、恢复、立即同步、移除记录），直接返回结果。
// Mutagen 还接受前缀和名称选择器，面板只操作用户实际选中的完整会话 ID。
func (s *Server) allowTask(w http.ResponseWriter, r *http.Request, id string) bool {
	if s.sessionCache == nil {
		writeErr(w, r, 503, "无法读取同步任务", "Sync sessions could not be read")
		return false
	}
	list, err := s.sessionCache.List(r.Context())
	if err != nil {
		writeError(w, 502, err.Error())
		return false
	}
	for _, v := range list {
		if v.Identifier != id {
			continue
		}
		if isRemote(r) {
			cfg := s.opts.Store.Get()
			_, alpha := sessions.Resolve(v.Alpha, cfg)
			_, beta := sessions.Resolve(v.Beta, cfg)
			if !alpha || !beta {
				writeErr(w, r, 403, "远程面板只能操作已保存连接的任务", "The remote panel can only manage sessions that use saved connections")
				return false
			}
		}
		return true
	}
	writeErr(w, r, 404, "同步任务已不存在", "This sync session no longer exists")
	return false
}

func (s *Server) quickAction(param string, fn func(*shares.Service, context.Context, string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sv := s.sharesOrError(w, r)
		if sv == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		key := r.PathValue(param)
		if param == "id" && !s.allowTask(w, r, key) {
			return
		}
		if err := fn(sv, ctx, key); err != nil {
			s.opts.Logger.Error("同步会话操作失败", "请求", r.Method+" "+r.URL.Path, "错误", err)
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.opts.Logger.Info("同步会话操作完成", "请求", r.Method+" "+r.URL.Path)
		writeOK(w)
	}
}

// longAction 是耗时的操作（删除、接管、重新创建），在后台进行，页面显示过程。
func (s *Server) longAction(param, verb, verbEn string, fn func(*shares.Service, context.Context, string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sv := s.sharesOrError(w, r)
		if sv == nil {
			return
		}
		key := r.PathValue(param)
		if param == "id" && !s.allowTask(w, r, key) {
			return
		}
		name := key
		if param == "id" {
			name = s.sessionName(key)
		}
		s.startOp(w, r, "share", verb+"「"+name+"」", verbEn+" “"+name+"”", operationTimeout, func(ctx context.Context, op *ops.Op) (any, error) {
			op.SetShareName(name)
			return nil, fn(sv, ctx, key)
		})
	}
}
