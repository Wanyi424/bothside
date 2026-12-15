package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"bothside/internal/config"
)

const (
	localHost  = "127.0.0.1:27820"
	remoteHost = "100.100.1.1:27820"
	goodPass   = "correct horse"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	store, _, err := config.Open(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	s := New(Options{
		Store:       store,
		Static:      fstest.MapFS{"index.html": {Data: []byte("<html></html>")}},
		Version:     "test",
		Hostname:    "LAPTOP-X",
		TailscaleIP: func() (netip.Addr, bool) { return netip.Addr{}, false },
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	// 模拟已经在 Tailscale 地址上监听。
	s.remoteIP = netip.MustParseAddr("100.100.1.1")
	return s
}

type call struct {
	method, host, path, body string
	cookie                   *http.Cookie
	origin                   string
	noJSON                   bool
}

func (s *Server) do(t *testing.T, remote bool, c call) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(c.method, "http://"+c.host+c.path, strings.NewReader(c.body))
	req.Host = c.host
	if c.method != http.MethodGet && !c.noJSON {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.origin != "" {
		req.Header.Set("Origin", c.origin)
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	s.handler(remote).ServeHTTP(rec, req)
	return rec
}

func sessionOf(t *testing.T, rec *httptest.ResponseRecorder) sessionResponse {
	t.Helper()
	var resp sessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("无法解析响应 %q：%v", rec.Body.String(), err)
	}
	return resp
}

func TestLocalAccessNeedsNoLogin(t *testing.T) {
	s := newTestServer(t)
	rec := s.do(t, false, call{method: "GET", host: localHost, path: "/api/session"})
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d", rec.Code)
	}
	resp := sessionOf(t, rec)
	if resp.Remote || !resp.Authenticated || resp.RemoteAccess == nil {
		t.Errorf("本机访问应视为已登录：%+v", resp)
	}
	if resp.RemoteAccess.State != "disabled" {
		t.Errorf("没设密码时远程访问应为 disabled，实际 %q", resp.RemoteAccess.State)
	}
}

func TestNewLoginDropsOnlyExpiredSessions(t *testing.T) {
	store := newSessionStore()
	other := store.create()
	store.tokens["expired"] = time.Now().Add(-time.Minute)
	current := store.create()
	if len(store.tokens) != 2 || !store.valid(other) || !store.valid(current) {
		t.Fatal("新登录时应清理过期凭证并保留其他有效登录")
	}
}

func TestRejectsUnexpectedHost(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		remote bool
		host   string
	}{
		{false, "evil.example:27820"}, // DNS 重绑定
		{false, "127.0.0.1:9999"},     // 端口不对
		{false, remoteHost},           // 本机服务不接受 Tailscale 地址
		{true, localHost},             // 远程服务不接受本机地址
		{true, "laptop-x.evil.com:27820"},
	} {
		rec := s.do(t, tc.remote, call{method: "GET", host: tc.host, path: "/api/session"})
		if rec.Code != http.StatusForbidden {
			t.Errorf("remote=%v host=%s：状态码 = %d，应为 403", tc.remote, tc.host, rec.Code)
		}
	}
	for _, host := range []string{remoteHost, "laptop-x:27820", "laptop-x.tail1234.ts.net:27820"} {
		if rec := s.do(t, true, call{method: "GET", host: host, path: "/api/session"}); rec.Code != http.StatusOK {
			t.Errorf("host=%s：状态码 = %d，应允许", host, rec.Code)
		}
	}
}

func TestStateChangeMustComeFromPanel(t *testing.T) {
	s := newTestServer(t)
	logout := call{method: "POST", host: localHost, path: "/api/logout", body: "{}"}

	noJSON := logout
	noJSON.noJSON = true
	if rec := s.do(t, false, noJSON); rec.Code != http.StatusForbidden {
		t.Errorf("非 JSON 请求：状态码 = %d，应为 403", rec.Code)
	}

	otherSite := logout
	otherSite.origin = "http://evil.example"
	if rec := s.do(t, false, otherSite); rec.Code != http.StatusForbidden {
		t.Errorf("来自其他网站：状态码 = %d，应为 403", rec.Code)
	}

	samePage := logout
	samePage.origin = "http://" + localHost
	if rec := s.do(t, false, samePage); rec.Code != http.StatusOK {
		t.Errorf("来自控制面板：状态码 = %d，应为 200", rec.Code)
	}
}

func TestRemoteLoginFlow(t *testing.T) {
	s := newTestServer(t)

	if resp := sessionOf(t, s.do(t, true, call{method: "GET", host: remoteHost, path: "/api/session"})); resp.Authenticated || resp.RemoteAccess != nil {
		t.Errorf("远程未登录时不应视为已登录：%+v", resp)
	}
	if rec := s.do(t, true, call{method: "PUT", host: remoteHost, path: "/api/settings/password", body: `{"password":"` + goodPass + `"}`}); rec.Code != http.StatusUnauthorized {
		t.Errorf("远程未登录改密码：状态码 = %d，应为 401", rec.Code)
	}
	if rec := s.do(t, true, call{method: "POST", host: remoteHost, path: "/api/login", body: `{"password":"anything"}`}); rec.Code != http.StatusBadRequest {
		t.Errorf("没设密码时登录：状态码 = %d，应为 400", rec.Code)
	}
	if rec := s.do(t, false, call{method: "PUT", host: localHost, path: "/api/settings/password", body: `{"password":"short"}`}); rec.Code != http.StatusBadRequest {
		t.Errorf("密码太短：状态码 = %d，应为 400", rec.Code)
	}
	if rec := s.do(t, false, call{method: "PUT", host: localHost, path: "/api/settings/password", body: `{"password":"` + goodPass + `"}`}); rec.Code != http.StatusOK {
		t.Fatalf("本机设置密码：状态码 = %d，%s", rec.Code, rec.Body)
	}
	if rec := s.do(t, true, call{method: "POST", host: remoteHost, path: "/api/login", body: `{"password":"wrong password"}`}); rec.Code != http.StatusUnauthorized {
		t.Errorf("密码错误：状态码 = %d，应为 401", rec.Code)
	}

	rec := s.do(t, true, call{method: "POST", host: remoteHost, path: "/api/login", body: `{"password":"` + goodPass + `"}`})
	if rec.Code != http.StatusOK {
		t.Fatalf("登录：状态码 = %d", rec.Code)
	}
	cookie := rec.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("登录凭证的 Cookie 属性不安全：%+v", cookie)
	}
	if resp := sessionOf(t, s.do(t, true, call{method: "GET", host: remoteHost, path: "/api/session", cookie: cookie})); !resp.Authenticated {
		t.Error("登录后应视为已登录")
	}

	// 改密码后，旧的登录凭证失效。
	if rec := s.do(t, false, call{method: "PUT", host: localHost, path: "/api/settings/password", body: `{"password":"another password"}`}); rec.Code != http.StatusOK {
		t.Fatalf("改密码：状态码 = %d", rec.Code)
	}
	if resp := sessionOf(t, s.do(t, true, call{method: "GET", host: remoteHost, path: "/api/session", cookie: cookie})); resp.Authenticated {
		t.Error("改密码后旧的登录凭证应失效")
	}
}

func TestServesPageWithoutLogin(t *testing.T) {
	s := newTestServer(t)
	rec := s.do(t, true, call{method: "GET", host: remoteHost, path: "/"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html>") {
		t.Errorf("页面本身不需要登录：状态码 = %d", rec.Code)
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("应禁止其他网站嵌入控制面板")
	}
}
