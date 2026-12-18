package ops

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"bothside/internal/i18n"
)

// Status 是操作的状态。
type Status string

const (
	Running   Status = "running"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
	Canceled  Status = "canceled"
)

// 步骤的状态。
const (
	StepRunning  = "running"
	StepDone     = "done"
	StepSkipped  = "skipped"
	StepFailed   = "failed"
	StepCanceled = "canceled"
)

// Step 是操作里的一步。
type Step struct {
	Title      string     `json:"title"`
	Status     string     `json:"status"`
	FirstSeq   int        `json:"firstSeq"` // 本步标题所在行，同一毫秒内也能区分不同步骤
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// Line 是过程记录里的一行。Seq 从 1 开始递增，页面断线重连后据此只取新的内容。
type Line struct {
	Seq  int       `json:"seq"`
	Time time.Time `json:"time"`
	Kind Kind      `json:"kind"`
	Text string    `json:"text"`
}

// Summary 是操作的概况，用于操作记录列表。
type Summary struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Title      string     `json:"title"`
	ShareName  string     `json:"shareName,omitempty"`
	DeviceID   string     `json:"deviceId,omitempty"`
	Status     Status     `json:"status"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Error      string     `json:"error,omitempty"`
	// Current 是正在进行的那一步。
	Current string `json:"current,omitempty"`
}

// Snapshot 是操作在某一时刻的完整状态。Lines 只包含 Seq 大于请求值的行。
type Snapshot struct {
	Summary
	Steps   []Step `json:"steps"`
	Lines   []Line `json:"lines"`
	LastSeq int    `json:"lastSeq"`
	// Dropped 是因为过程太长而丢弃的最早的行数。
	Dropped int `json:"dropped,omitempty"`
	Result  any `json:"result,omitempty"`
}

// maxLines 是一个操作最多保留的行数，超出时丢弃最早的行。
const maxLines = 5000

// Op 是一次操作。
type Op struct {
	id     string
	kind   string
	title  string
	lang   i18n.Lang // 开始这个操作的页面所用的语言
	mgr    *Manager
	cancel context.CancelFunc
	done   chan struct{}

	mu         sync.Mutex
	shareName  string
	deviceID   string
	status     Status
	startedAt  time.Time
	finishedAt time.Time
	err        string
	steps      []Step
	lines      []Line // 写满后循环使用，序号 n 对应下标 (n-1)%maxLines
	lastSeq    int
	dropped    int
	result     any
	changed    chan struct{} // 读取快照时按需创建，下次有变化时关闭
}

// ID 返回操作的编号。
func (o *Op) ID() string { return o.id }

// Done 在操作结束时关闭。
func (o *Op) Done() <-chan struct{} { return o.done }

// Cancel 取消操作。正在执行的命令会被结束。
func (o *Op) Cancel() { o.cancel() }

func (o *Op) SetDeviceID(id string) {
	o.mu.Lock()
	o.deviceID = id
	o.mu.Unlock()
}

// SetShareName 关联共享目录。接管和修改规则都会更换会话编号，名称保持不变。
// 在第一步开始前设置，随步骤一起发布。
func (o *Op) SetShareName(name string) {
	o.mu.Lock()
	o.shareName = name
	o.mu.Unlock()
}

// Step 开始新的一步；正在进行的上一步算作完成。
func (o *Op) Step(title string) {
	o.mu.Lock()
	now := time.Now()
	o.finishRunningStep(StepDone, now)
	o.steps = append(o.steps, Step{Title: title, Status: StepRunning, FirstSeq: o.lastSeq + 1, StartedAt: now})
	o.appendLine(KindInfo, "▶ "+title, now)
	o.notifyLocked()
	o.mu.Unlock()
	o.mgr.changed()
}

// FinishStep 记录本步的实际结果。即使本步失败，也可以继续检查其余项目。
func (o *Op) FinishStep(status string) {
	o.mu.Lock()
	o.finishRunningStep(status, time.Now())
	o.notifyLocked()
	o.mu.Unlock()
}

// Log 记一行内容。
func (o *Op) Log(kind Kind, text string) {
	o.mu.Lock()
	for line := range strings.SplitSeq(strings.TrimRight(text, "\n"), "\n") {
		o.appendLine(kind, clip(strings.TrimRight(line, "\r")), time.Now())
	}
	o.notifyLocked()
	o.mu.Unlock()
}

// SetResult 设置操作的结果，页面在操作完成后读取。
func (o *Op) SetResult(v any) {
	o.mu.Lock()
	o.result = v
	o.notifyLocked()
	o.mu.Unlock()
}

// Status 返回操作当前的状态。
func (o *Op) Status() Status {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.status
}

// Err 返回操作失败的原因。
func (o *Op) Err() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.err
}

// Summary 返回操作的概况。
func (o *Op) Summary() Summary {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.summaryLocked()
}

// Snapshot 返回操作的完整状态，Lines 只包含 Seq 大于 after 的行；
// 同时返回一个在下次变化时关闭的通道。
func (o *Op) Snapshot(after int) (Snapshot, <-chan struct{}) {
	o.mu.Lock()
	defer o.mu.Unlock()
	s := Snapshot{
		Summary: o.summaryLocked(),
		Steps:   append([]Step{}, o.steps...),
		LastSeq: o.lastSeq,
		Dropped: o.dropped,
		Result:  o.result,
	}
	// 跳过已丢弃和已接收的行。跨过缓冲区末尾时，剩余的行在开头。
	skip := max(after, o.dropped)
	s.Lines = make([]Line, max(0, o.lastSeq-skip))
	if len(s.Lines) > 0 {
		start := skip % maxLines
		n := copy(s.Lines, o.lines[start:])
		copy(s.Lines[n:], o.lines[:start])
	}
	if o.changed == nil {
		o.changed = make(chan struct{})
	}
	return s, o.changed
}

func (o *Op) summaryLocked() Summary {
	s := Summary{ID: o.id, Kind: o.kind, Title: o.title, ShareName: o.shareName, DeviceID: o.deviceID, Status: o.status, StartedAt: o.startedAt, Error: o.err}
	if !o.finishedAt.IsZero() {
		t := o.finishedAt
		s.FinishedAt = &t
	}
	if n := len(o.steps); n > 0 && o.steps[n-1].Status == StepRunning {
		s.Current = o.steps[n-1].Title
	}
	return s
}

func (o *Op) appendLine(kind Kind, text string, at time.Time) {
	o.lastSeq++
	line := Line{Seq: o.lastSeq, Time: at, Kind: kind, Text: text}
	if len(o.lines) < maxLines {
		o.lines = append(o.lines, line)
		return
	}
	o.lines[o.dropped%maxLines] = line
	o.dropped++
}

func (o *Op) finishRunningStep(status string, at time.Time) {
	if n := len(o.steps); n > 0 && o.steps[n-1].Status == StepRunning {
		o.steps[n-1].Status = status
		o.steps[n-1].FinishedAt = &at
	}
}

func (o *Op) notifyLocked() {
	// 两次读取之间无论写入多少行，都只需唤醒一次等待中的页面。
	if o.changed != nil {
		close(o.changed)
		o.changed = nil
	}
}

func (o *Op) finish(result any, err error, ctxErr error) {
	o.mu.Lock()
	now := time.Now()
	o.finishedAt = now
	switch {
	case err == nil:
		o.status = Succeeded
		o.finishRunningStep(StepDone, now)
		if result != nil {
			o.result = result
		}
	case ctxErr != nil && errors.Is(err, context.Canceled):
		o.status = Canceled
		o.err = o.lang.T("操作已取消", "Operation canceled")
		o.finishRunningStep(StepCanceled, now)
	default:
		o.status = Failed
		o.err = err.Error()
		o.finishRunningStep(StepFailed, now)
		o.appendLine(KindError, o.err, now)
	}
	o.notifyLocked()
	o.mu.Unlock()
	close(o.done)
}

// Manager 管理全部操作，保留最近的 keep 个已结束的操作。
type Manager struct {
	Logger *slog.Logger
	// OnChange 在操作开始、换步骤、结束时调用（不含每一行输出），用于通知页面刷新操作列表。
	OnChange func()

	mu   sync.Mutex
	ops  []*Op // 按开始时间排列
	seq  int
	keep int
}

// NewManager 创建操作管理器。
func NewManager(logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Manager{Logger: logger, keep: 50}
}

// Func 是操作要执行的内容。ctx 里带有这个操作，在其中执行的命令会自动记录。
type Func func(ctx context.Context, op *Op) (result any, err error)

// Start 在后台开始一个操作，立即返回。kind 是操作的类别（比如 wizard、share），
// timeout 是最长执行时间。
func (m *Manager) Start(kind, title string, timeout time.Duration, fn Func) *Op {
	return m.StartIn(context.Background(), kind, title, timeout, fn)
}

// StartIn 和 Start 相同，操作里的说明文字使用 ctx 所带的语言（没有时是中文）。
func (m *Manager) StartIn(ctx context.Context, kind, title string, timeout time.Duration, fn Func) *Op {
	lang := i18n.From(ctx)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	m.mu.Lock()
	m.seq++
	op := &Op{
		id:        fmt.Sprintf("op%d-%d", time.Now().Unix(), m.seq),
		kind:      kind,
		title:     title,
		lang:      lang,
		mgr:       m,
		cancel:    cancel,
		done:      make(chan struct{}),
		status:    Running,
		startedAt: time.Now(),
	}
	m.ops = append(m.ops, op)
	m.trimLocked()
	m.mu.Unlock()
	m.changed()

	go func() {
		defer cancel()
		var (
			result any
			err    error
		)
		func() {
			defer func() {
				if p := recover(); p != nil {
					err = fmt.Errorf("%s: %v", lang.T("内部错误", "Internal error"), p)
				}
			}()
			result, err = fn(i18n.With(With(ctx, op), lang), op)
		}()
		op.finish(result, err, ctx.Err())
		m.logFinished(op)
		m.changed()
	}()
	return op
}

// Get 按编号查找操作。
func (m *Manager) Get(id string) (*Op, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, op := range m.ops {
		if op.id == id {
			return op, true
		}
	}
	return nil, false
}

// List 返回全部操作的概况，最新的在前。
func (m *Manager) List() []Summary {
	return m.Search("")
}

// Search 在已保留的操作中查找标题、步骤和输出，只向页面返回匹配的摘要。
func (m *Manager) Search(query string) []Summary {
	query = strings.ToLower(strings.TrimSpace(query))
	m.mu.Lock()
	ops := append([]*Op(nil), m.ops...)
	m.mu.Unlock()
	list := make([]Summary, 0, len(ops))
	for i := len(ops) - 1; i >= 0; i-- {
		op := ops[i]
		op.mu.Lock()
		if query == "" || op.matchesLocked(query) {
			list = append(list, op.summaryLocked())
		}
		op.mu.Unlock()
	}
	return list
}

func (o *Op) matchesLocked(query string) bool {
	has := func(s string) bool { return strings.Contains(strings.ToLower(s), query) }
	if has(o.title) || has(o.shareName) || has(o.err) {
		return true
	}
	for _, step := range o.steps {
		if has(step.Title) {
			return true
		}
	}
	for _, line := range o.lines {
		if has(line.Text) {
			return true
		}
	}
	return false
}

func (m *Manager) changed() {
	if m.OnChange != nil {
		m.OnChange()
	}
}

// trimLocked 只保留最近 keep 个已结束的操作；进行中的操作都保留。
func (m *Manager) trimLocked() {
	finished := 0
	for _, op := range m.ops {
		if op.Status() != Running {
			finished++
		}
	}
	if finished <= m.keep {
		return
	}
	drop := finished - m.keep
	kept := m.ops[:0]
	for _, op := range m.ops {
		if drop > 0 && op.Status() != Running {
			drop--
			continue
		}
		kept = append(kept, op)
	}
	clear(m.ops[len(kept):])
	m.ops = kept
}

// logFinished 把操作的结果写进日志文件；失败时附上完整过程，便于事后排查。
func (m *Manager) logFinished(op *Op) {
	summary := op.Summary()
	dur := summary.FinishedAt.Sub(summary.StartedAt).Round(100 * time.Millisecond)
	switch summary.Status {
	case Succeeded:
		m.Logger.Info("操作完成", "操作", summary.Title, "用时", dur.String())
	case Canceled:
		m.Logger.Info("操作已取消", "操作", summary.Title, "用时", dur.String())
	default:
		snap, _ := op.Snapshot(0)
		var b strings.Builder
		for _, l := range snap.Lines {
			fmt.Fprintf(&b, "\n  %s [%s] %s", l.Time.Format("15:04:05.000"), l.Kind, l.Text)
		}
		m.Logger.Error("操作失败", "操作", snap.Title, "用时", dur.String(), "错误", snap.Error, "过程", b.String())
	}
}
