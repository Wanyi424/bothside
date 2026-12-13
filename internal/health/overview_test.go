package health

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"bothside/internal/config"
	"bothside/internal/mutagen"
	"bothside/internal/tailscale"
)

type countingSSH struct {
	fakePinger
	pings, probes int
}

func (s *countingSSH) Ping(context.Context, string) error { s.pings++; return s.toMac }
func (s *countingSSH) Probe(ctx context.Context, via, target string, onMac func()) error {
	s.probes++
	return s.fakePinger.Probe(ctx, via, target, onMac)
}

func TestOneLoginAndIndependentSyncResult(t *testing.T) {
	for _, tc := range []struct {
		name string
		ssh  fakePinger
		want []string
	}{
		{"forward fails", fakePinger{toMac: errors.New("timeout")}, []string{"ok", "error", "skipped", "ok"}},
		{"reverse fails", fakePinger{fromMac: errors.New("timeout")}, []string{"ok", "ok", "error", "ok"}},
		{"both pass", fakePinger{}, []string{"ok", "ok", "ok", "ok"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ssh := &countingSSH{fakePinger: tc.ssh}
			d := Deps{Store: store(t, func(c *config.Config) {
				c.Mac.SSHAlias, c.Mac.TailscaleIP, c.Windows.MacSideAlias = "mac", "100.64.0.2", "win"
			}), SSH: ssh, Tailscale: tsStatus(true), Mutagen: fakeLister{list: []mutagen.Session{{Name: "a", Status: "connecting-beta"}}}}
			var states []string
			o := Check(t.Context(), d, func(o Overview, i Item) {
				states = append(states, i.State)
				if len(states) == 2 && o.MacToWindows.State != "" {
					t.Error("回连尚未执行就出现了检测结果")
				}
			})
			if !reflect.DeepEqual(states, tc.want) || o.Shares == nil || o.Shares.State != "connecting" || ssh.pings != 0 || ssh.probes != 1 {
				t.Fatalf("检查步骤 %v，同步状态 %+v，SSH 调用 %+v", states, o.Shares, ssh)
			}
			bg := Check(t.Context(), d, nil)
			if bg.MacToWindows != o.MacToWindows || bg.WindowsToMac != o.WindowsToMac || ssh.pings != 0 || ssh.probes != 2 {
				t.Error("后台检测与手动检测不一致")
			}
		})
	}
}

type fakeLister struct {
	list []mutagen.Session
	err  error
}

func (f fakeLister) List(context.Context) ([]mutagen.Session, error) { return f.list, f.err }

type fakePinger struct{ toMac, fromMac error }

func (f fakePinger) Ping(context.Context, string) error { return f.toMac }
func (f fakePinger) Probe(_ context.Context, _, _ string, onMac func()) error {
	if f.toMac != nil {
		return f.toMac
	}
	onMac()
	return f.fromMac
}

func store(t *testing.T, fn func(*config.Config)) *config.Store {
	t.Helper()
	s, _, err := config.Open(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if fn != nil {
		if err := s.Update(fn); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func tsStatus(macOnline bool) func(context.Context) (tailscale.Status, error) {
	return func(context.Context) (tailscale.Status, error) {
		return tailscale.Status{
			BackendState: "Running",
			Self:         tailscale.Peer{DNSName: "laptop.tail.ts.net.", TailscaleIPs: []string{"100.64.0.1"}},
			Peer:         map[string]tailscale.Peer{"k": {DNSName: "mac.tail.ts.net.", OS: "macOS", Online: macOnline, TailscaleIPs: []string{"100.64.0.2"}}},
		}, nil
	}
}

func TestNotConfigured(t *testing.T) {
	o := Check(context.Background(), Deps{Store: store(t, nil), Mutagen: fakeLister{}, SSH: fakePinger{}, Tailscale: tsStatus(true)}, nil)
	if o.SetupDone || o.WindowsToMac.State != "unconfigured" || o.MacToWindows.State != "unconfigured" || o.Devices.State != "unconfigured" {
		t.Errorf("没完成向导时应显示\"还没有配置\"：%+v", o)
	}
	if o.SyncService.State != "ok" || o.Shares == nil {
		t.Errorf("同步服务应正常：%+v", o.SyncService)
	}
}

func TestAllGood(t *testing.T) {
	cfg := func(c *config.Config) {
		c.Mac.SSHAlias, c.Mac.TailscaleIP, c.Windows.MacSideAlias = "mac-dev", "100.64.0.2", "bothside-win"
	}
	conflicted := mutagen.Session{Identifier: "a", Name: "a", Status: "watching", Conflicts: []mutagen.Conflict{{Root: "x"}}}
	o := Check(context.Background(), Deps{
		Store: store(t, cfg), Mutagen: fakeLister{list: []mutagen.Session{conflicted}},
		SSH: fakePinger{}, Tailscale: tsStatus(true),
	}, func(Overview, Item) {})
	if !o.SetupDone || o.WindowsToMac.State != "ok" || o.MacToWindows.State != "ok" || o.Devices.State != "ok" {
		t.Errorf("各项都应正常：%+v", o)
	}
	if o.Shares.Total != 1 || o.Shares.Conflicts != 1 {
		t.Errorf("共享目录概况不对：%+v", o.Shares)
	}
}

func TestProblems(t *testing.T) {
	cfg := func(c *config.Config) {
		c.Mac.SSHAlias, c.Mac.TailscaleIP, c.Windows.MacSideAlias = "mac-dev", "100.64.0.2", "bothside-win"
	}
	o := Check(context.Background(), Deps{
		Store:     store(t, cfg),
		Mutagen:   fakeLister{err: errors.Join(mutagen.ErrDaemonNotRunning, errors.New("x"))},
		SSH:       fakePinger{toMac: errors.New("连接超时"), fromMac: errors.New("x")},
		Tailscale: tsStatus(false),
	}, nil)
	if o.SyncService.Action != "start-daemon" || o.Shares != nil {
		t.Errorf("同步服务没运行时应提供\"启动\"按钮：%+v", o.SyncService)
	}
	if o.WindowsToMac.State != "error" || o.Devices.State != "warning" || o.Devices.Text != "Mac 不在线" {
		t.Errorf("应显示连接问题：%+v / %+v", o.WindowsToMac, o.Devices)
	}

	o = Check(context.Background(), Deps{Store: store(t, cfg), Mutagen: fakeLister{err: errors.Join(mutagen.ErrVersionMismatch, errors.New("x"))},
		SSH: fakePinger{}, Tailscale: func(context.Context) (tailscale.Status, error) { return tailscale.Status{}, tailscale.ErrNotInstalled }}, nil)
	if o.SyncService.Action != "restart-daemon" || o.Devices.Text != "没有找到 Tailscale" {
		t.Errorf("版本不一致和没装 Tailscale 的提示不对：%+v / %+v", o.SyncService, o.Devices)
	}
}
