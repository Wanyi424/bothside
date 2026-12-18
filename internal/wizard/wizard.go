// Package wizard 是新手向导（见 docs/design.md 第 18 节、docs/ui-redesign.md 第 7 节）。
//
// 每一步都分"检测"和"执行"两部分：
//   - 检测只读取现状。已经配置好的就沿用（必要时把沿用的别名等记进 bothside 的配置文件），不改动系统；
//   - 执行才会改动系统，并且只在用户点击按钮时进行。往 SSH 配置文件里加内容时只在末尾追加，
//     不修改原有的任何一行；遇到已有的密钥、别名都先沿用，不覆盖、不重新生成。
//
// 检测和执行都作为"操作"在后台进行（见 ops 包），页面能实时看到过程。同一时间只有一个操作：
// 开始新的检测会取消正在进行的检测；执行期间不接受新的检测或执行。检测从某一步开始按顺序进行，
// 遇到第一个没完成的步骤就停下，后面的步骤标为"等前一项完成"。
package wizard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"bothside/internal/config"
	"bothside/internal/mutagen"
	"bothside/internal/ops"
	"bothside/internal/system"
	"bothside/internal/tailscale"
)

// Remote 在 Mac 上执行命令（正式运行时就是 *remote.SSH）。
type Remote interface {
	Run(ctx context.Context, host, script string, args ...string) ([]byte, error)
	Ping(ctx context.Context, host string) error
	PingFrom(ctx context.Context, via, target string) error
}

// Daemon 是 Mutagen 同步服务。
type Daemon interface {
	DaemonStart(ctx context.Context) error
	List(ctx context.Context) ([]mutagen.Session, error)
}

// Wizard 执行向导的各个步骤。
type Wizard struct {
	Store     *config.Store
	SSH       Remote // 找不到 ssh 程序时为 nil
	Tailscale func(ctx context.Context) (tailscale.Status, error)
	Daemon    Daemon // 找不到 Mutagen 时为 nil
	System    system.System
	// Port 是控制面板正在使用的端口，Exe 是 bothside.exe 的位置，用于防火墙规则。
	Port int
	Exe  string
	Ops  *ops.Manager
	// OnChange 在步骤状态变化时调用，页面据此实时刷新。
	OnChange func(State)

	mu      sync.Mutex
	states  map[string]StepState
	current *ops.Op // 最近一次的检测或执行，可能已经结束
	running string  // 正在执行的步骤；为空表示没有在执行（可能在检测）
}

// 步骤的编号，顺序就是向导的顺序。
const (
	StepPassword    = "password"
	StepTailscale   = "tailscale"
	StepMac         = "mac"
	StepRemoteLogin = "remote-login"
	StepWinToMac    = "win-to-mac"
	StepMacKey      = "mac-key"
	StepWindowsSSH  = "windows-ssh"
	StepMacToWin    = "mac-to-win"
	StepSync        = "sync"
)

// Steps 是全部步骤，按向导的顺序排列。
var Steps = []struct{ ID, Title string }{
	{StepPassword, "设置访问密码"},
	{StepTailscale, "连接 Tailscale"},
	{StepMac, "选择 Mac"},
	{StepRemoteLogin, "Mac 的远程登录"},
	{StepWinToMac, "Windows 登录 Mac"},
	{StepMacKey, "Mac 端的密钥"},
	{StepWindowsSSH, "Windows 的 SSH 服务和防火墙"},
	{StepMacToWin, "Mac 登录 Windows"},
	{StepSync, "同步服务和开机自启"},
}

func stepIndex(id string) int {
	for i, s := range Steps {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// 步骤的状态。
const (
	StatusDone      = "done"      // 已完成
	StatusTodo      = "todo"      // 需要操作
	StatusError     = "error"     // 检测出错
	StatusBlocked   = "blocked"   // 需要先完成前面的步骤
	StatusChecking  = "checking"  // 正在检测
	StatusWaiting   = "waiting"   // 前面有步骤没完成，这一步还没检测
	StatusUnchecked = "unchecked" // 还没检测过
)

// StepState 是一个步骤的状态。
type StepState struct {
	ID        string     `json:"id"`
	Status    string     `json:"status"`
	Text      string     `json:"text,omitempty"`
	Detail    string     `json:"detail,omitempty"`
	Data      any        `json:"data,omitempty"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"`
}

// State 是向导的全部状态。
type State struct {
	Steps []StepState `json:"steps"`
	// OpID 是最近一次检测或执行的操作编号，Busy 表示它还在进行。
	OpID string `json:"opId,omitempty"`
	Busy bool   `json:"busy"`
	// Running 是正在执行的步骤（检测时为空）。
	Running string `json:"running,omitempty"`
}

// InputError 表示用户填写的内容有问题。
type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

func inputErr(format string, args ...any) error {
	return &InputError{Message: fmt.Sprintf(format, args...)}
}

// BusyError 表示正在执行另一个步骤。
type BusyError struct{ Step string }

func (e *BusyError) Error() string {
	return fmt.Sprintf("正在执行「%s」，请等它完成", Steps[stepIndex(e.Step)].Title)
}

// ErrNeedsLocal 表示这一步要在 Windows 本机上操作（会弹出管理员确认框）。
var ErrNeedsLocal = errors.New("这一步会在 Windows 上弹出管理员确认框，请在 Windows 本机上打开控制面板操作")

// State 返回向导当前的状态。
func (w *Wizard) State() State {
	w.mu.Lock()
	defer w.mu.Unlock()
	st := State{Running: w.running}
	for _, s := range Steps {
		if v, ok := w.states[s.ID]; ok {
			st.Steps = append(st.Steps, v)
		} else {
			st.Steps = append(st.Steps, StepState{ID: s.ID, Status: StatusUnchecked})
		}
	}
	if w.current != nil {
		st.OpID = w.current.ID()
		st.Busy = w.current.Status() == ops.Running
	}
	return st
}

func (w *Wizard) publish() {
	if w.OnChange != nil {
		w.OnChange(w.State())
	}
}

// setStates 记录检测结果。只有 op 仍是当前操作时才记录，已被取消的旧检测不会覆盖新结果。
func (w *Wizard) setStates(op *ops.Op, states ...StepState) {
	w.mu.Lock()
	if w.current != op {
		w.mu.Unlock()
		return
	}
	if w.states == nil {
		w.states = map[string]StepState{}
	}
	for _, s := range states {
		w.states[s.ID] = s
	}
	w.mu.Unlock()
	w.publish()
}

// StartCheck 从 from 这一步开始检测。正在检测时取消旧的检测；正在执行时返回 BusyError。
func (w *Wizard) StartCheck(from string) (*ops.Op, error) {
	start := stepIndex(from)
	if start < 0 {
		return nil, inputErr("未知的步骤：%s", from)
	}
	return w.start("", "检测设置状态", 5*time.Minute, func(ctx context.Context, op *ops.Op) error {
		return w.checkFrom(ctx, op, start)
	})
}

// StartRun 执行某一步，成功后从这一步开始重新检测。local 表示请求来自 Windows 本机。
func (w *Wizard) StartRun(id string, input json.RawMessage, local bool) (*ops.Op, error) {
	i := stepIndex(id)
	if i < 0 {
		return nil, inputErr("未知的步骤：%s", id)
	}
	if id == StepWindowsSSH && !local {
		return nil, ErrNeedsLocal
	}
	return w.start(id, Steps[i].Title, 20*time.Minute, func(ctx context.Context, op *ops.Op) error {
		if err := w.run(ctx, id, input); err != nil {
			return err
		}
		return w.checkFrom(ctx, op, i)
	})
}

func (w *Wizard) start(runStep, title string, timeout time.Duration, fn func(ctx context.Context, op *ops.Op) error) (*ops.Op, error) {
	w.mu.Lock()
	prev := w.current
	if prev != nil && prev.Status() == ops.Running {
		if w.running != "" {
			w.mu.Unlock()
			return nil, &BusyError{Step: w.running}
		}
		prev.Cancel() // 新的检测或执行取代正在进行的检测
	}
	op := w.Ops.Start("wizard", title, timeout, func(ctx context.Context, op *ops.Op) (any, error) {
		if prev != nil {
			<-prev.Done() // 等被取消的检测真正结束，两个操作不会同时改动配置
		}
		return nil, fn(ctx, op)
	})
	w.current = op
	w.running = runStep
	w.mu.Unlock()
	w.publish()

	go func() {
		<-op.Done()
		w.mu.Lock()
		if w.current == op {
			w.running = ""
		}
		w.mu.Unlock()
		w.publish()
	}()
	return op, nil
}

// checkFrom 从第 start 步开始依次检测，遇到第一个没完成的步骤就停下。
func (w *Wizard) checkFrom(ctx context.Context, op *ops.Op, start int) error {
	for i := start; i < len(Steps); i++ {
		id := Steps[i].ID
		if err := ctx.Err(); err != nil {
			return err
		}
		op.Step("检测：" + Steps[i].Title)
		w.setStates(op, StepState{ID: id, Status: StatusChecking})
		stepCtx, cancel := context.WithTimeout(ctx, time.Minute)
		s := w.check(stepCtx, id)
		cancel()
		if err := ctx.Err(); err != nil {
			w.setStates(op, StepState{ID: id, Status: StatusUnchecked})
			return err
		}
		now := time.Now()
		s.CheckedAt = &now
		switch s.Status {
		case StatusDone:
			op.Log(ops.KindInfo, "✓ "+s.Text)
		case StatusError:
			op.Log(ops.KindError, "✗ "+s.Text+"："+s.Detail)
		default:
			op.Log(ops.KindWarn, "! "+s.Text)
		}
		if s.Status == StatusDone {
			w.setStates(op, s)
			continue
		}
		rest := []StepState{s}
		for _, r := range Steps[i+1:] {
			rest = append(rest, StepState{ID: r.ID, Status: StatusWaiting})
		}
		w.setStates(op, rest...)
		return nil
	}
	return nil
}

func (w *Wizard) check(ctx context.Context, id string) StepState {
	var s StepState
	switch id {
	case StepPassword:
		s = w.checkPassword()
	case StepTailscale:
		s = w.checkTailscale(ctx)
	case StepMac:
		s = w.checkMac(ctx)
	case StepRemoteLogin:
		s = w.checkRemoteLogin(ctx)
	case StepWinToMac:
		s = w.checkWinToMac(ctx)
	case StepMacKey:
		s = w.checkMacKey(ctx)
	case StepWindowsSSH:
		s = w.checkWindowsSSH(ctx)
	case StepMacToWin:
		s = w.checkMacToWin(ctx)
	case StepSync:
		s = w.checkSync(ctx)
	default:
		s = StepState{Status: StatusError, Text: "未知的步骤：" + id}
	}
	s.ID = id
	return s
}

// run 执行某一步。
func (w *Wizard) run(ctx context.Context, id string, input json.RawMessage) error {
	switch id {
	case StepMac:
		return w.runMac(ctx, input)
	case StepWinToMac:
		return w.runWinToMac(ctx, input)
	case StepMacKey:
		return w.runMacKey(ctx)
	case StepWindowsSSH:
		return w.runWindowsSSH(ctx, input)
	case StepMacToWin:
		return w.runMacToWin(ctx, input)
	case StepSync:
		return w.runSync(ctx, input)
	default:
		return inputErr("这一步不需要执行操作")
	}
}

func done(text string, data any) StepState {
	return StepState{Status: StatusDone, Text: text, Data: data}
}

func todo(text, detail string, data any) StepState {
	return StepState{Status: StatusTodo, Text: text, Detail: detail, Data: data}
}

func failed(text string, err error) StepState {
	return StepState{Status: StatusError, Text: text, Detail: err.Error()}
}

func blocked(text string) StepState { return StepState{Status: StatusBlocked, Text: text} }

func decode(input json.RawMessage, v any) error {
	if len(input) == 0 {
		return nil
	}
	if err := json.Unmarshal(input, v); err != nil {
		return inputErr("提交的内容格式不正确")
	}
	return nil
}

// ---- 第 1 步：访问密码 ----

func (w *Wizard) checkPassword() StepState {
	if w.Store.Get().Panel.PasswordHash != "" {
		return done("已设置访问密码", nil)
	}
	return todo("还没有设置访问密码", "从 Mac 打开控制面板时需要输入这个密码。", nil)
}

// ---- 第 2 步：Tailscale ----

func (w *Wizard) checkTailscale(ctx context.Context) StepState {
	st, err := w.Tailscale(ctx)
	switch {
	case errors.Is(err, tailscale.ErrNotInstalled):
		return todo("没有找到 Tailscale",
			"请到 https://tailscale.com/download 下载安装 Tailscale，并在 Windows 和 Mac 上用同一个账号登录。完成后点\"重新检测\"。", nil)
	case err != nil:
		return failed("无法读取 Tailscale 的状态", err)
	case st.BackendState != "Running":
		return todo("Tailscale 已安装，但还没有连接",
			"请打开 Tailscale 并登录（当前状态："+st.BackendState+"）。完成后点\"重新检测\"。", nil)
	}
	ip := st.Self.IPv4()
	user, _ := w.System.User()
	if err := w.Store.Update(func(c *config.Config) {
		c.Windows.TailscaleIP = ip
		c.Windows.User = user.Name
	}); err != nil {
		return failed("保存配置失败", err)
	}
	return done(fmt.Sprintf("Tailscale 已连接：这台 Windows 是 %s（%s）", st.Self.ShortName(), ip), nil)
}

// ---- 第 3 步：选择 Mac ----

// MacChoice 是 Tailscale 网络里的一台 Mac。
type MacChoice struct {
	Name   string `json:"name"`
	IP     string `json:"ip"`
	Online bool   `json:"online"`
	// SuggestedUser 是从 Windows 已有 SSH 配置里找到的登录用户名。
	SuggestedUser string `json:"suggestedUser,omitempty"`
}

func (w *Wizard) checkMac(ctx context.Context) StepState {
	st, err := w.Tailscale(ctx)
	if err != nil || st.BackendState != "Running" {
		return blocked("请先完成「连接 Tailscale」")
	}
	hosts := w.windowsSSHHosts()
	var choices []MacChoice
	for _, p := range st.Macs() {
		c := MacChoice{Name: p.ShortName(), IP: p.IPv4(), Online: p.Online}
		if h, ok := findHost(hosts, p); ok {
			c.SuggestedUser = h.User
		}
		choices = append(choices, c)
	}
	cfg := w.Store.Get()
	data := map[string]any{"macs": choices, "selectedIp": cfg.Mac.TailscaleIP, "user": cfg.Mac.User}
	if cfg.Mac.TailscaleIP != "" && cfg.Mac.User != "" {
		return done(fmt.Sprintf("已选择 %s（%s），登录用户名 %s", cfg.Mac.TailscaleName, cfg.Mac.TailscaleIP, cfg.Mac.User), data)
	}
	if len(choices) == 0 {
		return todo("Tailscale 网络里没有找到 Mac",
			"请确认 Mac 已经安装 Tailscale，并且和这台 Windows 用同一个账号登录。完成后点\"重新检测\"。", data)
	}
	return todo("请选择要连接的 Mac，并填写 Mac 的登录用户名", "", data)
}

func (w *Wizard) runMac(ctx context.Context, input json.RawMessage) error {
	var in struct {
		IP   string `json:"ip"`
		User string `json:"user"`
	}
	if err := decode(input, &in); err != nil {
		return err
	}
	if in.User == "" || containsSpace(in.User) {
		return inputErr("请填写 Mac 的登录用户名（就是 Mac 终端里 whoami 显示的名字，不含空格）")
	}
	ops.From(ctx).Step("确认这台 Mac 在 Tailscale 网络里")
	st, err := w.Tailscale(ctx)
	if err != nil {
		return err
	}
	peer, ok := st.FindPeer(in.IP)
	if !ok || peer.OS != "macOS" {
		return inputErr("Tailscale 网络里没有地址为 %s 的 Mac", in.IP)
	}
	current := w.Store.Get()
	if current.Mac.SSHAlias != "" && (current.Mac.TailscaleIP != in.IP || current.Mac.User != in.User) {
		for _, share := range current.Shares {
			a, b := share.Locations()
			if a.DeviceID == config.LegacyMacID || b.DeviceID == config.LegacyMacID {
				return inputErr("当前 Mac 仍被任务使用。要连接另一台设备，请从「管理连接」添加。")
			}
		}
	}
	ops.From(ctx).Step("保存选择")
	return w.Store.Update(func(c *config.Config) {
		if c.Mac.TailscaleIP != in.IP || c.Mac.User != in.User {
			c.Mac = config.Mac{}
			// 换了一台 Mac：之前的 SSH 配置都不再适用。
			c.Mac.SSHAlias, c.Mac.HostKeyFingerprint = "", ""
			c.Windows.MacSideAlias, c.Windows.MacSideKey = "", ""
		}
		c.Mac.TailscaleIP, c.Mac.TailscaleName, c.Mac.User = in.IP, peer.ShortName(), in.User
	})
}

// ---- 第 4 步：Mac 的远程登录 ----

func (w *Wizard) checkRemoteLogin(ctx context.Context) StepState {
	cfg := w.Store.Get()
	if cfg.Mac.TailscaleIP == "" {
		return blocked("请先完成「选择 Mac」")
	}
	addr := net.JoinHostPort(cfg.Mac.TailscaleIP, "22")
	log := ops.From(ctx)
	log.Log(ops.KindCommand, "连接 "+addr+"（TCP，最多等 8 秒）")
	start := time.Now()
	d := net.Dialer{Timeout: 8 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		log.Log(ops.KindStderr, err.Error())
		return todo("无法连接 Mac 的 SSH 端口", remoteLoginGuide+"\n\n（原始信息："+err.Error()+"）", nil)
	}
	conn.Close()
	log.Log(ops.KindStdout, fmt.Sprintf("已连接，用时 %.1f 秒", time.Since(start).Seconds()))
	return done("Mac 已开启远程登录", remoteLoginTip)
}

const remoteLoginGuide = `请在 Mac 上开启"远程登录"：
1. 打开"系统设置"→"通用"→"共享"；
2. 打开"远程登录"开关；
3. 如果要共享"文稿""桌面""下载"等文件夹，点"远程登录"旁边的 ⓘ，勾选"允许远程用户完全磁盘访问"。
如果 Mac 在睡眠，请先唤醒它。完成后点"重新检测"。`

const remoteLoginTip = `提示：如果要共享"文稿""桌面""下载"等文件夹，需要在 Mac 的"远程登录"设置里勾选"允许远程用户完全磁盘访问"。`

// ---- 第 9 步：同步服务和开机自启 ----

func (w *Wizard) checkSync(ctx context.Context) StepState {
	autostart, _ := w.System.Autostart()
	data := map[string]any{"autostart": autostart}
	if w.Daemon == nil {
		return StepState{Status: StatusError, Text: "找不到内置的 Mutagen", Detail: "请重新安装 bothside。", Data: data}
	}
	if _, err := w.Daemon.List(ctx); err != nil {
		if errors.Is(err, mutagen.ErrDaemonNotRunning) {
			return todo("同步服务没有运行", "", data)
		}
		return StepState{Status: StatusError, Text: "无法读取同步服务的状态", Detail: err.Error(), Data: data}
	}
	text := "同步服务正在运行；"
	if autostart {
		text += "已设置开机自启"
	} else {
		text += "没有设置开机自启"
	}
	return done(text, data)
}

func (w *Wizard) runSync(ctx context.Context, input json.RawMessage) error {
	var in struct {
		Autostart bool `json:"autostart"`
	}
	if err := decode(input, &in); err != nil {
		return err
	}
	if w.Daemon == nil {
		return errors.New("找不到内置的 Mutagen，请重新安装 bothside")
	}
	log := ops.From(ctx)
	log.Step("启动同步服务")
	if err := w.Daemon.DaemonStart(ctx); err != nil {
		return fmt.Errorf("启动同步服务失败：%w", err)
	}
	if in.Autostart {
		log.Step("设置开机自启（在注册表 HKCU\\...\\Run 里添加 bothside）")
	} else {
		log.Step("关闭开机自启")
	}
	if err := w.System.SetAutostart(in.Autostart); err != nil {
		return fmt.Errorf("设置开机自启失败：%w", err)
	}
	return w.Store.Update(func(c *config.Config) { c.Autostart = in.Autostart })
}

func containsSpace(s string) bool {
	for _, r := range s {
		if r == ' ' || r == '\t' {
			return true
		}
	}
	return false
}
