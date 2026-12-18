package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"bothside/internal/i18n"
	"bothside/internal/ops"
)

func (s *Server) routeOps(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("GET /api/ops", s.handleListOps)
	mux.HandleFunc("GET /api/ops/{id}", s.handleGetOp)
	mux.HandleFunc("GET /api/ops/{id}/events", s.handleOpEvents)
}

// startOp 在后台开始一个操作，立即返回操作编号；页面再通过 /api/ops/{id}/events 看过程。
// 操作不跟随浏览器请求取消：Mutagen 执行到一半被打断，可能留下不完整的状态。
// title 是中文标题；lang 不为空时用 titleEn。操作里的说明文字用页面所选的语言。
func (s *Server) startOp(w http.ResponseWriter, r *http.Request, kind, title, titleEn string, timeout time.Duration, fn ops.Func) {
	lang := i18n.From(r.Context())
	op := s.opts.Ops.StartIn(r.Context(), kind, lang.T(title, titleEn), timeout, func(ctx context.Context, op *ops.Op) (any, error) {
		result, err := fn(ctx, op)
		if kind != "check" {
			s.InvalidateSessions()
		}
		return result, err
	})
	writeJSON(w, http.StatusAccepted, map[string]string{"opId": op.ID()})
}

func (s *Server) publishOps() {
	s.hub.publish("ops", s.opts.Ops.List())
}

func (s *Server) handleListOps(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ops": s.opts.Ops.Search(r.URL.Query().Get("q"))})
}

func (s *Server) findOp(w http.ResponseWriter, r *http.Request) *ops.Op {
	op, ok := s.opts.Ops.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, r, http.StatusNotFound, "找不到这个操作，可能 bothside 重启过，或者它已经太久了", "This activity is no longer available. It may have expired or bothside may have restarted.")
		return nil
	}
	return op
}

func (s *Server) handleGetOp(w http.ResponseWriter, r *http.Request) {
	if op := s.findOp(w, r); op != nil {
		snap, _ := op.Snapshot(0)
		writeJSON(w, http.StatusOK, snap)
	}
}

// handleOpEvents 实时推送一个操作的过程。每条事件包含操作的状态、全部步骤和新增的输出行；
// 断线重连时浏览器带上最后收到的行号（Last-Event-ID），只补发之后的内容。操作结束后发送 end 事件。
func (s *Server) handleOpEvents(w http.ResponseWriter, r *http.Request) {
	op := s.findOp(w, r)
	if op == nil {
		return
	}
	after, _ := strconv.Atoi(r.Header.Get("Last-Event-ID"))
	sse := newSSE(w)
	ticker := time.NewTicker(ssePing)
	defer ticker.Stop()
	for {
		snap, changed := op.Snapshot(after)
		data, _ := json.Marshal(snap)
		if err := sse.send("update", strconv.Itoa(snap.LastSeq), data); err != nil {
			return
		}
		after = snap.LastSeq
		if snap.Status != ops.Running {
			_ = sse.send("end", "", []byte("{}"))
			return
		}
	wait:
		for {
			select {
			case <-changed:
				break wait
			case <-ticker.C:
				if err := sse.ping(); err != nil {
					return
				}
			case <-r.Context().Done():
				return
			case <-s.closing:
				return
			}
		}
		if isRemote(r) && !s.loggedIn(r) {
			return
		}
		// 命令连续输出时，攒 80 毫秒再一起发，减少页面刷新次数。
		select {
		case <-time.After(80 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
	}
}
