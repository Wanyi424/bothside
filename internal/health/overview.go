// Package health 检测整条链路的状态，供总览页显示（见 docs/design.md 第 17.2 节）。
package health

import (
	"context"
	"errors"
	"sync"
	"time"

	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/mutagen"
	"bothside/internal/ops"
	"bothside/internal/remote"
	"bothside/internal/sessions"
	"bothside/internal/tailscale"
)

// Lister 读取同步会话。
type Lister interface {
	List(ctx context.Context) ([]mutagen.Session, error)
}

// Pinger 检测 SSH 免密登录。
type Pinger interface {
	Ping(ctx context.Context, host string) error
	Probe(ctx context.Context, via, target string, onMac func()) error
}

// Deps 是检测用到的组件。找不到 Mutagen 或 ssh 时对应项为 nil，检测结果里会说明。
type Deps struct {
	Store     *config.Store
	Mutagen   Lister
	SSH       Pinger
	Tailscale func(ctx context.Context) (tailscale.Status, error)
}

// Item 是一项检测的结果。
type Item struct {
	// State：ok 正常；warning 需要注意；error 有问题；skipped 未检测；unconfigured 还没配置。
	State  string `json:"state"`
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
	// Action 是页面上可以直接点的处理按钮：start-daemon、restart-daemon、wizard。
	Action string `json:"action,omitempty"`
}

// Overview 是总览页的全部内容。
type Overview struct {
	Checking     bool              `json:"checking,omitempty"`
	WindowsToMac Item              `json:"windowsToMac"`
	MacToWindows Item              `json:"macToWindows"`
	SyncService  Item              `json:"syncService"`
	Devices      Item              `json:"devices"`
	Shares       *sessions.Summary `json:"shares,omitempty"`
	SetupDone    bool              `json:"setupDone"`
	CheckedAt    time.Time         `json:"checkedAt"`
}

// Progress 在每一项检查完成后报告本轮结果。
type Progress func(Overview, Item)

// Check 后台刷新时并行检测，手动测试时逐项报告进度。
func Check(ctx context.Context, d Deps, report Progress) Overview {
	timeout := 25 * time.Second
	if report != nil {
		timeout = 90 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cfg := d.Store.Get()
	o := Overview{SetupDone: cfg.SetupDone()}

	log := ops.From(ctx)
	finish := func(item Item) {
		if report == nil {
			return
		}
		kind := ops.KindInfo
		if item.State != "ok" {
			kind = ops.KindWarn
		}
		log.Log(kind, i18n.F(ctx, "结果：%s", "Result: %s", item.Text))
		report(o, item)
	}
	devices := func() {
		log.Step(i18n.T(ctx, "检查 Tailscale 和两台电脑是否在线", "Checking Tailscale and whether both computers are online"))
		o.Devices = checkDevices(ctx, d, cfg)
		finish(o.Devices)
	}
	ssh := func() {
		log.Step(i18n.T(ctx, "测试 Windows 免密登录 Mac", "Testing passwordless SSH from Windows to Mac"))
		checkSSH(ctx, d, cfg, &o, func() {
			finish(o.WindowsToMac)
			log.Step(i18n.T(ctx, "测试 Mac 免密登录 Windows", "Testing passwordless SSH from Mac to Windows"))
		})
		finish(o.MacToWindows)
	}
	syncService := func() {
		log.Step(i18n.T(ctx, "检查同步服务", "Checking the sync service"))
		o.SyncService, o.Shares = checkSync(ctx, d, cfg)
		finish(o.SyncService)
		if o.Shares != nil {
			log.Log(ops.KindInfo, i18n.F(ctx, "共享目录：%s", "Sync tasks: %s", o.Shares.Text))
		}
	}
	if report != nil {
		devices()
		ssh()
		syncService()
	} else {
		var wg sync.WaitGroup
		wg.Go(devices)
		wg.Go(ssh)
		wg.Go(syncService)
		wg.Wait()
	}
	o.CheckedAt = time.Now()
	return o
}

// errText 返回错误给用户看的说明：SSH 命令的错误按界面语言解释。
func errText(ctx context.Context, err error) string {
	var re *remote.RunError
	if errors.As(err, &re) {
		return re.Message(i18n.From(ctx))
	}
	return err.Error()
}

func checkSSH(ctx context.Context, d Deps, cfg config.Config, o *Overview, next func()) {
	mac, win := cfg.Mac.SSHAlias, cfg.Windows.MacSideAlias
	if cfg.Mac.ReverseDisabled {
		win = ""
	}
	ok := Item{State: "ok", Text: i18n.T(ctx, "可以免密登录", "Passwordless login works"), Detail: i18n.F(ctx, "SSH 别名：%s", "SSH alias: %s", mac)}
	// 单独限制 SSH 的等待时间，给本地同步服务检查留出时间。
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	switch {
	case mac == "":
		o.WindowsToMac = Item{State: "unconfigured", Text: i18n.T(ctx, "还没有配置 Windows 登录 Mac", "SSH from Windows to Mac isn’t set up"), Action: "wizard"}
	case d.SSH == nil:
		o.WindowsToMac = Item{State: "error", Text: i18n.T(ctx, "找不到 ssh 程序", "SSH client not found"), Detail: i18n.T(ctx, "请在 Windows 的可选功能里安装 OpenSSH 客户端。", "Install OpenSSH Client under Optional features in Windows Settings.")}
	case win == "":
		if err := d.SSH.Ping(ctx, mac); err != nil {
			o.WindowsToMac = Item{State: "error", Text: i18n.T(ctx, "无法登录 Mac", "Cannot sign in to the Mac"), Detail: errText(ctx, err)}
		} else {
			o.WindowsToMac = ok
		}
	default:
		err := d.SSH.Probe(ctx, mac, win, func() {
			o.WindowsToMac = ok
			next()
		})
		if o.WindowsToMac.State == "ok" {
			if err != nil {
				o.MacToWindows = Item{State: "error", Text: i18n.T(ctx, "Mac 回连 Windows 检测失败", "SSH from Mac to Windows failed"), Detail: errText(ctx, err)}
			} else {
				o.MacToWindows = Item{State: "ok", Text: i18n.T(ctx, "可以免密登录", "Passwordless login works"), Detail: i18n.F(ctx, "在 Mac 终端输入 ssh %s 即可登录这台 Windows", "Run ssh %s in Terminal on the Mac to connect to this PC.", win)}
			}
			return
		}
		o.WindowsToMac = Item{State: "error", Text: i18n.T(ctx, "无法登录 Mac", "Cannot sign in to the Mac")}
		if err != nil {
			o.WindowsToMac.Detail = errText(ctx, err)
		}
	}
	next()
	if mac == "" || win == "" {
		o.MacToWindows = Item{State: "unconfigured", Text: i18n.T(ctx, "还没有配置 Mac 登录 Windows", "SSH from Mac to Windows isn’t set up"), Action: "wizard"}
	} else {
		o.MacToWindows = Item{State: "skipped", Text: i18n.T(ctx, "未检测", "Not checked"), Detail: i18n.T(ctx, "未能登录 Mac，已跳过回连测试", "Skipped the reverse SSH test because the Mac connection failed.")}
	}
}

func checkSync(ctx context.Context, d Deps, cfg config.Config) (Item, *sessions.Summary) {
	if d.Mutagen == nil {
		return Item{State: "error", Text: i18n.T(ctx, "找不到内置的 Mutagen", "Bundled copy of Mutagen not found"), Detail: i18n.T(ctx, "请检查 bothside 安装文件夹里是否有 mutagen.exe，必要时重新安装 bothside。", "Check that mutagen.exe is in the bothside installation folder, and reinstall bothside if necessary.")}, nil
	}
	list, err := d.Mutagen.List(ctx)
	switch {
	case errors.Is(err, mutagen.ErrDaemonNotRunning):
		return Item{State: "error", Text: i18n.T(ctx, "没有运行", "Not running"), Detail: i18n.T(ctx, "同步服务没有运行，所有共享目录都暂停同步。", "Start the sync service to resume syncing."), Action: "start-daemon"}, nil
	case errors.Is(err, mutagen.ErrVersionMismatch):
		return Item{State: "warning", Text: i18n.T(ctx, "版本不一致", "Version mismatch"),
			Detail: i18n.F(ctx, "正在运行的同步服务不是 bothside 内置的版本（%s），请用内置版本重启。", "Restart the sync service to use the version of Mutagen bundled with bothside (%s).", mutagen.Version), Action: "restart-daemon"}, nil
	case err != nil:
		return Item{State: "error", Text: i18n.T(ctx, "无法读取同步状态", "Cannot read the sync status"), Detail: err.Error()}, nil
	}

	lang := i18n.From(ctx)
	s := sessions.SummarizeIn(sessions.ViewsIn(list, cfg, lang), lang)
	return Item{State: "ok", Text: i18n.T(ctx, "正在运行", "Running"), Detail: i18n.P(ctx, int64(len(list)), "共 %d 个同步会话", "%d sync session", "%d sync sessions")}, &s
}

func checkDevices(ctx context.Context, d Deps, cfg config.Config) Item {
	if cfg.Mac.TailscaleIP == "" || d.Tailscale == nil {
		return Item{State: "unconfigured", Text: i18n.T(ctx, "未配置双机向导", "Windows and Mac setup incomplete")}
	}
	st, err := d.Tailscale(ctx)
	switch {
	case errors.Is(err, tailscale.ErrNotInstalled):
		return Item{State: "error", Text: i18n.T(ctx, "没有找到 Tailscale", "Tailscale was not found"), Detail: i18n.T(ctx, "请先安装并登录 Tailscale，见设置向导的「连接 Mac」。", "Install Tailscale and sign in. See “Connect your Mac” in the setup wizard."), Action: "wizard"}
	case err != nil:
		return Item{State: "error", Text: i18n.T(ctx, "无法读取 Tailscale 状态", "Cannot read the Tailscale status"), Detail: err.Error()}
	case st.BackendState != "Running":
		return Item{State: "error", Text: i18n.T(ctx, "Tailscale 没有连接", "Tailscale is not connected"), Detail: i18n.F(ctx, "Tailscale 当前状态：%s。请打开 Tailscale 并登录。", "Tailscale state: %s. Open Tailscale and sign in.", st.BackendState)}
	case cfg.Mac.TailscaleIP == "":
		return Item{State: "unconfigured", Text: i18n.T(ctx, "还没有选择 Mac", "No Mac has been selected yet"), Detail: i18n.T(ctx, "请在新手向导里选择要连接的 Mac。", "Select your Mac in the setup wizard."), Action: "wizard"}
	}
	self := i18n.F(ctx, "Windows：%s（%s）", "Windows: %s (%s)", st.Self.ShortName(), st.Self.IPv4())
	mac, ok := st.FindPeer(cfg.Mac.TailscaleIP)
	if !ok {
		return Item{State: "error", Text: i18n.T(ctx, "找不到这台 Mac", "This Mac was not found"),
			Detail: i18n.F(ctx, "Tailscale 网络里没有地址为 %s 的设备。如果 Mac 换过 Tailscale 账号，请重新运行新手向导。", "No device on this Tailscale network has the address %s. If you changed Tailscale accounts on the Mac, run the setup wizard again.", cfg.Mac.TailscaleIP)}
	}
	macText := i18n.F(ctx, "Mac：%s（%s）", "Mac: %s (%s)", mac.ShortName(), mac.IPv4())
	if !mac.Online {
		return Item{State: "warning", Text: i18n.T(ctx, "Mac 不在线", "Mac is offline"), Detail: i18n.F(ctx, "%s；%s，可能在睡眠、关机或断网。", "%s · %s. The Mac may be asleep, turned off, or offline.", self, macText)}
	}
	return Item{State: "ok", Text: i18n.T(ctx, "两台电脑都在线", "Both computers are online"), Detail: i18n.F(ctx, "%s；%s", "%s · %s", self, macText)}
}
