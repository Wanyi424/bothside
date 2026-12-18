package tray

import (
	"strings"
	"testing"

	"bothside/internal/i18n"
)

func TestQuitMessageMatchesSyncPreference(t *testing.T) {
	for _, tc := range []struct {
		lang       i18n.Lang
		keep, stop string
	}{
		{i18n.Zh, "继续在后台同步", "停止所有同步"},
		{i18n.En, "keep syncing in the background", "stop all syncing"},
	} {
		if got := quitMessage(tc.lang, true); !strings.Contains(got, tc.keep) || strings.Contains(got, tc.stop) {
			t.Error(got)
		}
		if got := quitMessage(tc.lang, false); !strings.Contains(got, tc.stop) || strings.Contains(got, tc.keep) || !strings.Contains(got, "SSH") {
			t.Error(got)
		}
	}
}
