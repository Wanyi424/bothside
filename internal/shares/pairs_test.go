package shares

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"bothside/internal/config"
	"bothside/internal/mutagen"
	"bothside/internal/sessions"
)

func loc(id, path string) config.Location { return config.Location{DeviceID: id, Path: path} }
func TestPairModesAndConsent(t *testing.T) {
	for _, mode := range []string{"two-way-safe", "two-way-resolved", "one-way-safe", "one-way-replica"} {
		t.Run(mode, func(t *testing.T) {
			s, m := newService(t, "", nil, fakeFolders{`D:\one`: "full", `D:\two`: "full"})
			req := CreateRequest{Name: "Images", Mode: mode, Alpha: loc("local", "D:/one"), Beta: loc("local", "D:/two")}
			check, err := s.Preflight(t.Context(), req)
			if err != nil || len(check.Errors) != 0 {
				t.Fatal(check, err)
			}
			if len(check.Warnings) > 0 {
				if err := s.Create(t.Context(), req); err == nil || len(m.created) != 0 {
					t.Fatal("unconfirmed create")
				}
			} else if mode != "one-way-safe" {
				t.Fatalf("missing warning for %s", mode)
			}
			req.Confirmed = true
			if err := s.Create(t.Context(), req); err != nil {
				t.Fatal(err)
			}
			if got := m.created[0]; got.Mode != mode || got.Alpha != `D:\one` || got.Beta != `D:\two` {
				t.Fatal(got)
			}
			cfg := s.Store.Get()
			views := sessions.Views(nil, cfg)
			if len(views) != 1 || views[0].Alpha.DeviceID != "local" || views[0].Alpha.Label == views[0].Beta.Label {
				t.Fatal(views)
			}
			if err := s.Recreate(t.Context(), req.Name); err != nil || !reflect.DeepEqual(m.created[0], m.created[1]) {
				t.Fatal(err, m.created)
			}
		})
	}
}
func TestSameDeviceOverlapAndUnknownHost(t *testing.T) {
	s, m := newService(t, "", nil, fakeFolders{`C:\Code`: "full", `c:\Code\part`: "empty"})
	req := CreateRequest{Name: "test", Alpha: loc("local", `C:\Code`), Beta: loc("local", "c:/Code/other/../part")}
	for _, kind := range []string{"overlap", "unknown", "invalid-mode"} {
		if kind == "unknown" {
			req.Beta = loc("not-configured", "/tmp/x")
		}
		if kind == "invalid-mode" {
			req.Beta = loc("local", `D:\other`)
			req.Mode = "bad"
		}
		if err := s.Create(t.Context(), req); err == nil || len(m.created) != 0 {
			t.Fatalf("accepted %s", kind)
		}
	}
}

func TestDevicePathsAndRebuild(t *testing.T) {
	host := config.Device{ID: "lab", OS: "linux", Name: "Build lab", Method: "ssh", Host: "build.invalid", User: "ci", Port: 2222}
	container := config.Device{ID: "box", Name: "Web", OS: "docker", Method: "docker", Host: "node:22", Alias: "web"}
	other := config.Device{ID: "other", Name: "Other", OS: "linux", Method: "ssh", Alias: "prod", Host: "prod.invalid"}
	s, m := newService(t, "", nil, fakeFolders{"/src": "full", "/app": "empty", "/test": "empty"})
	if err := s.Store.Update(func(c *config.Config) { c.Devices = []config.Device{host, container, other} }); err != nil {
		t.Fatal(err)
	}
	req := CreateRequest{Name: "dev", Alpha: loc("lab", "/src"), Beta: loc("box", "/app"), Mode: "one-way-safe"}
	if err := s.Create(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	spec := m.created[0]
	if spec.Alpha != "ci@build.invalid:2222:/src" || spec.Beta != "docker://web/app" {
		t.Fatalf("wrong pair: %+v", spec)
	}
	if err := s.RemoveDevice(t.Context(), "lab"); err == nil {
		t.Fatal("removed a device with saved tasks")
	}
	if err := s.Store.Update(func(c *config.Config) { c.Devices[0].Name = "renamed" }); err != nil {
		t.Fatal(err)
	}
	if err := s.Recreate(t.Context(), "dev"); err != nil || !reflect.DeepEqual(spec, m.created[1]) {
		t.Fatal("rename redirected task", err)
	}
	m.list = []mutagen.Session{{Identifier: "sync_dev", Name: "dev", Labels: spec.Labels, Mode: spec.Mode, Paused: true,
		Alpha: mutagen.Endpoint{Protocol: "ssh", Host: host.Host, Port: host.Port, User: host.User, Path: "/src"},
		Beta:  mutagen.Endpoint{Protocol: "docker", Host: container.Alias, Path: "/app"}}}
	v := sessions.Views(m.list, s.Store.Get())[0]
	if v.Alpha.Label != "renamed" || v.Beta.DeviceID != "box" || v.Beta.OS != "docker" {
		t.Fatal(v)
	}
	if err := s.UpdateIgnores(t.Context(), "sync_dev", true, []string{".cache/"}); err != nil {
		t.Fatal(err)
	}
	if got := m.created[2]; got.Alpha != spec.Alpha || got.Beta != spec.Beta || !got.Paused || got.Mode != spec.Mode {
		t.Fatal(got)
	}
	req = CreateRequest{Name: "test", Alpha: loc("other", "/src"), Beta: loc("other", "/test")}
	check, err := s.Preflight(t.Context(), req)
	if err != nil || len(check.Errors) > 0 {
		t.Fatalf("different machines may use same path: %v %v", check, err)
	}
	req.Beta = loc("box", "/app/sub")
	check, _ = s.Preflight(t.Context(), req)
	if !strings.Contains(strings.Join(check.Errors, ""), "重叠") {
		t.Fatal(check)
	}
	if err := s.RemoveDevice(t.Context(), "other"); err != nil {
		t.Fatal(err)
	}
}

func TestAdoptExternalPair(t *testing.T) {
	session := mutagen.Session{Identifier: "sync_external", Name: "manual", Alpha: mutagen.Endpoint{Protocol: "local", Path: `D:\A`}, Beta: mutagen.Endpoint{Protocol: "local", Path: `D:\B`}, Labels: map[string]string{"example": "one"}}
	s, m := newService(t, "", []mutagen.Session{session}, nil)
	if err := s.Adopt(context.Background(), session.Identifier); err != nil {
		t.Fatal(err)
	}
	if got := m.created[0]; got.Labels["example"] != "one" || got.Beta != session.Beta.Path {
		t.Fatal(got)
	}
}
