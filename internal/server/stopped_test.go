package server

import (
	"bothside/internal/config"
	"bothside/internal/mutagen"
	"encoding/json"
	"testing"
)

func TestStoppedServiceKeepsTaskList(t *testing.T) {
	f := &fakeLister{list: []mutagen.Session{{Identifier: "sync_old", Name: "images", Status: "watching", Alpha: mutagen.Endpoint{Protocol: "local", Connected: true, Scanned: true}, Beta: mutagen.Endpoint{Protocol: "local"}}}}
	s := newServerWithLister(t, f)
	list := func() sessionsResponse {
		rec := s.do(t, false, call{method: "GET", host: localHost, path: "/api/sessions"})
		var result sessionsResponse
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil {
			t.Fatal(rec.Code, rec.Body)
		}
		return result
	}
	if len(list().Sessions) != 1 {
		t.Fatal("no active session")
	}
	f.list = nil
	f.err = mutagen.ErrDaemonNotRunning
	s.InvalidateSessions()
	stopped := list()
	if len(stopped.Sessions) != 1 || stopped.Sessions[0].ID != "sync_old" || stopped.Sessions[0].Alpha.Connected || stopped.Sessions[0].Missing {
		t.Fatal(stopped)
	}
	s = newServerWithLister(t, f)
	if err := s.opts.Store.Update(func(c *config.Config) {
		c.Shares = []config.Share{{Name: "images", Alpha: config.Location{DeviceID: "local", Path: `D:\A`}, Beta: config.Location{DeviceID: "local", Path: `D:\B`}}}
	}); err != nil {
		t.Fatal(err)
	}
	cold := list()
	if len(cold.Sessions) != 1 || cold.Sessions[0].Missing || cold.Sessions[0].StateText != "服务已停止" {
		t.Fatal(cold)
	}
}
