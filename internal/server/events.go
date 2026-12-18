package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"bothside/internal/i18n"
)

// 页面通过 Server-Sent Events（浏览器自带的 EventSource）实时接收两类推送：
//   - GET /api/events：操作列表、向导状态、连接检测和共享目录；
//   - GET /api/ops/{id}/events：某个操作的实时过程。

// hub 保存新页面需要的初始内容，并通知正在连接的页面。只推送"最新状态"，
// 页面来不及接收的中间状态直接被新状态取代，发布方永远不会被慢的页面卡住。
//
// 内容随页面语言变化的推送（比如同步状态里的说明文字）用 publishFunc 发布：
// 同一种语言的页面共用一份 JSON。
type hub struct {
	mu     sync.Mutex
	latest map[string]map[i18n.Lang][]byte // 每类推送的最新内容，按语言分开
	subs   map[*subscriber]struct{}
}

type subscriber struct {
	lang    i18n.Lang
	notify  chan struct{}
	pending map[string][]byte // 各页面共享同一份 JSON，只保留每类还没发出的最新内容
}

func newHub() *hub {
	return &hub{latest: map[string]map[i18n.Lang][]byte{}, subs: map[*subscriber]struct{}{}}
}

// publish 更新某类推送的最新内容，内容不随语言变化。
func (h *hub) publish(kind string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.deliver(kind, map[i18n.Lang][]byte{i18n.Zh: data, i18n.En: data})
}

// publishFunc 更新某类推送，内容由 render 按页面语言生成。
func (h *hub) publishFunc(kind string, render func(i18n.Lang) any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	langs := map[i18n.Lang]bool{}
	for s := range h.subs {
		langs[s.lang] = true
	}
	// 向导状态会重放给后来打开的页面，切换语言时也要拿到最新的步骤。
	if kind == "wizard" {
		langs[i18n.Zh], langs[i18n.En] = true, true
	}
	data := make(map[i18n.Lang][]byte, len(langs))
	for lang := range langs {
		b, err := json.Marshal(render(lang))
		if err != nil {
			return
		}
		data[lang] = b
	}
	h.deliver(kind, data)
}

// 调用时持有锁。页面在首次加载和重连时会主动获取会话、概览和设置。
func (h *hub) deliver(kind string, data map[i18n.Lang][]byte) {
	if kind != "sessionState" && kind != "overview" && kind != "settingsChanged" {
		h.latest[kind] = data
	}
	for s := range h.subs {
		s.pending[kind] = data[s.lang]
		select {
		case s.notify <- struct{}{}:
		default:
		}
	}
}

// subscribe 开始接收推送，说明文字用 lang；已有的最新内容会先全部发一次。
func (h *hub) subscribe(langs ...i18n.Lang) *subscriber {
	lang := i18n.Zh
	if len(langs) > 0 {
		lang = langs[0]
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	pending := map[string][]byte{}
	for kind, byLang := range h.latest {
		if data, ok := byLang[lang]; ok {
			pending[kind] = data
		}
	}
	s := &subscriber{lang: lang, notify: make(chan struct{}, 1), pending: pending}
	s.notify <- struct{}{}
	h.subs[s] = struct{}{}
	return s
}

func (h *hub) unsubscribe(s *subscriber) {
	h.mu.Lock()
	delete(h.subs, s)
	h.mu.Unlock()
}

// take 取出还没发出的内容。
func (h *hub) take(s *subscriber) map[string][]byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := s.pending
	s.pending = make(map[string][]byte)
	return out
}

// sseWriter 按 Server-Sent Events 的格式写响应。
type sseWriter struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

func newSSE(w http.ResponseWriter) *sseWriter {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	return &sseWriter{w: w, rc: http.NewResponseController(w)}
}

// send 发送一条事件。id 不为空时浏览器断线重连会带上它（Last-Event-ID）。
func (s *sseWriter) send(event, id string, data []byte) error {
	if id != "" {
		if _, err := fmt.Fprintf(s.w, "id: %s\n", id); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: ", event); err != nil {
		return err
	}
	// 直接写入现成的 JSON，避免格式化时再复制整份终端日志。
	if _, err := s.w.Write(data); err != nil {
		return err
	}
	if _, err := fmt.Fprint(s.w, "\n\n"); err != nil {
		return err
	}
	return s.rc.Flush()
}

// ping 发一行注释，保持连接，也让服务端及时发现页面已经关闭。
func (s *sseWriter) ping() error {
	if _, err := fmt.Fprint(s.w, ": ping\n\n"); err != nil {
		return err
	}
	return s.rc.Flush()
}

const ssePing = 20 * time.Second

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	sub := s.hub.subscribe(i18n.From(r.Context()))
	defer s.hub.unsubscribe(sub)
	unwatch := s.watchSessions()
	defer unwatch()
	sse := newSSE(w)
	ticker := time.NewTicker(ssePing)
	defer ticker.Stop()
	for {
		select {
		case <-sub.notify:
			for kind, data := range s.hub.take(sub) {
				if err := sse.send(kind, "", data); err != nil {
					return
				}
			}
		case <-ticker.C:
			if err := sse.ping(); err != nil {
				return
			}
		case <-r.Context().Done():
			return
		case <-s.closing:
			return
		}
		// 远程访问时，退出登录或修改密码后立即断开。
		if isRemote(r) && !s.loggedIn(r) {
			return
		}
	}
}
