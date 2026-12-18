package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bothside/internal/i18n"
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

func TestTrayLanguagePreference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	store, _, err := Open(path)
	if err != nil || store.Get().TrayLanguage != "" {
		t.Fatalf("首次使用应跟随 Windows：%v", err)
	}
	if err := store.Update(func(c *Config) {
		c.Panel.Port = 28280
		c.Shares = []Share{{Name: "Docs"}}
	}); err != nil {
		t.Fatal(err)
	}
	for _, language := range []i18n.Lang{i18n.En, i18n.Zh, ""} {
		if err := store.UpdateWithLang(i18n.En, func(c *Config) { c.TrayLanguage = language }); err != nil {
			t.Fatal(err)
		}
		reopened, _, err := OpenWithLang(path, i18n.Zh)
		if err != nil {
			t.Fatal(err)
		}
		got := reopened.Get()
		if got.TrayLanguage != language || got.Panel.Port != 28280 || len(got.Shares) != 1 || got.Shares[0].Name != "Docs" {
			t.Fatalf("切换托盘语言后配置有误：%+v", got)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), "tray_language") {
		t.Fatalf("跟随 Windows 时不保存语言覆盖值：%v", err)
	}
}

func TestOpenWithLangErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	for _, tc := range []struct{ yaml, en, zh string }{
		{"panel: [", "Could not parse", "格式错误"},
		{"panel:\n  port: 70000\n", "port 70000 is invalid", "端口 70000 无效"},
	} {
		if err := os.WriteFile(path, []byte(tc.yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		for lang, want := range map[i18n.Lang]string{i18n.En: tc.en, i18n.Zh: tc.zh} {
			if _, _, err := OpenWithLang(path, lang); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: want %q, got %v", lang, want, err)
			}
		}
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
