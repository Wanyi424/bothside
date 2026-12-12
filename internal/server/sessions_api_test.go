package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"bothside/internal/mutagen"
)

type fakeLister struct {
	calls int
	list  []mutagen.Session
	err   error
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
