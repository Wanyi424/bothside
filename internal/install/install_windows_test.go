package install

import (
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"bothside/internal/i18n"
)

func TestInstallerMessages(t *testing.T) {
	dir := `C:\Users\测试\My Apps\bothside`
	for _, tc := range []struct {
		lang                         i18n.Lang
		install, stop, keep, problem string
	}{
		{i18n.Zh, "安装到", "停止所有同步", "SSH 密钥", "以下步骤没有完成"},
		{i18n.En, "Install bothside", "stop all syncing", "SSH keys", "Some steps could not be completed"},
	} {
		prompt := installPrompt(tc.lang, "dev", dir)
		if !strings.Contains(prompt, tc.install) || !strings.Contains(prompt, "dev") || !strings.Contains(prompt, dir) {
			t.Errorf("安装确认：%s", prompt)
		}
		if msg := stopPrompt(tc.lang); !strings.Contains(msg, tc.stop) || !strings.Contains(msg, "Mutagen") {
			t.Errorf("卸载确认：%s", msg)
		}
		msg := uninstallResult(tc.lang, nil)
		for _, s := range []string{tc.keep, `%APPDATA%\bothside`, "bothside-panel"} {
			if !strings.Contains(msg, s) {
				t.Errorf("卸载结果缺少 %s：%s", s, msg)
			}
		}
		if strings.Contains(msg, tc.problem) {
			t.Errorf("卸载成功时不应提示失败：%s", msg)
		}
		if msg := uninstallResult(tc.lang, []string{"example error"}); !strings.Contains(msg, tc.problem) || !strings.Contains(msg, "example error") {
			t.Errorf("没有显示卸载错误：%s", msg)
		}
	}
}

func TestInstallPayloadLocalizedWriteError(t *testing.T) {
	payload := fstest.MapFS{"LICENSE": {Data: []byte("test")}}
	dir := filepath.Join(t.TempDir(), "missing")
	for lang, want := range map[i18n.Lang]string{i18n.Zh: "无法写入", i18n.En: "Could not write"} {
		err := installPayload(payload, dir, lang)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "LICENSE") {
			t.Errorf("%s: %v", lang, err)
		}
	}
}
