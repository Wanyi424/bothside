//go:build !windows

package remote

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// fakeSSH 模拟 ssh：跳过选项和主机名，把最后一个参数（远程命令）交给本机的 sh 执行，标准输入原样传过去。
// 用来检查脚本、参数引号和标准输入的传递方式，相当于把本机当作 Mac。
func fakeSSH(t *testing.T) *SSH {
	t.Helper()
	dir := t.TempDir()
	exe := filepath.Join(dir, "ssh")
	script := "#!/bin/sh\nfor last; do :; done\nexec sh -c \"$last\"\n"
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &SSH{exe: exe}
}

func TestRunPassesScriptAndArgs(t *testing.T) {
	s := fakeSSH(t)
	ctx := context.Background()
	if err := s.Ping(ctx, "mac"); err != nil {
		t.Fatalf("Ping：%v", err)
	}
	// 多行脚本、脚本里的单引号、带空格和单引号的参数都要原样到达。
	out, err := s.Run(ctx, "mac", "a='x y'\nprintf '%s|%s|%s' \"$a\" \"$1\" \"$2\"", "it's a path", "$HOME")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), "x y|it's a path|$HOME"; got != want {
		t.Errorf("输出 = %q，应为 %q", got, want)
	}
}

func TestMacFolders(t *testing.T) {
	s := fakeSSH(t)
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "my 'odd' dir")
	for _, d := range []string{"b folder", ".hidden", "A"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	l, err := s.ListMacFolders(ctx, "mac", root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range l.Folders {
		names = append(names, f.Name)
	}
	if l.Path != root || l.Parent != filepath.Dir(root) || !reflect.DeepEqual(names, []string{".hidden", "A", "b folder"}) {
		t.Errorf("列出的文件夹不对：%+v", l)
	}
	if !l.Folders[0].Hidden || l.Folders[2].Path != filepath.Join(root, "b folder") {
		t.Errorf("隐藏标记或完整路径不对：%+v", l.Folders)
	}

	created, err := s.MakeMacFolder(ctx, "mac", root, "new one")
	if err != nil || created != filepath.Join(root, "new one") {
		t.Fatalf("新建文件夹：%q %v", created, err)
	}
	if exists, empty, err := s.MacFolderState(ctx, "mac", created); err != nil || !exists || !empty {
		t.Errorf("新文件夹应存在且为空：%v %v %v", exists, empty, err)
	}
	if exists, empty, _ := s.MacFolderState(ctx, "mac", root); !exists || empty {
		t.Error("根目录应存在且不为空")
	}
	if exists, _, _ := s.MacFolderState(ctx, "mac", filepath.Join(root, "nope")); exists {
		t.Error("不存在的文件夹应返回不存在")
	}
	if _, err := s.ListMacFolders(ctx, "mac", filepath.Join(root, "nope")); err == nil {
		t.Error("打开不存在的文件夹应报错")
	}
	if _, err := s.MakeMacFolder(ctx, "mac", root, "a/b"); err == nil {
		t.Error("名称里有斜杠时应拒绝")
	}
}

// 脚本通过标准输入传过去，脚本里读标准输入的命令（比如没加 -n 的 ssh）会把后面的脚本吃掉。
// 这个测试确认：只要内层命令不读标准输入，整段脚本都会执行。
func TestScriptAfterInnerCommandStillRuns(t *testing.T) {
	s := fakeSSH(t)
	out, err := s.Run(context.Background(), "mac", "true </dev/null\necho first\necho second")
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "first\nsecond\n" {
		t.Errorf("输出 = %q，脚本应完整执行", out)
	}
}
