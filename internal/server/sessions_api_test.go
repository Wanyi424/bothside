package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"bothside/internal/mutagen"
)

type fakeLister struct {
	calls int
	list  []mutagen.Session
	err   error
}

type monitoredLister struct {
	fakeLister
	ready   chan func([]mutagen.Session)
	stopped chan struct{}
}

func (m *monitoredLister) Monitor(ctx context.Context, update func([]mutagen.Session)) error {
	m.ready <- update
	<-ctx.Done()
	close(m.stopped)
	return ctx.Err()
}

func TestSharedSessionMonitor(t *testing.T) {
	m := &monitoredLister{ready: make(chan func([]mutagen.Session)), stopped: make(chan struct{})}
	s := newServerWithLister(t, m)
	sub := s.hub.subscribe()
	defer s.hub.unsubscribe(sub)
	first, second := s.watchSessions(), s.watchSessions()
	update := <-m.ready
	first()
	for status, want := range map[string]string{"connecting-beta": "connecting", "watching": "synced"} {
		update([]mutagen.Session{{Identifier: "demo", Status: status}})
		var snapshot sessionsResponse
		if err := json.Unmarshal(s.hub.take(sub)["sessionState"], &snapshot); err != nil || len(snapshot.Sessions) != 1 || snapshot.Sessions[0].State != want || snapshot.Summary.State != want {
			t.Errorf("会话变化未推送：%v %v", snapshot, err)
		}
		cached, err := s.sessionCache.get(t.Context())
		if err != nil || len(cached) != 1 || cached[0].Status != status || m.calls != 0 {
			t.Error("快照与查询结果不一致")
		}
	}
	second()
	select {
	case <-m.stopped:
	case <-time.After(time.Second):
		t.Fatal("最后一个页面关闭后监视没有停止")
	}
}

func (f *fakeLister) List(context.Context) ([]mutagen.Session, error) {
	f.calls++
	return f.list, f.err
}

func newServerWithLister(t *testing.T, l SessionLister) *Server {
	t.Helper()
	s := newTestServer(t)
	s.opts.Sessions = l
	s.sessionCache = &sessionCache{lister: l}
	return s
}

func TestSessionsListAndCache(t *testing.T) {
	fake := &fakeLister{list: []mutagen.Session{{Identifier: "sync_a", Name: "demo", Status: "watching",
		Alpha: mutagen.Endpoint{Protocol: "local"}, Beta: mutagen.Endpoint{Protocol: "ssh"}}}}
	s := newServerWithLister(t, fake)

	for i := 0; i < 2; i++ {
		rec := s.do(t, false, call{method: "GET", host: localHost, path: "/api/sessions"})
		if rec.Code != http.StatusOK {
			t.Fatalf("状态码 = %d：%s", rec.Code, rec.Body)
		}
		var resp sessionsResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if len(resp.Sessions) != 1 || resp.Sessions[0].StateText != "已同步" {
			t.Errorf("返回内容不对：%+v", resp)
		}
	}
	if fake.calls != 1 {
		t.Errorf("1 秒内的两次请求应只查询一次 Mutagen，实际查询了 %d 次", fake.calls)
	}
}

func TestSessionsNeedLoginRemotely(t *testing.T) {
	s := newServerWithLister(t, &fakeLister{})
	if rec := s.do(t, true, call{method: "GET", host: remoteHost, path: "/api/sessions"}); rec.Code != http.StatusUnauthorized {
		t.Errorf("远程未登录：状态码 = %d，应为 401", rec.Code)
	}
}

func TestSessionsErrors(t *testing.T) {
	s := newTestServer(t) // 没有 Mutagen
	if rec := s.do(t, false, call{method: "GET", host: localHost, path: "/api/sessions"}); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("找不到 Mutagen：状态码 = %d，应为 503", rec.Code)
	}

	s = newServerWithLister(t, &fakeLister{err: errors.New("daemon not running")})
	rec := s.do(t, false, call{method: "GET", host: localHost, path: "/api/sessions"})
	if rec.Code != http.StatusBadGateway {
		t.Errorf("查询失败：状态码 = %d，应为 502", rec.Code)
	}
}
