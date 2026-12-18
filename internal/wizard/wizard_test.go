package wizard

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"bothside/internal/config"
	"bothside/internal/elevated"
	"bothside/internal/i18n"
	"bothside/internal/ops"
	"bothside/internal/system"
	"bothside/internal/tailscale"
)

type fakeSystem struct{}

func (fakeSystem) User() (system.User, error)       { return system.User{Name: "me", Home: "/tmp"}, nil }
func (fakeSystem) RestrictToUser(_, _ string) error { return nil }
func (fakeSystem) SSHD() system.Service             { return system.Service{} }
func (fakeSystem) Firewall(context.Context) (system.Firewall, error) {
	return system.Firewall{}, nil
}
func (fakeSystem) Elevate(context.Context, elevated.Task) (elevated.Result, error) {
	return elevated.Result{}, nil
}
func (fakeSystem) Autostart() (bool, error) { return false, nil }
func (fakeSystem) SetAutostart(bool) error  { return nil }
func (fakeSystem) DefaultShell() string     { return "cmd" }
func (fakeSystem) OpenFolder(string) error  { return nil }

func newWizard(t *testing.T, ts func(context.Context) (tailscale.Status, error)) *Wizard {
	t.Helper()
	store, _, err := config.Open(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return &Wizard{Store: store, Tailscale: ts, System: fakeSystem{}, Ops: ops.NewManager(nil)}
}

func waitOp(t *testing.T, op *ops.Op) {
	t.Helper()
	select {
	case <-op.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("操作没有结束")
	}
}

func statuses(w *Wizard) map[string]string {
	m := map[string]string{}
	for _, s := range w.State(i18n.Zh).Steps {
		m[s.ID] = s.Status
	}
	return m
}

func running() (tailscale.Status, error) {
	return tailscale.Status{BackendState: "Running"}, nil
}

// 检测遇到第一个没完成的步骤就停下，后面的步骤标为"等前一项完成"，不再白白等待。
func TestCheckStopsAtFirstPendingStep(t *testing.T) {
	w := newWizard(t, func(context.Context) (tailscale.Status, error) { return running() })
	op, err := w.StartCheck(StepPassword, i18n.Zh)
	if err != nil {
		t.Fatal(err)
	}
	waitOp(t, op)
	st := statuses(w)
	if st[StepPassword] != StatusTodo {
		t.Fatalf("密码：%s", st[StepPassword])
	}
	for _, s := range Steps[1:] {
		if st[s.ID] != StatusWaiting {
			t.Fatalf("%s：%s，应为 waiting", s.ID, st[s.ID])
		}
	}
	if got := w.State(i18n.Zh); got.Busy || got.OpID != op.ID() || got.Steps[0].CheckedAt == nil {
		t.Fatalf("%+v", got)
	}
}

// 正在检测时再次检测：旧的检测被取消，不会把哪一步永远留在"检测中"。
func TestNewCheckReplacesRunningCheck(t *testing.T) {
	release := make(chan struct{})
	var slow atomic.Bool
	slow.Store(true)
	w := newWizard(t, func(ctx context.Context) (tailscale.Status, error) {
		if slow.Load() {
			select {
			case <-ctx.Done():
				return tailscale.Status{}, ctx.Err()
			case <-release:
			}
		}
		return running()
	})
	if err := w.Store.Update(func(c *config.Config) { c.Panel.PasswordHash = "x" }); err != nil {
		t.Fatal(err)
	}
	first, _ := w.StartCheck(StepPassword, i18n.Zh)
	deadline := time.Now().Add(2 * time.Second)
	for statuses(w)[StepTailscale] != StatusChecking {
		if time.Now().After(deadline) {
			t.Fatal("没有进入 Tailscale 检测")
		}
		time.Sleep(5 * time.Millisecond)
	}

	slow.Store(false)
	second, err := w.StartCheck(StepTailscale, i18n.Zh)
	if err != nil {
		t.Fatal(err)
	}
	waitOp(t, first)
	waitOp(t, second)
	if first.Status() != ops.Canceled {
		t.Fatalf("旧检测：%s", first.Status())
	}
	st := statuses(w)
	if st[StepTailscale] != StatusDone {
		t.Fatalf("Tailscale：%s", st[StepTailscale])
	}
	for id, s := range st {
		if s == StatusChecking {
			t.Fatalf("%s 停在了检测中", id)
		}
	}
	close(release)
}

// 执行期间不接受新的检测或执行。
func TestRunIsExclusive(t *testing.T) {
	block := make(chan struct{})
	w := newWizard(t, func(ctx context.Context) (tailscale.Status, error) {
		<-block
		return running()
	})
	op, err := w.StartRun(StepMac, []byte(`{"ip":"100.1.1.1","user":"me"}`), true, i18n.Zh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.StartCheck(StepPassword, i18n.Zh); !errors.As(err, new(*BusyError)) {
		t.Fatalf("检测：%v", err)
	}
	if _, err := w.StartRun(StepSync, nil, true, i18n.Zh); !errors.As(err, new(*BusyError)) {
		t.Fatalf("执行：%v", err)
	}
	close(block)
	waitOp(t, op)
	// 这台 Mac 不在 Tailscale 网络里，执行失败，失败原因写在操作里。
	if op.Status() != ops.Failed || op.Err() == "" {
		t.Fatalf("%s %q", op.Status(), op.Err())
	}
	if _, err := w.StartCheck(StepPassword, i18n.Zh); err != nil {
		t.Fatalf("执行结束后应能检测：%v", err)
	}
}

func TestWindowsSSHNeedsLocal(t *testing.T) {
	w := newWizard(t, func(context.Context) (tailscale.Status, error) { return running() })
	if _, err := w.StartRun(StepWindowsSSH, nil, false, i18n.Zh); !errors.Is(err, ErrNeedsLocal) {
		t.Fatalf("%v", err)
	}
}
