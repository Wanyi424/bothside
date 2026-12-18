package sessions

import (
	"strings"

	"bothside/internal/i18n"
)

// Summary 的计数单位是共享目录。同一个目录可以同时有冲突和写入错误。
type Summary struct {
	Total        int    `json:"total"`
	Conflicts    int    `json:"conflicts"`
	Problems     int    `json:"problems"`
	Halted       int    `json:"halted"`
	Disconnected int    `json:"disconnected"`
	Missing      int    `json:"missing"`
	Paused       int    `json:"paused"`
	State        string `json:"state"`
	Text         string `json:"text"`
}

func (v View) conflictCount() uint64 { return uint64(len(v.Conflicts)) + v.ExcludedConflicts }
func (v View) problemCount() uint64  { return uint64(len(v.Problems)) + v.ExcludedProblems }

// 问题可能出现在扫描和写入两个阶段，也可能涉及整个目录，按项计数。
func issueText(conflicts, problems uint64, lang i18n.Lang) string {
	var parts []string
	if conflicts > 0 {
		parts = append(parts, lang.P(int64(conflicts), "%d 个冲突", "%d conflict", "%d conflicts"))
	}
	if problems > 0 {
		parts = append(parts, lang.P(int64(problems), "%d 项同步失败", "%d item failed to sync", "%d items failed to sync"))
	}
	return strings.Join(parts, lang.T("，", ", "))
}

// Summarize 返回中文摘要，页面和托盘通过 SummarizeIn 指定语言。
func Summarize(views []View) Summary { return SummarizeIn(views, i18n.Zh) }

// SummarizeIn 按语言给出摘要。Mutagen 处于监听状态时仍可能有文件未同步。
func SummarizeIn(views []View, lang i18n.Lang) Summary {
	s := Summary{Total: len(views)}
	var conflicts, problems uint64
	var syncing, connecting, unknown int
	for _, v := range views {
		if n := v.conflictCount(); n > 0 {
			s.Conflicts++
			conflicts += n
		}
		if n := v.problemCount(); n > 0 {
			s.Problems++
			problems += n
		}
		switch v.State {
		case "synced", "issues":
		case "syncing":
			syncing++
		case "connecting":
			connecting++
			s.Disconnected++
		case "disconnected":
			s.Disconnected++
		case "halted":
			s.Halted++
		case "missing":
			s.Missing++
		case "paused":
			s.Paused++
		default:
			unknown++
		}
	}
	n := func(count int, zh, enOne, enOther string) string {
		return lang.P(int64(count), zh, enOne, enOther)
	}
	switch {
	case s.Total == 0:
		s.State, s.Text = "empty", lang.T("暂无共享目录", "No sync tasks yet")
	case s.Halted > 0:
		s.State, s.Text = "halted", n(s.Halted, "%d 个目录已停止同步", "Syncing stopped for %d folder", "Syncing stopped for %d folders")
	case s.Missing > 0:
		s.State, s.Text = "missing", n(s.Missing, "%d 个目录未运行", "%d session is missing", "%d sessions are missing")
	case s.Disconnected > connecting:
		s.State, s.Text = "disconnected", n(s.Disconnected, "%d 个目录未连接", "%d task disconnected", "%d tasks disconnected")
	case connecting > 0:
		s.State, s.Text = "connecting", n(connecting, "%d 个目录正在连接", "Connecting %d task", "Connecting %d tasks")
	case unknown > 0:
		s.State, s.Text = "unknown", lang.T("同步状态未知", "Sync status unknown")
	case problems > 0 || conflicts > 0:
		s.State, s.Text = "issues", issueText(conflicts, problems, lang)
	case s.Paused == s.Total:
		s.State, s.Text = "paused", lang.T("已暂停同步", "Syncing paused")
	case s.Paused > 0:
		s.State, s.Text = "paused", n(s.Paused, "%d 个目录已暂停", "%d task paused", "%d tasks paused")
	case syncing > 0:
		s.State, s.Text = "syncing", lang.T("正在同步", "Syncing")
	default:
		s.State, s.Text = "synced", lang.T("全部已同步", "All synced")
	}
	return s
}
