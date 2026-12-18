// Package sessions 把 Mutagen 的会话信息整理成控制面板要显示的样子：
// 中文状态、冲突说明、错误列表。翻译规则见 docs/design.md 第 16.5 节。
package sessions

import (
	"strings"

	"bothside/internal/config"
	"bothside/internal/i18n"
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
	return ViewsIn(list, cfg, i18n.Zh)
}

// ViewsIn 和 Views 相同，说明文字用指定的语言。
func ViewsIn(list []mutagen.Session, cfg config.Config, lang i18n.Lang) []View {
	views := make([]View, 0, len(list))
	names := map[string]bool{}
	for _, s := range list {
		views = append(views, view(s, cfg, lang))
		names[s.Name] = true
	}
	for _, share := range cfg.Shares {
		if !names[share.Name] {
			views = append(views, missingView(share, cfg, lang))
		}
	}
	return views
}

func missingView(share config.Share, cfg config.Config, lang i18n.Lang) View {
	vcs := share.IgnoreVCS
	a, b := share.Locations()
	alpha, beta := storedSide(a, cfg, lang), storedSide(b, cfg, lang)
	distinguish(&alpha, &beta, lang)
	return View{
		Name:      share.Name,
		Managed:   true,
		Mode:      share.SyncMode(),
		ModeText:  modeText(share.SyncMode(), alpha.Label, beta.Label, lang),
		State:     "missing",
		StateText: lang.T("未运行", "Not running"),
		StateHint: lang.T("配置文件里有这个共享目录，但 Mutagen 里找不到对应的同步会话。可以点\"重新创建\"。",
			"This sync is in the configuration file, but Mutagen has no matching session. Choose \"Recreate\" to start it again."),
		Alpha: alpha, Beta: beta,
		Conflicts:     []ConflictView{},
		Problems:      []ProblemView{},
		Ignores:       append([]string{}, share.Ignores...),
		IgnoreVCS:     vcs,
		IgnoreVCSText: ignoreVCSText(vcsPointer(vcs), lang),
		Missing:       true,
	}
}

func vcsPointer(ignore bool) *bool {
	if !ignore {
		return nil // 不勾选就是 Mutagen 默认：同步版本控制目录
	}
	return &ignore
}

func view(s mutagen.Session, cfg config.Config, lang i18n.Lang) View {
	alpha, beta := side(s.Alpha, cfg), side(s.Beta, cfg)
	distinguish(&alpha, &beta, lang)
	problems := len(s.Alpha.ScanProblems) + len(s.Alpha.TransitionProblems) +
		len(s.Beta.ScanProblems) + len(s.Beta.TransitionProblems)
	v := View{
		ID:                s.Identifier,
		Name:              s.Name,
		Managed:           s.Managed(),
		CreatedAt:         s.CreationTime,
		Mode:              s.Mode,
		ModeText:          modeText(s.Mode, alpha.Label, beta.Label, lang),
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
		IgnoreVCSText:     ignoreVCSText(s.Ignore.VCS, lang),
	}
	v.State, v.StateText, v.StateHint = describeState(s, alpha.Label, beta.Label, lang)
	if !v.Managed {
		v.AdoptBlock = AdoptBlockReasonIn(s, cfg, lang)
		v.Adoptable = v.AdoptBlock == ""
	}

	for _, c := range s.Conflicts {
		cv := ConflictView{Path: DisplayPath(c.Root, lang), Changes: make([]ChangeView, 0, len(c.AlphaChanges)+len(c.BetaChanges))}
		for _, ch := range c.AlphaChanges {
			cv.Changes = append(cv.Changes, ChangeView{Side: alpha.Label, Path: DisplayPath(ch.Path, lang), Text: describeChange(ch, lang)})
		}
		for _, ch := range c.BetaChanges {
			cv.Changes = append(cv.Changes, ChangeView{Side: beta.Label, Path: DisplayPath(ch.Path, lang), Text: describeChange(ch, lang)})
		}
		v.Conflicts = append(v.Conflicts, cv)
	}

	for _, e := range []struct {
		label string
		ep    mutagen.Endpoint
	}{{alpha.Label, s.Alpha}, {beta.Label, s.Beta}} {
		for _, p := range e.ep.ScanProblems {
			v.Problems = append(v.Problems, ProblemView{Side: e.label, Stage: lang.T("扫描", "scan"), Path: DisplayPath(p.Path, lang), Error: p.Error})
		}
		for _, p := range e.ep.TransitionProblems {
			v.Problems = append(v.Problems, ProblemView{Side: e.label, Stage: lang.T("写入", "write"), Path: DisplayPath(p.Path, lang), Error: p.Error})
		}
		v.ExcludedProblems += e.ep.ExcludedScanProblems + e.ep.ExcludedTransitionProblems
	}
	if v.State == "synced" || v.State == "syncing" {
		if text := issueText(v.conflictCount(), v.problemCount(), lang); text != "" {
			v.State, v.StateText, v.StateHint = "issues", text, ""
		}
	}
	return v
}

func storedSide(loc config.Location, cfg config.Config, lang i18n.Lang) Side {
	d, ok := cfg.Device(loc.DeviceID)
	if !ok {
		return Side{DeviceID: loc.DeviceID, Path: loc.Path, Label: lang.T("未知设备", "Unknown device"), OS: "linux", External: true}
	}
	return Side{DeviceID: d.ID, OS: d.OS, Label: d.Name, Host: d.Alias, Path: loc.Path}
}
func distinguish(a, b *Side, lang i18n.Lang) {
	if a.DeviceID != b.DeviceID && a.Label != b.Label {
		return
	}
	if a.OS == "windows" && b.OS == "windows" && len(a.Path) >= 2 && len(b.Path) >= 2 && !strings.EqualFold(a.Path[:2], b.Path[:2]) {
		a.Label = lang.T("本机 ", "This PC ") + strings.ToUpper(a.Path[:2])
		b.Label = lang.T("本机 ", "This PC ") + strings.ToUpper(b.Path[:2])
		return
	}
	a.Label += lang.T(" · 左侧", " · left")
	b.Label += lang.T(" · 右侧", " · right")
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

// DisplayPath 为同步根目录提供本地化名称，普通相对路径保持原样。
func DisplayPath(p string, lang i18n.Lang) string {
	if p == "" {
		return lang.T("（整个共享目录）", "(entire folder)")
	}
	return p
}

func modeText(mode, alpha, beta string, lang i18n.Lang) string {
	switch mode {
	case "two-way-safe":
		return lang.T("安全双向（发生冲突时保留两端版本）", "Two-way (safe) · Keeps both versions if changes conflict")
	case "", "default":
		return lang.T("安全双向（Mutagen 默认）", "Two-way (safe) · Mutagen default")
	case "two-way-resolved":
		return lang.F("双向同步（冲突时以 %s 为准）", "Two-way · %s takes priority in conflicts", alpha)
	case "one-way-safe":
		return lang.F("安全单向：%s → %s（保留右侧新增或修改的文件）", "One-way (safe) · %s → %s (keeps files created or edited on the right)", alpha, beta)
	case "one-way-replica":
		return lang.F("单向镜像：%s → %s（覆盖右侧改动并删除多余文件）", "One-way mirror · %s → %s (overwrites changes and deletes extra files on the right)", alpha, beta)
	default:
		return mode
	}
}

func ignoreVCSText(vcs *bool, lang i18n.Lang) string {
	switch {
	case vcs == nil:
		return lang.T("同步（Mutagen 默认）", "Synced (Mutagen default)")
	case *vcs:
		return lang.T("忽略", "Ignored")
	default:
		return lang.T("同步", "Synced")
	}
}

func describeState(s mutagen.Session, alpha, beta string, lang i18n.Lang) (state, text, hint string) {
	say := func(zh, en string) string { return lang.T(zh, en) }
	stopped := say("已停止，需要处理", "Sync halted")
	if s.Paused {
		return "paused", say("已暂停", "Paused"), ""
	}
	switch s.Status {
	case "watching":
		return "synced", say("已同步", "Synced"), say("正在监听两边的变化", "Watching both sides for changes")
	case "scanning":
		return "syncing", say("同步中", "Syncing"), say("正在扫描文件", "Scanning files")
	case "waiting-for-rescan":
		return "syncing", say("同步中", "Syncing"), say("扫描时文件还在变化，稍后重新扫描", "Files changed during the scan. Scanning again shortly.")
	case "reconciling":
		return "syncing", say("同步中", "Syncing"), say("正在比对两边的变化", "Comparing changes on both sides")
	case "staging-alpha":
		return "syncing", say("同步中", "Syncing"), lang.F("正在向 %s 传输文件", "Transferring files to %s", alpha)
	case "staging-beta":
		return "syncing", say("同步中", "Syncing"), lang.F("正在向 %s 传输文件", "Transferring files to %s", beta)
	case "transitioning":
		return "syncing", say("同步中", "Syncing"), say("正在写入改动", "Applying changes")
	case "saving":
		return "syncing", say("同步中", "Syncing"), say("正在保存同步记录", "Saving the sync state")
	case "connecting-alpha":
		return "connecting", lang.F("正在连接 %s", "Connecting to %s", alpha), remote.ErrorHint(s.LastError, lang)
	case "connecting-beta":
		return "connecting", lang.F("正在连接 %s", "Connecting to %s", beta), remote.ErrorHint(s.LastError, lang)
	case "disconnected":
		return "disconnected", say("未连接", "Not connected"), remote.ErrorHint(s.LastError, lang)
	case "halted-on-root-emptied":
		return "halted", stopped, say("有一端的目录被清空了。为防止误删另一端的文件，已停止同步。", "A folder was emptied. Syncing stopped to protect the files on the other side.")
	case "halted-on-root-deletion":
		return "halted", stopped, say("有一端的目录被删除了。为防止误删另一端的文件，已停止同步。", "A folder was deleted. Syncing stopped to protect the files on the other side.")
	case "halted-on-root-type-change":
		return "halted", stopped, say("有一端的目录变成了文件，或者文件变成了目录。为安全起见，已停止同步。", "A file replaced a folder or a folder replaced a file. Syncing stopped to protect your files.")
	default:
		return "unknown", say("未知状态", "Unknown status"), ""
	}
}

func kindName(k string, lang i18n.Lang) string {
	switch k {
	case "directory":
		return lang.T("文件夹", "folder")
	case "file":
		return lang.T("文件", "file")
	case "symlink":
		return lang.T("符号链接", "symlink")
	default:
		return lang.T("无法同步的项目", "item that can’t be synced")
	}
}

// describeChange 用一句话说明某一端做了什么改动。
func describeChange(c mutagen.Change, lang i18n.Lang) string {
	switch {
	case c.Old == nil && c.New == nil:
		return lang.T("没有改动", "No changes")
	case c.Old == nil:
		return lang.F("新建了%s", "Created a %s", kindName(c.New.Kind, lang))
	case c.New == nil:
		return lang.F("删除了%s", "Deleted the %s", kindName(c.Old.Kind, lang))
	case c.Old.Kind != c.New.Kind:
		return lang.F("把%s换成了%s", "Changed the %[1]s into a %[2]s", kindName(c.Old.Kind, lang), kindName(c.New.Kind, lang))
	case c.New.Kind == "directory":
		return lang.T("修改了文件夹里的内容", "Changed the folder's contents")
	default:
		return lang.F("修改了%s", "Modified the %s", kindName(c.New.Kind, lang))
	}
}
