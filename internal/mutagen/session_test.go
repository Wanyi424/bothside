package mutagen

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"bothside/internal/i18n"
)

// 示例数据按 Mutagen 0.18.1 的输出格式编写：第一个会话对应作者电脑上实际看到的输出，
// 第二个会话包含冲突和错误。
const sample = `[
 {"identifier":"sync_a","version":1,"creationTime":"2026-12-10T13:17:47.5498544Z","creatingVersion":"0.18.1",
  "alpha":{"protocol":"local","path":"D:\\code\\mac-sync-test","connected":true,"scanned":false},
  "beta":{"protocol":"ssh","host":"mac-dev","path":"/Users/a/mac-sync-test","connected":false},
  "mode":"two-way-safe","ignore":{"vcs":true},"name":"mac-sync-test","paused":false,
  "status":"connecting-beta","lastError":"beta polling error: unable to receive poll response: unable to read message length: unexpected EOF"},
 {"identifier":"sync_b","creationTime":"2026-12-11T01:00:00Z","name":"demo","labels":{"managed-by":"bothside"},
  "alpha":{"protocol":"local","path":"D:\\demo","connected":true,"scanned":true,"files":3,"directories":1,"totalFileSize":1024,
    "transitionProblems":[{"path":"a.txt","error":"permission denied"}]},
  "beta":{"protocol":"ssh","host":"bothside-mac","path":"/Users/a/demo","connected":true,"scanned":true,
    "scanProblems":[{"path":"b.txt","error":"unreadable"}],"excludedScanProblems":2},
  "mode":"two-way-safe","ignore":{"paths":["*.tmp"]},"paused":false,"status":"watching","successfulCycles":4,
  "conflicts":[{"root":"notes.txt",
    "alphaChanges":[{"path":"notes.txt","old":{"kind":"file","digest":"aa"},"new":{"kind":"file","digest":"bb"}}],
    "betaChanges":[{"path":"notes.txt","old":{"kind":"file","digest":"aa"},"new":null}]}],
  "excludedConflicts":1}
]`

func TestParseList(t *testing.T) {
	list, err := parseList([]byte(sample), i18n.Zh)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("会话数 = %d", len(list))
	}

	a := list[0]
	if a.Name != "mac-sync-test" || a.Status != "connecting-beta" || a.Beta.Host != "mac-dev" || a.Beta.Connected {
		t.Errorf("第一个会话解析错误：%+v", a)
	}
	if a.Ignore.VCS == nil || !*a.Ignore.VCS {
		t.Error("应解析出忽略版本控制目录")
	}

	b := list[1]
	if b.Labels["managed-by"] != "bothside" || len(b.Conflicts) != 1 || b.ExcludedConflicts != 1 {
		t.Errorf("第二个会话解析错误：%+v", b)
	}
	c := b.Conflicts[0]
	if c.AlphaChanges[0].New.Kind != "file" || c.BetaChanges[0].New != nil {
		t.Errorf("冲突的改动解析错误：%+v", c)
	}
	if len(b.Alpha.TransitionProblems) != 1 || b.Beta.ExcludedScanProblems != 2 || b.Alpha.Files != 3 {
		t.Errorf("错误列表或统计解析错误：%+v %+v", b.Alpha, b.Beta)
	}
}

func TestParseEmptyList(t *testing.T) {
	for _, in := range []string{"null", "[]", "null\n"} {
		list, err := parseList([]byte(in), i18n.Zh)
		if err != nil || len(list) != 0 {
			t.Errorf("%q：list=%v err=%v", in, list, err)
		}
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	if _, err := parseList([]byte("Started Mutagen daemon\n[]"), i18n.Zh); err == nil {
		t.Error("非 JSON 输出应报错")
	}
}

func TestStreamKeepsAdoptionChecksForManualSessions(t *testing.T) {
	decoder := json.NewDecoder(strings.NewReader(`[
		{"identifier":"manual","labels":{"managed-by":"other"},"ignore":{"syntax":"docker"},"beta":{"watch":{"mode":"custom"}}},
		{"identifier":"ours","labels":{"managed-by":"bothside"},"status":"watching","probeMode":"assume"}
	]
	[{"identifier":"manual","status":"paused","paused":true}]`))
	var first, second []Session
	if err := decoder.Decode(&first); err != nil {
		t.Fatal(err)
	}
	if err := decoder.Decode(&second); err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 || first[0].Managed() || !slices.Equal(first[0].UnsupportedSettings, []string{"beta.watch.mode", "ignore.syntax"}) {
		t.Fatalf("手动会话仍须检查所有接管限制：%+v", first)
	}
	if !first[1].Managed() || first[1].Status != "watching" || len(first[1].UnsupportedSettings) != 0 {
		t.Errorf("已管理会话不再需要接管检查：%+v", first[1])
	}
	if len(second) != 1 || !second[0].Paused || len(second[0].UnsupportedSettings) != 0 {
		t.Errorf("连续推送的数据应相互独立：%+v", second)
	}
}
