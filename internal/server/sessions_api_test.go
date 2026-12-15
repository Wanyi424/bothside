package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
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
	fail    chan struct{}
}

func (m *monitoredLister) Monitor(ctx context.Context, update func([]mutagen.Session)) error {
	m.ready <- update
	select {
	case <-ctx.Done():
		close(m.stopped)
		return ctx.Err()
	case <-m.fail:
		return errors.New("监视进程退出")
	}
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
		cached, err := s.SessionReader().List(t.Context())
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

func TestSessionWatchFallbackAndRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &monitoredLister{ready: make(chan func([]mutagen.Session)), stopped: make(chan struct{}), fail: make(chan struct{})}
		m.list = []mutagen.Session{{Identifier: "demo", Status: "watching"}}
		s := newServerWithLister(t, m)
		sub := s.hub.subscribe()
		defer s.hub.unsubscribe(sub)
		stop := s.watchSessions()
		defer stop()
		update := <-m.ready
		read := func(wantCalls int) {
			t.Helper()
			if _, err := s.SessionReader().List(t.Context()); err != nil || m.calls != wantCalls {
				t.Fatalf("List 调用了 %d 次，预期 %d 次，错误 %v", m.calls, wantCalls, err)
			}
		}
		// SSE 已连接，但监视进程还没有返回数据。
		read(1)
		time.Sleep(3 * time.Second)
		read(2)
		update([]mutagen.Session{{Status: "watching"}})
		if string(s.hub.take(sub)["sessionWatch"]) != "true" {
			t.Fatal("首份快照未开启低频核对")
		}
		late := s.hub.subscribe()
		defer s.hub.unsubscribe(late)
		if string(s.hub.take(late)["sessionWatch"]) != "true" {
			t.Fatal("新页面未收到监视状态")
		}
		// 托盘每 10 秒读取，安静期间每 30 秒实际查询一次。
		for _, want := range []int{2, 2, 3} {
			time.Sleep(10 * time.Second)
			read(want)
		}
		s.InvalidateSessions()
		if s.sessionCache.list != nil {
			t.Fatal("缓存失效后仍引用旧的会话列表")
		}
		read(4)

		m.fail <- struct{}{}
		synctest.Wait()
		if string(s.hub.take(sub)["sessionWatch"]) != "false" {
			t.Fatal("监视中断后没有通知页面恢复轮询")
		}
		read(5)
		time.Sleep(3 * time.Second)
		read(6)
		time.Sleep(7 * time.Second)
		update = <-m.ready
		update(nil) // 空列表也是有效快照
		if string(s.hub.take(sub)["sessionWatch"]) != "true" {
			t.Fatal("重连后没有重新启用监视")
		}
		time.Sleep(10 * time.Second)
		read(6)
	})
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
