package sessions

import (
	"fmt"
	"strings"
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
func issueText(conflicts, problems uint64) string {
	var parts []string
	if conflicts > 0 {
		parts = append(parts, fmt.Sprintf("%d 个冲突", conflicts))
	}
	if problems > 0 {
		parts = append(parts, fmt.Sprintf("%d 项同步失败", problems))
	}
	return strings.Join(parts, "，")
}

// Summarize 统一首页、连接检查和托盘的判断。Mutagen 处于监听状态时仍可能有文件未同步。
func Summarize(views []View) Summary {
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
	switch {
	case s.Total == 0:
		s.State, s.Text = "empty", "暂无共享目录"
	case s.Halted > 0:
		s.State, s.Text = "halted", fmt.Sprintf("%d 个目录已停止同步", s.Halted)
	case s.Missing > 0:
		s.State, s.Text = "missing", fmt.Sprintf("%d 个目录未运行", s.Missing)
	case s.Disconnected > connecting:
		s.State, s.Text = "disconnected", fmt.Sprintf("%d 个目录未连接", s.Disconnected)
	case connecting > 0:
		s.State, s.Text = "connecting", fmt.Sprintf("%d 个目录正在连接", connecting)
	case unknown > 0:
		s.State, s.Text = "unknown", "同步状态未知"
	case problems > 0 || conflicts > 0:
		s.State, s.Text = "issues", issueText(conflicts, problems)
	case s.Paused == s.Total:
		s.State, s.Text = "paused", "已暂停同步"
	case s.Paused > 0:
		s.State, s.Text = "paused", fmt.Sprintf("%d 个目录已暂停", s.Paused)
	case syncing > 0:
		s.State, s.Text = "syncing", "正在同步"
	default:
		s.State, s.Text = "synced", "全部已同步"
	}
	return s
}
