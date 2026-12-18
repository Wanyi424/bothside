package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bothside/internal/config"
	"bothside/internal/mutagen"
	"bothside/internal/ops"
	"bothside/internal/shares"
	"bothside/internal/system"
)

type testSync struct {
	*fakeLister
	shares.Mutagen
	paused string
}

func (m *testSync) List(ctx context.Context) ([]mutagen.Session, error) {
	return m.fakeLister.List(ctx)
}
func (m *testSync) Pause(_ context.Context, id string) error { m.paused = id; return nil }

func TestAuthenticatedRemoteAccess(t *testing.T) {
	f := &testSync{fakeLister: &fakeLister{list: []mutagen.Session{
		{Identifier: "sync_ok", Alpha: mutagen.Endpoint{Protocol: "local"}, Beta: mutagen.Endpoint{Protocol: "ssh", Host: "configured"}},
		{Identifier: "sync_other", Alpha: mutagen.Endpoint{Protocol: "local"}, Beta: mutagen.Endpoint{Protocol: "ssh", Host: "unknown"}},
	}}}
	s := newServerWithLister(t, f)
	s.opts.Shares = &shares.Service{Store: s.opts.Store, Mutagen: f}
	if err := s.opts.Store.Update(func(c *config.Config) {
		c.Devices = []config.Device{{ID: "d1", Name: "A", OS: "linux", Method: "ssh", Alias: "configured"}}
	}); err != nil {
		t.Fatal(err)
	}
	cookie := loggedInCookie(t, s)
	request := func(method, path, body string, want int) {
		t.Helper()
		rec := s.do(t, true, call{method: method, host: remoteHost, path: "/api/" + path, body: body, cookie: cookie})
		if rec.Code != want {
			t.Fatalf("%s %s got %d: %s", method, path, rec.Code, rec.Body)
		}
	}
	for method, paths := range map[string][]string{
		"GET":    {"hosts/catalog"},
		"POST":   {"hosts", "hosts/fingerprint", "hosts/tailscale", "wizard/check", "wizard/win-to-mac/run", "daemon/stop", "daemon/restart", "daemon/start", "exit", "sessions/sync_other/pause"},
		"PUT":    {"hosts/d1/reverse", "settings/password", "settings/remote", "settings/background", "settings/port", "settings/autostart"},
		"DELETE": {"hosts/d1"},
	} {
		for _, p := range paths {
			request(method, p, "{}", http.StatusForbidden)
		}
	}
	request("GET", "settings", "", 200)
	request("GET", "sessions", "", 200)
	request("POST", "sessions/sync_ok/pause", "{}", 200)
	if f.paused != "sync_ok" {
		t.Fatal(f.paused)
	}
	request("POST", "sessions/--all/pause", "{}", 404)
	request("POST", "overview/check", `{"id":"local"}`, 202)
	for _, summary := range s.opts.Ops.List() {
		op, _ := s.opts.Ops.Get(summary.ID)
		select {
		case <-op.Done():
		case <-time.After(5 * time.Second):
			t.Fatal("check timeout")
		}
		snap, _ := op.Snapshot(0)
		if snap.DeviceID != "local" || snap.Status != ops.Succeeded {
			t.Fatalf("check: %+v", snap)
		}
	}
	request("POST", "overview/check", `{"id":"invented"}`, 404)
}

type sshHome struct {
	fakeSystem
	dir string
}

func (s sshHome) User() (system.User, error) { return system.User{Home: s.dir, Name: "demo"}, nil }

func TestDeviceCatalogAndRename(t *testing.T) {
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".ssh"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte("Host server\n HostName server.invalid\n Port 2277\n User dev\nHost *\n ServerAliveInterval 10\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dev := config.Device{ID: "saved", Alias: "server", User: "dev", Host: "server.invalid", Port: 2277, OS: "linux", Name: "server", Method: "ssh"}
	s := newTestServer(t)
	s.opts.System = &sshHome{dir: home}
	if err := s.opts.Store.Update(func(c *config.Config) { c.Devices = []config.Device{dev} }); err != nil {
		t.Fatal(err)
	}
	rec := s.do(t, false, call{method: "GET", host: localHost, path: "/api/hosts/catalog?method=ssh"})
	var catalog map[string][]deviceView
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil || len(catalog["ssh"]) != 1 || catalog["ssh"][0].Device != dev {
		t.Fatalf("catalog %s", rec.Body)
	}
	rec = s.do(t, false, call{method: "POST", host: localHost, path: "/api/hosts", body: `{"id":"saved","name":"新名称","host":"changed.invalid","alias":"new"}`})
	if rec.Code != 202 {
		t.Fatal(rec.Body)
	}
	op, _ := s.opts.Ops.Get(s.opts.Ops.List()[0].ID)
	<-op.Done()
	dev.Name = "新名称"
	if got, _ := s.opts.Store.Get().Device("saved"); got != dev {
		t.Fatalf("rename changed connection %+v", got)
	}
}
