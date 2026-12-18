// Package sessions 把 Mutagen 的会话信息整理成控制面板要显示的样子：
// 中文状态、冲突说明、错误列表。翻译规则见 docs/design.md 第 16.5 节。
package sessions

import (
	"fmt"
	"strings"

	"bothside/internal/config"
	"bothside/internal/mutagen"
	"bothside/internal/remote"
)

// View 是一个会话在控制面板上的样子。
type View struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Managed   bool   `json:"managed"`
	CreatedAt string `json:"createdAt"`
	Mode      string `json:"mode"`
	ModeText  string `json:"modeText"`
	Paused    bool   `json:"paused"`

	// State 同时反映会话状态和文件问题，RawStatus 保留 Mutagen 原始状态。
	State     string `json:"state"`
	StateText string `json:"stateText"`
	StateHint string `json:"stateHint,omitempty"`
	RawStatus string `json:"rawStatus"`
	LastError string `json:"lastError,omitempty"`

	Alpha Side `json:"alpha"`
	Beta  Side `json:"beta"`

	Conflicts         []ConflictView `json:"conflicts"`
	ExcludedConflicts uint64         `json:"excludedConflicts"`
	Problems          []ProblemView  `json:"problems"`
	ExcludedProblems  uint64         `json:"excludedProblems"`

	Ignores       []string `json:"ignores"`
	IgnoreVCS     bool     `json:"ignoreVcs"`
	IgnoreVCSText string   `json:"ignoreVcsText"`

	// Missing 表示配置文件里有这个共享目录，但 Mutagen 里找不到对应的会话，可以"重新创建"。
	Missing bool `json:"missing"`
	// Adoptable 表示这个手动创建的会话可以"接管"；不能接管时 AdoptBlock 说明原因。
	Adoptable  bool   `json:"adoptable"`
	AdoptBlock string `json:"adoptBlock,omitempty"`
}

// Side 是会话的一端。
type Side struct {
	DeviceID string `json:"deviceId"`
	OS       string `json:"os"`
	External bool   `json:"external,omitempty"`
	// Label 是给用户看的名称：本机显示 Windows，通过 SSH 连接的显示 Mac。
	Label       string   `json:"label"`
	Path        string   `json:"path"`
	Host        string   `json:"host,omitempty"`
	User        string   `json:"user,omitempty"`
	Port        uint16   `json:"port,omitempty"`
	Connected   bool     `json:"connected"`
	Scanned     bool     `json:"scanned"`
	Files       uint64   `json:"files"`
	Directories uint64   `json:"directories"`
	TotalSize   uint64   `json:"totalSize"`
	Staging     *Staging `json:"staging,omitempty"`
}

// Staging 的文件数对应整批传输，路径和字节数只对应正在接收的文件。
type Staging struct {
	ReceivedFiles uint64 `json:"receivedFiles"`
	ExpectedFiles uint64 `json:"expectedFiles"`
	Path          string `json:"path,omitempty"`
	ReceivedSize  uint64 `json:"receivedSize"`
	ExpectedSize  uint64 `json:"expectedSize"`
}

// ConflictView 是一个冲突：同一位置在两端都被改动了。
type ConflictView struct {
	Path    string       `json:"path"`
	Changes []ChangeView `json:"changes"`
}

// ChangeView 是某一端在冲突位置上的改动。
type ChangeView struct {
	Side string `json:"side"`
	Path string `json:"path"`
	Text string `json:"text"`
}

// ProblemView 是扫描或写入时遇到的错误。
type ProblemView struct {
	Side  string `json:"side"`
	Stage string `json:"stage"`
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Views 把 Mutagen 的会话列表整理成页面需要的样子，保持 Mutagen 的顺序（按创建时间）。
// 配置文件里有、Mutagen 里却找不到的共享目录排在最后，显示为"未运行"。
func Views(list []mutagen.Session, cfg config.Config) []View {
	views := make([]View, 0, len(list))
	names := map[string]bool{}
	for _, s := range list {
		views = append(views, view(s, cfg))
		names[s.Name] = true
	}
	for _, share := range cfg.Shares {
		if !names[share.Name] {
			views = append(views, missingView(share, cfg))
		}
	}
	return views
}

func missingView(share config.Share, cfg config.Config) View {
	vcs := share.IgnoreVCS
	a, b := share.Locations()
	alpha, beta := storedSide(a, cfg), storedSide(b, cfg)
	distinguish(&alpha, &beta)
	return View{
		Name:      share.Name,
		Managed:   true,
		Mode:      share.SyncMode(),
		ModeText:  modeText(share.SyncMode(), alpha.Label, beta.Label),
		State:     "missing",
		StateText: "未运行",
		StateHint: "配置文件里有这个共享目录，但 Mutagen 里找不到对应的同步会话。可以点\"重新创建\"。",
		Alpha:     alpha, Beta: beta,
		Conflicts:     []ConflictView{},
		Problems:      []ProblemView{},
		Ignores:       append([]string{}, share.Ignores...),
		IgnoreVCS:     vcs,
		IgnoreVCSText: ignoreVCSText(vcsPointer(vcs)),
		Missing:       true,
	}
}

func vcsPointer(ignore bool) *bool {
	if !ignore {
		return nil // 不勾选就是 Mutagen 默认：同步版本控制目录
	}
	return &ignore
}

func view(s mutagen.Session, cfg config.Config) View {
	alpha, beta := side(s.Alpha, cfg), side(s.Beta, cfg)
	distinguish(&alpha, &beta)
	problems := len(s.Alpha.ScanProblems) + len(s.Alpha.TransitionProblems) +
		len(s.Beta.ScanProblems) + len(s.Beta.TransitionProblems)
	v := View{
		ID:                s.Identifier,
		Name:              s.Name,
		Managed:           s.Managed(),
		CreatedAt:         s.CreationTime,
		Mode:              s.Mode,
		ModeText:          modeText(s.Mode, alpha.Label, beta.Label),
		Paused:            s.Paused,
		RawStatus:         s.Status,
		LastError:         s.LastError,
		Alpha:             alpha,
		Beta:              beta,
		Conflicts:         make([]ConflictView, 0, len(s.Conflicts)),
		ExcludedConflicts: s.ExcludedConflicts,
		Problems:          make([]ProblemView, 0, problems),
		Ignores:           append([]string{}, s.Ignore.Paths...),
		IgnoreVCS:         s.Ignore.VCS != nil && *s.Ignore.VCS,
		IgnoreVCSText:     ignoreVCSText(s.Ignore.VCS),
	}
	v.State, v.StateText, v.StateHint = describeState(s, alpha.Label, beta.Label)
	if !v.Managed {
		v.AdoptBlock = AdoptBlockReason(s, cfg)
		v.Adoptable = v.AdoptBlock == ""
	}

	for _, c := range s.Conflicts {
		cv := ConflictView{Path: displayPath(c.Root), Changes: make([]ChangeView, 0, len(c.AlphaChanges)+len(c.BetaChanges))}
		for _, ch := range c.AlphaChanges {
			cv.Changes = append(cv.Changes, ChangeView{Side: alpha.Label, Path: displayPath(ch.Path), Text: describeChange(ch)})
		}
		for _, ch := range c.BetaChanges {
			cv.Changes = append(cv.Changes, ChangeView{Side: beta.Label, Path: displayPath(ch.Path), Text: describeChange(ch)})
		}
		v.Conflicts = append(v.Conflicts, cv)
	}

	for _, e := range []struct {
		label string
		ep    mutagen.Endpoint
	}{{alpha.Label, s.Alpha}, {beta.Label, s.Beta}} {
		for _, p := range e.ep.ScanProblems {
			v.Problems = append(v.Problems, ProblemView{Side: e.label, Stage: "扫描", Path: displayPath(p.Path), Error: p.Error})
		}
		for _, p := range e.ep.TransitionProblems {
			v.Problems = append(v.Problems, ProblemView{Side: e.label, Stage: "写入", Path: displayPath(p.Path), Error: p.Error})
		}
		v.ExcludedProblems += e.ep.ExcludedScanProblems + e.ep.ExcludedTransitionProblems
	}
	if v.State == "synced" || v.State == "syncing" {
		if text := issueText(v.conflictCount(), v.problemCount()); text != "" {
			v.State, v.StateText, v.StateHint = "issues", text, ""
		}
	}
	return v
}

func storedSide(loc config.Location, cfg config.Config) Side {
	d, ok := cfg.Device(loc.DeviceID)
	if !ok {
		return Side{DeviceID: loc.DeviceID, Path: loc.Path, Label: "未知设备", OS: "linux", External: true}
	}
	return Side{DeviceID: d.ID, OS: d.OS, Label: d.Name, Host: d.Alias, Path: loc.Path}
}
func distinguish(a, b *Side) {
	if a.DeviceID != b.DeviceID && a.Label != b.Label {
		return
	}
	if a.OS == "windows" && b.OS == "windows" && len(a.Path) >= 2 && len(b.Path) >= 2 && !strings.EqualFold(a.Path[:2], b.Path[:2]) {
		a.Label = "本机 " + strings.ToUpper(a.Path[:2])
		b.Label = "本机 " + strings.ToUpper(b.Path[:2])
		return
	}
	a.Label += " · 左侧"
	b.Label += " · 右侧"
}

func side(e mutagen.Endpoint, cfg config.Config) Side {
	d, ok := Resolve(e, cfg)
	if !ok {
		d = config.Device{ID: "external:" + e.Protocol + ":" + remoteAddress(e), Name: remoteAddress(e), OS: "ssh"}
		if e.Protocol == "docker" {
			d.OS = "docker"
		}
		if d.Name == "" {
			d.Name = e.Protocol
		}
	}
	s := Side{
		DeviceID: d.ID, OS: d.OS, External: !ok, Label: d.Name, Path: e.Path,
		Host: e.Host,
		User: e.User, Port: e.Port,
		Connected:   e.Connected,
		Scanned:     e.Scanned,
		Files:       e.Files,
		Directories: e.Directories,
		TotalSize:   e.TotalFileSize,
	}
	if p := e.StagingProgress; p != nil {
		s.Staging = &Staging{
			ReceivedFiles: p.ReceivedFiles, ExpectedFiles: p.ExpectedFiles,
			Path: p.Path, ReceivedSize: p.ReceivedSize, ExpectedSize: p.ExpectedSize,
		}
	}
	return s
}

func displayPath(p string) string {
	if p == "" {
		return "（整个共享目录）"
	}
	return p
}

func modeText(mode, alpha, beta string) string {
	switch mode {
	case "two-way-safe":
		return "双向同步（冲突时停住，不覆盖任何一边）"
	case "", "default":
		return "默认（双向同步，冲突时停住，不覆盖任何一边）"
	case "two-way-resolved":
		return fmt.Sprintf("双向同步（冲突时以 %s 为准）", alpha)
	case "one-way-safe":
		return fmt.Sprintf("单向同步：%s → %s（不覆盖 %s 上的改动）", alpha, beta, beta)
	case "one-way-replica":
		return fmt.Sprintf("单向镜像：%s → %s（%s 完全照搬 %s）", alpha, beta, beta, alpha)
	default:
		return mode
	}
}

func ignoreVCSText(vcs *bool) string {
	switch {
	case vcs == nil:
		return "同步（Mutagen 默认）"
	case *vcs:
		return "忽略"
	default:
		return "同步"
	}
}

func describeState(s mutagen.Session, alpha, beta string) (state, text, hint string) {
	if s.Paused {
		return "paused", "已暂停", ""
	}
	switch s.Status {
	case "watching":
		return "synced", "已同步", "正在监听两边的变化"
	case "scanning":
		return "syncing", "同步中", "正在扫描文件"
	case "waiting-for-rescan":
		return "syncing", "同步中", "扫描时文件还在变化，稍后重新扫描"
	case "reconciling":
		return "syncing", "同步中", "正在比对两边的变化"
	case "staging-alpha":
		return "syncing", "同步中", "正在向 " + alpha + " 传输文件"
	case "staging-beta":
		return "syncing", "同步中", "正在向 " + beta + " 传输文件"
	case "transitioning":
		return "syncing", "同步中", "正在写入改动"
	case "saving":
		return "syncing", "同步中", "正在保存同步记录"
	case "connecting-alpha":
		return "connecting", "正在连接 " + alpha, remote.ErrorHint(s.LastError)
	case "connecting-beta":
		return "connecting", "正在连接 " + beta, remote.ErrorHint(s.LastError)
	case "disconnected":
		return "disconnected", "未连接", remote.ErrorHint(s.LastError)
	case "halted-on-root-emptied":
		return "halted", "已停止，需要处理", "有一端的目录被清空了。为防止误删另一端的文件，已停止同步。"
	case "halted-on-root-deletion":
		return "halted", "已停止，需要处理", "有一端的目录被删除了。为防止误删另一端的文件，已停止同步。"
	case "halted-on-root-type-change":
		return "halted", "已停止，需要处理", "有一端的目录变成了文件，或者文件变成了目录。为安全起见，已停止同步。"
	default:
		return "unknown", "未知状态", ""
	}
}

func kindName(k string) string {
	switch k {
	case "directory":
		return "文件夹"
	case "file":
		return "文件"
	case "symlink":
		return "符号链接"
	default:
		return "无法同步的项目"
	}
}

// describeChange 用一句话说明某一端做了什么改动。
func describeChange(c mutagen.Change) string {
	switch {
	case c.Old == nil && c.New == nil:
		return "没有改动"
	case c.Old == nil:
		return "新建了" + kindName(c.New.Kind)
	case c.New == nil:
		return "删除了" + kindName(c.Old.Kind)
	case c.Old.Kind != c.New.Kind:
		return "把" + kindName(c.Old.Kind) + "换成了" + kindName(c.New.Kind)
	case c.New.Kind == "directory":
		return "修改了文件夹里的内容"
	default:
		return "修改了" + kindName(c.New.Kind)
	}
}
