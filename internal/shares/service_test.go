package shares

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/mutagen"
)

type fakeMutagen struct {
	list       []mutagen.Session
	created    []mutagen.CreateSpec
	createErrs []error // 依次作为每次 Create 的返回值
	terminated []string
	calls      []string
}

func (f *fakeMutagen) List(context.Context) ([]mutagen.Session, error) { return f.list, nil }
func (f *fakeMutagen) Create(_ context.Context, spec mutagen.CreateSpec) error {
	f.created = append(f.created, spec)
	if len(f.createErrs) > 0 {
		err := f.createErrs[0]
		f.createErrs = f.createErrs[1:]
		return err
	}
	return nil
}
func (f *fakeMutagen) Terminate(_ context.Context, id string) error {
	f.terminated = append(f.terminated, id)
	return nil
}
func (f *fakeMutagen) Pause(_ context.Context, id string) error {
	f.calls = append(f.calls, "pause "+id)
	return nil
}
func (f *fakeMutagen) Resume(_ context.Context, id string) error {
	f.calls = append(f.calls, "resume "+id)
	return nil
}
func (f *fakeMutagen) Flush(_ context.Context, id string) error {
	f.calls = append(f.calls, "flush "+id)
	return nil
}

func (f *fakeMutagen) FlushWait(_ context.Context, id string) error {
	f.calls = append(f.calls, "wait "+id)
	return nil
}

// fakeFolders：键为路径，值为 "empty" 或 "full"；没有列出的路径视为不存在。
type fakeFolders map[string]string

func (f fakeFolders) FolderState(_ context.Context, _ config.Device, dir string) (bool, bool, error) {
	state, ok := f[dir]
	return ok, state == "empty", nil
}
func newService(t *testing.T, alias string, list []mutagen.Session, folders fakeFolders) (*Service, *fakeMutagen) {
	t.Helper()
	store, _, err := config.Open(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(c *config.Config) { c.Mac.SSHAlias = alias }); err != nil {
		t.Fatal(err)
	}
	fm := &fakeMutagen{list: list}
	return &Service{Store: store, Mutagen: fm, Folders: folders}, fm
}

func existing(name, win, mac string, managed bool) mutagen.Session {
	s := mutagen.Session{
		Identifier: "sync_" + name,
		Name:       name,
		Mode:       "two-way-safe",
		Status:     "watching",
		Alpha:      mutagen.Endpoint{Protocol: "local", Path: win},
		Beta:       mutagen.Endpoint{Protocol: "ssh", Host: "mac-dev", Path: mac},
	}
	if managed {
		s.Labels = map[string]string{mutagen.ManagedLabelKey: mutagen.ManagedLabelValue}
	}
	return s
}

func TestCheckName(t *testing.T) {
	for _, ok := range []string{"demo", "项目-1", "iOS-App2"} {
		if err := CheckName(ok, i18n.Zh); err != nil {
			t.Errorf("%q 应该合法：%v", ok, err)
		}
	}
	for _, bad := range []string{"", "1abc", "-a", "a_b", "a b", "a.b", "defaults", "123e4567-e89b-12d3-a456-426614174000"} {
		if err := CheckName(bad, i18n.Zh); err == nil {
			t.Errorf("%q 应该不合法", bad)
		}
	}
}

func TestLocalizedSyncErrors(t *testing.T) {
	for _, tc := range []struct {
		lang i18n.Lang
		want string
	}{
		{i18n.Zh, "读取同步会话失败："},
		{i18n.En, "Failed to read sync sessions: "},
	} {
		ctx := i18n.With(context.Background(), tc.lang)
		for _, cause := range []error{mutagen.ErrDaemonNotRunning, mutagen.ErrVersionMismatch, errors.New("timeout")} {
			got := explain(ctx, "读取同步会话", "read sync sessions", cause).Error()
			if !strings.HasPrefix(got, tc.want) || strings.Contains(got, "%!") {
				t.Errorf("%s: %q", tc.lang, got)
			}
		}
	}
}

func TestPathHelpers(t *testing.T) {
	cases := map[string]string{`D:/code/x/`: `D:\code\x`, `D:`: `D:\`, `D:\`: `D:\`, ` D:\a\\ `: `D:\a`}
	for in, want := range cases {
		if got := CleanWindowsPath(in); got != want {
			t.Errorf("CleanWindowsPath(%q) = %q，应为 %q", in, got, want)
		}
	}
	if !Overlaps(`D:\Code`, `d:\code\x`, `\`) || Overlaps(`D:\code`, `D:\codex`, `\`) || !Overlaps(`D:\`, `D:\a`, `\`) {
		t.Error("Windows 路径重叠判断错误")
	}
	if !Overlaps("/Users/a/x", "/Users/a", "/") || Overlaps("/Users/a/x", "/Users/a/xy", "/") {
		t.Error("Mac 路径重叠判断错误")
	}
}

func TestPreflight(t *testing.T) {
	ctx := context.Background()
	folders := fakeFolders{`D:\new`: "full", "/Users/a/new": "full", `D:\empty`: "empty", "/Users/a/empty": "empty", `D:\code\sub`: "empty"}
	list := []mutagen.Session{existing("old", `D:\code`, "/Users/a/code", false)}

	svc, _ := newService(t, "", list, folders)
	check, err := svc.Preflight(ctx, CreateRequest{Name: "x", WindowsPath: `D:\new`, MacPath: "/Users/a/new"})
	if err != nil || len(check.Errors) != 1 || !strings.Contains(check.Errors[0], "新手向导") {
		t.Errorf("没完成向导时应提示：%+v %v", check, err)
	}

	svc, _ = newService(t, "mac-dev", list, folders)
	check, _ = svc.Preflight(ctx, CreateRequest{Name: "new", WindowsPath: `D:\new`, MacPath: "/Users/a/new"})
	if len(check.Errors) != 0 || len(check.Warnings) != 1 || !strings.Contains(check.Warnings[0], "合并") {
		t.Errorf("两边都有文件时应只给出合并提醒：%+v", check)
	}

	check, _ = svc.Preflight(ctx, CreateRequest{Name: "new", WindowsPath: `D:\empty`, MacPath: "/Users/a/empty"})
	if len(check.Errors) != 0 || len(check.Warnings) != 0 {
		t.Errorf("两边都为空时应直接通过：%+v", check)
	}

	check, _ = svc.Preflight(ctx, CreateRequest{Name: "old", WindowsPath: `D:\code\sub`, MacPath: "/Users/a/missing"})
	joined := strings.Join(check.Errors, "\n")
	for _, want := range []string{"已经有名为\"old\"", "Windows 文件夹和已有的共享目录\"old\"", "Mac 文件夹不存在"} {
		if !strings.Contains(joined, want) {
			t.Errorf("检查结果缺少 %q：\n%s", want, joined)
		}
	}
}

func TestCreateWritesSessionAndConfig(t *testing.T) {
	svc, fm := newService(t, "bothside-mac", nil, fakeFolders{`D:\a`: "empty", "/Users/a/a": "empty"})
	changed := 0
	svc.OnChange = func() { changed++ }

	err := svc.Create(context.Background(), CreateRequest{Name: " 项目 ", WindowsPath: `D:/a/`, MacPath: "/Users/a/a/", Ignores: []string{" build/ ", ""}})
	if err != nil {
		t.Fatal(err)
	}
	want := mutagen.CreateSpec{
		Name:    "项目",
		Labels:  map[string]string{"managed-by": "bothside"},
		Mode:    "two-way-safe",
		Alpha:   `D:\a`,
		Beta:    "bothside-mac:/Users/a/a",
		Ignores: []string{"build/"},
	}
	if len(fm.created) != 1 || !reflect.DeepEqual(fm.created[0], want) {
		t.Errorf("新建会话的设置 = %+v，应为 %+v", fm.created, want)
	}
	share, ok := svc.Store.Get().FindShare("项目")
	if !ok || share.WindowsPath != `D:\a` || share.MacPath != "/Users/a/a" || share.IgnoreVCS {
		t.Errorf("配置文件里的共享目录不对：%+v", share)
	}
	if changed == 0 {
		t.Error("创建后应通知页面刷新")
	}

	var ce *CheckError
	if err := svc.Create(context.Background(), CreateRequest{Name: "x", WindowsPath: `D:\missing`, MacPath: "/Users/a/a"}); !errors.As(err, &ce) {
		t.Errorf("检查不通过时应返回 CheckError，实际 %v", err)
	}
}

func TestDelete(t *testing.T) {
	managed := existing("m", `D:\m`, "/m", true)
	manual := existing("h", `D:\h`, "/h", false)
	svc, fm := newService(t, "mac-dev", []mutagen.Session{managed, manual}, nil)
	_ = svc.Store.Update(func(c *config.Config) {
		c.PutShare(config.Share{Name: "m"})
		c.PutShare(config.Share{Name: "h"})
	})

	if err := svc.Delete(context.Background(), managed.Identifier); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(context.Background(), manual.Identifier); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fm.terminated, []string{"sync_m", "sync_h"}) {
		t.Errorf("删除的会话 = %v", fm.terminated)
	}
	cfg := svc.Store.Get()
	if _, ok := cfg.FindShare("m"); ok {
		t.Error("bothside 管理的会话删除后，应从配置文件里移除")
	}
	if _, ok := cfg.FindShare("h"); !ok {
		t.Error("删除手动创建的会话时，不应改动配置文件里的其他内容")
	}
}

func TestUpdateIgnoresRollsBackOnFailure(t *testing.T) {
	sess := existing("m", `D:\m`, "/m", true)
	yes := true
	sess.Ignore = mutagen.Ignore{Paths: []string{"old"}, VCS: &yes}
	svc, fm := newService(t, "mac-dev", []mutagen.Session{sess}, nil)

	// 正常修改
	if err := svc.UpdateIgnores(context.Background(), sess.Identifier, false, []string{"new"}); err != nil {
		t.Fatal(err)
	}
	if got := fm.created[0]; got.IgnoreVCS != nil || !reflect.DeepEqual(got.Ignores, []string{"new"}) || got.Beta != "mac-dev:/m" {
		t.Errorf("重建的设置不对：%+v", got)
	}
	if share, _ := svc.Store.Get().FindShare("m"); share.IgnoreVCS || !reflect.DeepEqual(share.Ignores, []string{"new"}) {
		t.Errorf("配置文件没有更新：%+v", share)
	}

	// 重建失败时按原设置恢复
	fm.created = nil
	fm.createErrs = []error{errors.New("unable to connect to beta: connection timed out")}
	err := svc.UpdateIgnores(context.Background(), sess.Identifier, false, []string{"newer"})
	if err == nil || !strings.Contains(err.Error(), "已经按原设置恢复") {
		t.Errorf("应提示已恢复原设置，实际：%v", err)
	}
	if len(fm.created) != 2 || !reflect.DeepEqual(fm.created[1].Ignores, []string{"old"}) || fm.created[1].IgnoreVCS == nil {
		t.Errorf("第二次创建应使用原设置：%+v", fm.created)
	}

	manual := existing("h", `D:\h`, "/h", false)
	svc, _ = newService(t, "mac-dev", []mutagen.Session{manual}, nil)
	if err := svc.UpdateIgnores(context.Background(), manual.Identifier, false, nil); err == nil || !strings.Contains(err.Error(), "接管") {
		t.Errorf("手动创建的会话不能直接修改，实际：%v", err)
	}
}

func TestAdopt(t *testing.T) {
	sess := existing("mac-sync-test", `D:\code\mac-sync-test`, "/Users/a/mac-sync-test", false)
	yes := true
	sess.Ignore.VCS = &yes
	sess.Labels = map[string]string{"team": "a"}
	sess.Paused = true
	svc, fm := newService(t, "mac-dev", []mutagen.Session{sess}, nil)

	if err := svc.Adopt(context.Background(), sess.Identifier); err != nil {
		t.Fatal(err)
	}
	got := fm.created[0]
	if got.Labels["managed-by"] != "bothside" || got.Labels["team"] != "a" || got.IgnoreVCS == nil || !*got.IgnoreVCS || !got.Paused {
		t.Errorf("接管后应保留原设置并加上标签：%+v", got)
	}
	if sess.Labels["managed-by"] != "" {
		t.Error("不应修改原会话的标签")
	}
	share, ok := svc.Store.Get().FindShare("mac-sync-test")
	if !ok || !share.IgnoreVCS || share.Mode != "" {
		t.Errorf("接管后应写进配置文件：%+v", share)
	}

	blocked := existing("x", `D:\x`, "/x", false)
	blocked.UnsupportedSettings = []string{"probeMode"}
	svc, _ = newService(t, "mac-dev", []mutagen.Session{blocked}, nil)
	if err := svc.Adopt(context.Background(), blocked.Identifier); err == nil || !strings.Contains(err.Error(), "probeMode") {
		t.Errorf("有无法还原的设置时不能接管，实际：%v", err)
	}
}

func TestRecreateAndRemoveMissing(t *testing.T) {
	svc, fm := newService(t, "bothside-mac", nil, nil)
	_ = svc.Store.Update(func(c *config.Config) {
		c.PutShare(config.Share{Name: "gone", WindowsPath: `D:\g`, MacPath: "/g", IgnoreVCS: true})
	})
	if err := svc.Recreate(context.Background(), "gone"); err != nil {
		t.Fatal(err)
	}
	if got := fm.created[0]; got.Beta != "bothside-mac:/g" || got.IgnoreVCS == nil || !*got.IgnoreVCS {
		t.Errorf("重新创建的设置不对：%+v", got)
	}
	if err := svc.RemoveMissing(context.Background(), "gone"); err != nil {
		t.Fatal(err)
	}
	if _, ok := svc.Store.Get().FindShare("gone"); ok {
		t.Error("应从配置文件里移除")
	}
}
