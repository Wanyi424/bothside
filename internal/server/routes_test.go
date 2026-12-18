package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bothside/internal/elevated"
	"bothside/internal/i18n"
	"bothside/internal/ops"
	"bothside/internal/system"
)

type fakeSystem struct{ elevated int }

func (f *fakeSystem) User() (system.User, error)       { return system.User{Name: "a"}, nil }
func (f *fakeSystem) RestrictToUser(_, _ string) error { return nil }
func (f *fakeSystem) SSHD() system.Service             { return system.Service{} }
func (f *fakeSystem) Firewall(context.Context) (system.Firewall, error) {
	return system.Firewall{}, nil
}
func (f *fakeSystem) Elevate(context.Context, elevated.Task) (elevated.Result, error) {
	f.elevated++
	return elevated.Result{}, nil
}
func (f *fakeSystem) Autostart() (bool, error) { return false, nil }
func (f *fakeSystem) SetAutostart(bool) error  { return nil }
func (f *fakeSystem) DefaultShell() string     { return "cmd" }
func (f *fakeSystem) OpenFolder(string) error  { return nil }

func loggedInCookie(t *testing.T, s *Server) *http.Cookie {
	t.Helper()
	s.do(t, false, call{method: "PUT", host: localHost, path: "/api/settings/password", body: `{"password":"` + goodPass + `"}`})
	rec := s.do(t, true, call{method: "POST", host: remoteHost, path: "/api/login", body: `{"password":"` + goodPass + `"}`})
	return rec.Result().Cookies()[0]
}

// 会在 Windows 上弹出管理员确认框或打开窗口的操作，只能在本机执行。
func TestLocalOnlyOperations(t *testing.T) {
	s := newTestServer(t)
	sys := &fakeSystem{}
	s.opts.System = sys
	cookie := loggedInCookie(t, s)

	for _, c := range []call{
		{method: "PUT", host: remoteHost, path: "/api/settings/default-shell", body: `{"shell":"powershell"}`, cookie: cookie},
		{method: "POST", host: remoteHost, path: "/api/settings/open-logs", body: `{}`, cookie: cookie},
	} {
		if rec := s.do(t, true, c); rec.Code != http.StatusForbidden {
			t.Errorf("远程 %s：状态码 = %d，应为 403", c.path, rec.Code)
		}
	}
	if sys.elevated != 0 {
		t.Error("远程请求不应触发管理员操作")
	}

	rec := s.do(t, false, call{method: "PUT", host: localHost, path: "/api/settings/default-shell", body: `{"shell":"powershell"}`})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("本机修改默认命令行：状态码 = %d，应为 202", rec.Code)
	}
	waitOpDone(t, s, rec)
	if sys.elevated != 1 {
		t.Errorf("管理员操作次数 = %d，应为 1", sys.elevated)
	}
	if rec := s.do(t, false, call{method: "PUT", host: localHost, path: "/api/settings/default-shell", body: `{"shell":"bash"}`}); rec.Code != http.StatusBadRequest {
		t.Errorf("不支持的命令行：状态码 = %d，应为 400", rec.Code)
	}
}

func TestMissingComponentsExplain(t *testing.T) {
	s := newTestServer(t) // 没有 Mutagen、ssh、向导
	for _, c := range []call{
		{method: "POST", host: localHost, path: "/api/sessions", body: `{}`},
		{method: "POST", host: localHost, path: "/api/daemon/start", body: `{}`},
		{method: "GET", host: localHost, path: "/api/fs/mac"},
		{method: "POST", host: localHost, path: "/api/wizard/check", body: `{}`},
	} {
		rec := s.do(t, false, c)
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "error") {
			t.Errorf("%s %s：状态码 = %d，应为 503 并给出说明", c.method, c.path, rec.Code)
		}
	}
}

func TestPortSetting(t *testing.T) {
	s := newTestServer(t)
	if rec := s.do(t, false, call{method: "PUT", host: localHost, path: "/api/settings/port", body: `{"port":70000}`}); rec.Code != http.StatusBadRequest {
		t.Errorf("无效端口：状态码 = %d，应为 400", rec.Code)
	}
	if rec := s.do(t, false, call{method: "PUT", host: localHost, path: "/api/settings/port", body: `{"port":27821}`}); rec.Code != http.StatusOK {
		t.Fatalf("修改端口：状态码 = %d", rec.Code)
	}
	if got := s.opts.Store.Get().Panel.Port; got != 27821 {
		t.Errorf("端口 = %d，应为 27821", got)
	}
	if s.port != 27820 {
		t.Error("正在使用的端口在重启前不应改变")
	}
	_ = httptest.NewRecorder
}

// waitOpDone 从 202 响应里取出操作编号，等操作结束并返回它的最终状态。
func waitOpDone(t *testing.T, s *Server, rec *httptest.ResponseRecorder) ops.Snapshot {
	t.Helper()
	var resp struct {
		OpID string `json:"opId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.OpID == "" {
		t.Fatalf("响应里没有操作编号：%s", rec.Body.String())
	}
	op, ok := s.opts.Ops.Get(resp.OpID)
	if !ok {
		t.Fatalf("找不到操作 %s", resp.OpID)
	}
	select {
	case <-op.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("操作没有结束")
	}
	snap, _ := op.Snapshot(0)
	return snap
}

// 操作的实时过程：先推送全部内容，结束时发 end；断线重连只补发新的行。
func TestOpEventsStream(t *testing.T) {
	s := newTestServer(t)
	op := s.opts.Ops.Start("test", "测试操作", time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
		op.Step("第一步")
		op.Log(ops.KindStdout, "输出一\n输出二")
		return "完成", nil
	})
	<-op.Done()

	rec := s.do(t, false, call{method: "GET", host: localHost, path: "/api/ops/" + op.ID() + "/events"})
	body := rec.Body.String()
	if rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
	for _, want := range []string{"event: update", "输出一", "输出二", `"status":"succeeded"`, "event: end"} {
		if !strings.Contains(body, want) {
			t.Errorf("推送内容里没有 %q：\n%s", want, body)
		}
	}

	req := httptest.NewRequest("GET", "http://"+localHost+"/api/ops/"+op.ID()+"/events", nil)
	req.Host = localHost
	req.Header.Set("Last-Event-ID", "2")
	again := httptest.NewRecorder()
	s.handler(false).ServeHTTP(again, req)
	if strings.Contains(again.Body.String(), "输出一") || !strings.Contains(again.Body.String(), "输出二") {
		t.Errorf("重连后应只补发第 2 行之后的内容：\n%s", again.Body.String())
	}

	if rec := s.do(t, false, call{method: "GET", host: localHost, path: "/api/ops/nope/events"}); rec.Code != http.StatusNotFound {
		t.Errorf("不存在的操作：状态码 = %d", rec.Code)
	}
}

// 全局推送：连接后先收到已有的最新状态，之后收到新的变化。
func TestGlobalEvents(t *testing.T) {
	s := newTestServer(t)
	pr, pw := io.Pipe()
	req := httptest.NewRequest("GET", "http://"+localHost+"/api/events", nil)
	req.Host = localHost
	go func() {
		s.handler(false).ServeHTTP(&streamRecorder{header: http.Header{}, w: pw}, req)
		pw.Close()
	}()
	resp := struct{ Body io.Reader }{pr}

	lines := make(chan string, 100)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	expect := func(want string) {
		t.Helper()
		timeout := time.After(3 * time.Second)
		for {
			select {
			case l, ok := <-lines:
				if !ok {
					t.Fatalf("连接断开，没有收到 %q", want)
				}
				if strings.Contains(l, want) {
					return
				}
			case <-timeout:
				t.Fatalf("没有收到 %q", want)
			}
		}
	}
	expect("event: ops")
	s.opts.Ops.Start("test", "新的操作", time.Minute, func(ctx context.Context, op *ops.Op) (any, error) { return nil, nil })
	expect("新的操作")

	// 关闭服务时，推送连接要立即结束，不能拖住退出。
	done := make(chan struct{})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.Shutdown(ctx)
		close(done)
	}()
	for range lines {
	}
	<-done
}

func TestHubReplaysCurrentLanguage(t *testing.T) {
	h := newHub()
	h.publishFunc("wizard", func(lang i18n.Lang) any { return lang.T("检测中", "Checking") })
	en := h.subscribe(i18n.En)
	if got := string(h.take(en)["wizard"]); got != `"Checking"` {
		t.Fatalf("initial English step = %s", got)
	}
	h.publish("ops", "old")
	h.unsubscribe(en)
	zh := h.subscribe(i18n.Zh)
	defer h.unsubscribe(zh)
	h.publishFunc("wizard", func(lang i18n.Lang) any { return lang.T("已完成", "Done") })
	h.publish("ops", "current")
	if got := string(h.take(zh)["wizard"]); got != `"已完成"` {
		t.Fatalf("live Chinese step = %s", got)
	}
	en = h.subscribe(i18n.En)
	defer h.unsubscribe(en)
	got := h.take(en)
	if string(got["wizard"]) != `"Done"` || string(got["ops"]) != `"current"` {
		t.Fatalf("stale replay after switching language: %s, %s", got["wizard"], got["ops"])
	}
}

func TestHubKeepsOnlyReplayableEvents(t *testing.T) {
	h := newHub()
	first, second := h.subscribe(), h.subscribe()
	h.publish("sessionWatch", true)
	h.publish("ops", "list")
	h.publish("sessionState", "old")
	h.publish("overview", "current")
	sent := h.take(first)
	h.publish("sessionState", "new")
	if string(sent["sessionState"]) != `"old"` || string(sent["overview"]) != `"current"` {
		t.Fatal("后续更新改写了已经发出的快照")
	}
	for _, sub := range []*subscriber{first, second} {
		if string(h.take(sub)["sessionState"]) != `"new"` {
			t.Fatal("快慢不同的页面都应收到最新快照")
		}
		h.unsubscribe(sub)
	}
	if len(h.latest) != 2 {
		t.Fatal("不应继续保留已经发出的会话和连接检测内容")
	}
	late := h.subscribe()
	defer h.unsubscribe(late)
	if got := h.take(late); len(got) != 2 || string(got["sessionWatch"]) != "true" || string(got["ops"]) != `"list"` {
		t.Fatal("新页面应只收到需要重放的内容")
	}
}

// streamRecorder 把响应直接写进管道，测试可以边写边读（不经过网络）。
type streamRecorder struct {
	header http.Header
	w      io.Writer
}

func (r *streamRecorder) Header() http.Header         { return r.header }
func (r *streamRecorder) Write(b []byte) (int, error) { return r.w.Write(b) }
func (r *streamRecorder) WriteHeader(int)             {}
func (r *streamRecorder) Flush()                      {}
