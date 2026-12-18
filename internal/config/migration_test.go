package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyPairAndPreferences(t *testing.T) {
	file := filepath.Join(t.TempDir(), "old.yaml")
	original := `version: 1
panel:
  port: 27820
  password_hash: test-hash
mac:
  ssh_alias: old-mac
  tailscale_ip: 100.64.0.2
  user: localuser
windows:
  mac_side_alias: old-win
shares:
  - name: demo
    windows_path: 'D:\docs'
    mac_path: /Users/localuser/docs
    mode: one-way-safe
    ignore_vcs: true
    ignores: ['*.tmp']
`
	if err := os.WriteFile(file, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	s, _, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); string(got) != original {
		t.Fatal("open rewrote configuration")
	}
	old := s.Get()
	if old.StopOnExit || old.WaitForSync || old.Panel.RemoteDisabled {
		t.Fatal(old)
	}
	if err := s.Update(func(c *Config) { c.Mac.DisplayName = "新名称"; c.WaitForSync = true }); err != nil {
		t.Fatal(err)
	}
	saved, readErr := os.ReadFile(file + ".v1.bak")
	if readErr != nil || string(saved) != original {
		t.Fatal("old file not backed up", readErr)
	}
	again, _, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	cfg := again.Get()
	a, b := cfg.Shares[0].Locations()
	d, ok := cfg.Device(b.DeviceID)
	if !ok || cfg.Version != CurrentVersion || cfg.Panel.PasswordHash != "test-hash" || !cfg.WaitForSync || d.Name != "新名称" || d.ReverseAlias != "old-win" || cfg.Shares[0].SyncMode() != "one-way-safe" || d.URL(b.Path) != "old-mac:/Users/localuser/docs" || a.DeviceID != "local" || a.Path != `D:\docs` || cfg.Shares[0].Ignores[0] != "*.tmp" {
		t.Fatalf("bad migration %+v", cfg)
	}
}
