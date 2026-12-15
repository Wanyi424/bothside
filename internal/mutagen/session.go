package mutagen

import "encoding/json"

// bothside 创建的会话带有这个标签，用来和手动创建的会话区分。
const (
	ManagedLabelKey   = "managed-by"
	ManagedLabelValue = "bothside"
)

// 以下结构对应 `mutagen sync list --template "{{ json . }}"` 的输出，
// 字段名取自 Mutagen 0.18.1 源码 pkg/api/models/synchronization。只保留 bothside 用到的字段。

// Session 是一个同步会话。
type Session struct {
	Identifier   string            `json:"identifier"`
	CreationTime string            `json:"creationTime"`
	Name         string            `json:"name"`
	Labels       map[string]string `json:"labels"`
	Paused       bool              `json:"paused"`
	// Status 取值见 Mutagen 源码 pkg/synchronization/state.go，例如 watching、connecting-beta。
	Status string `json:"status"`
	// Mode 例如 two-way-safe。
	Mode   string   `json:"mode"`
	Ignore Ignore   `json:"ignore"`
	Alpha  Endpoint `json:"alpha"`
	Beta   Endpoint `json:"beta"`

	// 以下字段只在会话未暂停时出现。
	LastError         string     `json:"lastError"`
	SuccessfulCycles  uint64     `json:"successfulCycles"`
	Conflicts         []Conflict `json:"conflicts"`
	ExcludedConflicts uint64     `json:"excludedConflicts"`

	// UnsupportedSettings 列出手动会话中接管时无法原样重建的设置。
	UnsupportedSettings []string `json:"-"`
}

func (s *Session) Managed() bool {
	return s.Labels[ManagedLabelKey] == ManagedLabelValue
}

// UnmarshalJSON 直接解码单个会话。只有手动会话需要额外检查未知设置，
// 避免为已管理的会话再构造一整份包含冲突、文件和进度的通用对象。
func (s *Session) UnmarshalJSON(data []byte) error {
	type fields Session
	if err := json.Unmarshal(data, (*fields)(s)); err != nil {
		return err
	}
	s.UnsupportedSettings = nil
	if !s.Managed() {
		var raw map[string]any
		if err := json.Unmarshal(data, &raw); err == nil {
			s.UnsupportedSettings = unsupportedSettings(raw)
		}
	}
	return nil
}

// Ignore 是会话的忽略设置。
type Ignore struct {
	Paths []string `json:"paths"`
	// VCS 为 nil 表示使用 Mutagen 的默认行为（同步版本控制目录）。
	VCS *bool `json:"vcs"`
}

// Endpoint 是会话的一端。bothside 创建的会话中，alpha 是 Windows 本机，beta 是 Mac。
type Endpoint struct {
	// Protocol 是连接方式：local 表示本机，ssh 表示通过 SSH 连接。
	Protocol  string `json:"protocol"`
	User      string `json:"user"`
	Host      string `json:"host"`
	Port      uint16 `json:"port"`
	Path      string `json:"path"`
	Connected bool   `json:"connected"`

	// 以下字段只在已连接时出现。
	Scanned                    bool             `json:"scanned"`
	Directories                uint64           `json:"directories"`
	Files                      uint64           `json:"files"`
	TotalFileSize              uint64           `json:"totalFileSize"`
	ScanProblems               []Problem        `json:"scanProblems"`
	ExcludedScanProblems       uint64           `json:"excludedScanProblems"`
	TransitionProblems         []Problem        `json:"transitionProblems"`
	ExcludedTransitionProblems uint64           `json:"excludedTransitionProblems"`
	StagingProgress            *StagingProgress `json:"stagingProgress"`
}

// Problem 是扫描或写入时遇到的错误。
type Problem struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Conflict 是一个冲突：同一位置在两端都被改动了。
type Conflict struct {
	Root         string   `json:"root"`
	AlphaChanges []Change `json:"alphaChanges"`
	BetaChanges  []Change `json:"betaChanges"`
}

// Change 是某一端在某个位置上的改动。Old 或 New 为 nil 表示不存在（新建或删除）。
type Change struct {
	Path string `json:"path"`
	Old  *Entry `json:"old"`
	New  *Entry `json:"new"`
}

// Entry 是一个文件系统条目。Kind 取值：directory、file、symlink、untracked、problematic、phantom-directory。
type Entry struct {
	Kind string `json:"kind"`
}

// StagingProgress 是正在传输文件时的进度。
type StagingProgress struct {
	Path          string `json:"path"`
	ReceivedFiles uint64 `json:"receivedFiles"`
	ExpectedFiles uint64 `json:"expectedFiles"`
	ReceivedSize  uint64 `json:"receivedSize"`
	ExpectedSize  uint64 `json:"expectedSize"`
}
