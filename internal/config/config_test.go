package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenMissingFileReturnsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	store, firstRun, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if !firstRun {
		t.Error("文件不存在时应视为第一次使用")
	}
	if got := store.Get().Panel.Port; got != DefaultPort {
		t.Errorf("端口 = %d，应为默认值 %d", got, DefaultPort)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("打开时不应创建配置文件")
	}
}

func TestUpdateWritesAndReopens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.yaml")
	store, _, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	err = store.Update(func(c *Config) {
		c.Panel.PasswordHash = "hash"
		c.Shares = append(c.Shares, Share{Name: "demo", WindowsPath: `D:\code\demo`, MacPath: "/Users/a/code/demo", Ignores: []string{}})
	})
	if err != nil {
		t.Fatal(err)
	}

	reopened, firstRun, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if firstRun {
		t.Error("文件已存在，不应视为第一次使用")
	}
	got := reopened.Get()
	if got.Panel.PasswordHash != "hash" || len(got.Shares) != 1 || got.Shares[0].WindowsPath != `D:\code\demo` {
		t.Errorf("重新读取的内容不一致：%+v", got)
	}
}

func TestUpdateRejectsInvalidPortAndKeepsOldValue(t *testing.T) {
	store, _, err := Open(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(c *Config) { c.Panel.Port = 70000 }); err == nil {
		t.Fatal("端口超出范围时应报错")
	}
	if got := store.Get().Panel.Port; got != DefaultPort {
		t.Errorf("出错后端口变成了 %d，应保持 %d", got, DefaultPort)
	}
}

func TestOpenRejectsNewerVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("version: 99\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := Open(path)
	if err == nil || !strings.Contains(err.Error(), "更新版本") {
		t.Errorf("应提示配置文件来自更新版本，实际：%v", err)
	}
}

func TestOpenKeepsDefaultsForMissingKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("autostart: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, _, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got := store.Get()
	if !got.Autostart || got.Panel.Port != DefaultPort || got.Version != CurrentVersion {
		t.Errorf("缺少的项应保持默认值：%+v", got)
	}
}
