package sessions

import (
	"bothside/internal/i18n"
	"strings"
	"testing"

	"bothside/internal/config"
	"bothside/internal/mutagen"
)

var testCfg = config.Config{Mac: config.Mac{SSHAlias: "mac-dev"}}

func session(status string) mutagen.Session {
	return mutagen.Session{
		Identifier: "sync_x",
		Name:       "demo",
		Status:     status,
		Mode:       "two-way-safe",
		Alpha:      mutagen.Endpoint{Protocol: "local", Path: `D:\demo`, Connected: true},
		Beta:       mutagen.Endpoint{Protocol: "ssh", Host: "mac-dev", Path: "/Users/a/demo"},
	}
}

func TestStagingProgress(t *testing.T) {
	s := session("staging-alpha")
	s.Alpha.StagingProgress = &mutagen.StagingProgress{
		ReceivedFiles: 2, ExpectedFiles: 17,
		Path: "文档/封面.png", ReceivedSize: 125, ExpectedSize: 500,
	}
	v := Views([]mutagen.Session{s}, testCfg)[0]
	want := Staging{ReceivedFiles: 2, ExpectedFiles: 17, Path: "文档/封面.png", ReceivedSize: 125, ExpectedSize: 500}
	if v.Alpha.Staging == nil || *v.Alpha.Staging != want || v.Beta.Staging != nil {
		t.Fatalf("staging: Windows=%+v, Mac=%+v", v.Alpha.Staging, v.Beta.Staging)
	}
}

func TestStateTranslation(t *testing.T) {
	tests := []struct {
		status, lastError string
		paused            bool
		state, text, hint string
	}{
		{status: "watching", state: "synced", text: "已同步"},
		{status: "staging-beta", state: "syncing", text: "同步中", hint: "向 Mac 传输"},
		{status: "connecting-beta", lastError: "beta polling error: unable to receive poll response: unexpected EOF",
			state: "connecting", text: "正在连接 Mac", hint: "连接中断"},
		{status: "disconnected", lastError: "ssh: connect to host 100.1.1.1 port 22: Connection timed out",
			state: "disconnected", text: "未连接", hint: "连接超时"},
		{status: "connecting-beta", lastError: "Permission denied (publickey).", state: "connecting", hint: "密钥"},
		{status: "connecting-beta", lastError: "ssh: connect to host x port 22: Connection refused", state: "connecting", hint: "远程登录"},
		{status: "halted-on-root-emptied", state: "halted", text: "已停止", hint: "被清空"},
		{status: "watching", paused: true, state: "paused", text: "已暂停"},
		{status: "something-new", state: "unknown", text: "未知状态"},
	}
	for _, tc := range tests {
		s := session(tc.status)
		s.LastError, s.Paused = tc.lastError, tc.paused
		v := view(s, testCfg, i18n.Zh)
		if v.State != tc.state || !strings.Contains(v.StateText, tc.text) || !strings.Contains(v.StateHint, tc.hint) {
			t.Errorf("%s（暂停=%v）：得到 %q / %q / %q", tc.status, tc.paused, v.State, v.StateText, v.StateHint)
		}
	}
}

func TestUnknownErrorKeepsRawMessage(t *testing.T) {
	s := session("disconnected")
	s.LastError = "something nobody has seen before"
	v := view(s, testCfg, i18n.Zh)
	if v.StateHint != "" || v.LastError != s.LastError {
		t.Errorf("认不出的错误应保留原文、不给说明：hint=%q lastError=%q", v.StateHint, v.LastError)
	}
}

func TestManagedAndSides(t *testing.T) {
	s := session("watching")
	if view(s, testCfg, i18n.Zh).Managed {
		t.Error("没有标签的会话应视为手动创建")
	}
	s.Labels = map[string]string{mutagen.ManagedLabelKey: mutagen.ManagedLabelValue}
	v := view(s, testCfg, i18n.Zh)
	if !v.Managed || v.Alpha.Label != "Windows" || v.Beta.Label != "Mac" || v.Beta.Host != "mac-dev" {
		t.Errorf("来源或两端识别错误：%+v", v)
	}
	if v.IgnoreVCSText != "同步（Mutagen 默认）" || v.Ignores == nil || v.Conflicts == nil || v.Problems == nil {
		t.Errorf("空列表应返回 [] 而不是 null，默认忽略设置应说明清楚：%+v", v)
	}
}

func TestConflictsAndProblems(t *testing.T) {
	s := session("watching")
	file := &mutagen.Entry{Kind: "file"}
	dir := &mutagen.Entry{Kind: "directory"}
	s.Conflicts = []mutagen.Conflict{{
		Root:         "notes.txt",
		AlphaChanges: []mutagen.Change{{Path: "notes.txt", Old: file, New: file}},
		BetaChanges:  []mutagen.Change{{Path: "notes.txt", Old: file, New: nil}},
	}, {
		Root:         "",
		AlphaChanges: []mutagen.Change{{Path: "", Old: nil, New: dir}},
		BetaChanges:  []mutagen.Change{{Path: "", Old: dir, New: file}},
	}}
	s.Alpha.TransitionProblems = []mutagen.Problem{{Path: "a.txt", Error: "permission denied"}}
	s.Beta.ScanProblems = []mutagen.Problem{{Path: "b.txt", Error: "unreadable"}}
	s.Beta.ExcludedScanProblems = 3

	v := view(s, testCfg, i18n.Zh)
	want := []string{"Windows:修改了文件", "Mac:删除了文件", "Windows:新建了文件夹", "Mac:把文件夹换成了文件"}
	var got []string
	for _, c := range v.Conflicts {
		for _, ch := range c.Changes {
			got = append(got, ch.Side+":"+ch.Text)
		}
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("冲突说明 = %v，应为 %v", got, want)
	}
	if v.Conflicts[1].Path != "（整个共享目录）" {
		t.Errorf("空路径应显示为整个共享目录，实际 %q", v.Conflicts[1].Path)
	}
	if len(v.Problems) != 2 || v.Problems[0].Stage != "写入" || v.Problems[1].Side != "Mac" || v.ExcludedProblems != 3 {
		t.Errorf("错误列表整理错误：%+v，省略 %d", v.Problems, v.ExcludedProblems)
	}
	summary := Summarize([]View{v})
	if v.State != "issues" || v.StateText != "2 个冲突，5 项同步失败" || summary.Text != v.StateText || summary.Problems != 1 || summary.Conflicts != 1 {
		t.Errorf("目录和总览必须显示冲突与失败项：%s %+v", v.StateText, summary)
	}
}

func TestSyncSummary(t *testing.T) {
	good := view(session("watching"), testCfg, i18n.Zh)
	paused := session("watching")
	paused.Paused = true
	failed := session("watching")
	failed.Beta.ExcludedTransitionProblems = 3
	problem := view(failed, testCfg, i18n.Zh)
	if problem.StateText != "3 项同步失败" || problem.State != "issues" {
		t.Fatal(problem.StateText)
	}
	for _, tc := range []struct {
		want  string
		views []View
	}{
		{"empty", nil},
		{"synced", []View{good}},
		{"syncing", []View{good, view(session("scanning"), testCfg, i18n.Zh)}},
		{"paused", []View{view(paused, testCfg, i18n.Zh)}},
		{"paused", []View{view(paused, testCfg, i18n.Zh), good}},
		{"missing", []View{missingView(config.Share{}, testCfg, i18n.Zh), good}},
		{"connecting", []View{good, view(session("connecting-beta"), testCfg, i18n.Zh)}},
		{"disconnected", []View{good, view(session("disconnected"), testCfg, i18n.Zh)}},
		{"issues", []View{good, problem}},
		{"halted", []View{problem, view(session("halted-on-root-deletion"), testCfg, i18n.Zh)}},
		{"unknown", []View{good, view(session("other"), testCfg, i18n.Zh)}},
	} {
		if got := Summarize(tc.views); got.State != tc.want || got.Text == "" {
			t.Errorf("want %s: %+v", tc.want, got)
		}
	}
}

func TestModeText(t *testing.T) {
	for _, mode := range []string{"one-way-safe", "one-way-replica"} {
		for _, lang := range []i18n.Lang{i18n.Zh, i18n.En} {
			got := modeText(mode, "Windows", "Mac", lang)
			if !strings.Contains(got, "Windows → Mac") || strings.Contains(got, "%!") {
				t.Errorf("%s (%s): %q", mode, lang, got)
			}
		}
	}
	if got := modeText("", "Windows", "Mac", i18n.Zh); !strings.Contains(got, "默认") {
		t.Errorf("默认模式说明 = %q", got)
	}
}

func TestMissingShares(t *testing.T) {
	cfg := config.Config{
		Mac:    config.Mac{SSHAlias: "bothside-mac"},
		Shares: []config.Share{{Name: "demo", WindowsPath: `D:\demo`, MacPath: "/Users/a/demo"}, {Name: "gone", WindowsPath: `D:\gone`, MacPath: "/Users/a/gone", IgnoreVCS: true}},
	}
	views := Views([]mutagen.Session{session("watching")}, cfg)
	if len(views) != 2 {
		t.Fatalf("应有 1 个正常会话和 1 个未运行的共享，实际 %d 个", len(views))
	}
	g := views[1]
	if !g.Missing || !g.Managed || g.State != "missing" || g.StateText != "未运行" || g.Beta.Host != "bothside-mac" || g.IgnoreVCSText != "忽略" {
		t.Errorf("未运行的共享显示不对：%+v", g)
	}
}

func TestAdoptBlockReason(t *testing.T) {
	ok := session("watching")
	if r := AdoptBlockReason(ok, testCfg); r != "" {
		t.Errorf("普通会话应能接管，实际：%s", r)
	}
	v := view(ok, testCfg, i18n.Zh)
	if !v.Adoptable {
		t.Error("view 应标记为可接管")
	}

	tests := map[string]func(*mutagen.Session, *config.Config){
		"没有名称":       func(s *mutagen.Session, _ *config.Config) { s.Name = "" },
		"Windows 本机": func(s *mutagen.Session, _ *config.Config) { s.Alpha.Protocol = "ssh" },
		"新手向导":       func(_ *mutagen.Session, c *config.Config) { c.Mac.SSHAlias = "" },
		"不一致":        func(s *mutagen.Session, _ *config.Config) { s.Beta.User = "someone" },
		"无法原样还原":     func(s *mutagen.Session, _ *config.Config) { s.UnsupportedSettings = []string{"probeMode"} },
	}
	for want, change := range tests {
		s, cfg := session("watching"), testCfg
		change(&s, &cfg)
		if r := AdoptBlockReason(s, cfg); !strings.Contains(r, want) {
			t.Errorf("应因为\"%s\"不能接管，实际原因：%q", want, r)
		}
	}

	managed := session("watching")
	managed.Labels = map[string]string{mutagen.ManagedLabelKey: mutagen.ManagedLabelValue}
	if v := view(managed, testCfg, i18n.Zh); v.Adoptable || v.AdoptBlock != "" {
		t.Error("bothside 创建的会话不需要接管")
	}
}
