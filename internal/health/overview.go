// Package health 检测整条链路的状态，供总览页显示（见 docs/design.md 第 17.2 节）。
package health

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"bothside/internal/config"
	"bothside/internal/mutagen"
	"bothside/internal/ops"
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
		log.Log(kind, "结果："+item.Text)
		report(o, item)
	}
	devices := func() {
		log.Step("检查 Tailscale 和两台电脑是否在线")
		o.Devices = checkDevices(ctx, d, cfg)
		finish(o.Devices)
	}
	ssh := func() {
		log.Step("测试 Windows 免密登录 Mac")
		checkSSH(ctx, d, cfg, &o, func() {
			finish(o.WindowsToMac)
			log.Step("测试 Mac 免密登录 Windows")
		})
		finish(o.MacToWindows)
	}
	syncService := func() {
		log.Step("检查同步服务")
		o.SyncService, o.Shares = checkSync(ctx, d, cfg)
		finish(o.SyncService)
		if o.Shares != nil {
			log.Log(ops.KindInfo, "共享目录："+o.Shares.Text)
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

func checkSSH(ctx context.Context, d Deps, cfg config.Config, o *Overview, next func()) {
	mac, win := cfg.Mac.SSHAlias, cfg.Windows.MacSideAlias
	if cfg.Mac.ReverseDisabled {
		win = ""
	}
	ok := Item{State: "ok", Text: "可以免密登录", Detail: "SSH 别名：" + mac}
	// 单独限制 SSH 的等待时间，给本地同步服务检查留出时间。
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	switch {
	case mac == "":
		o.WindowsToMac = Item{State: "unconfigured", Text: "还没有配置 Windows 登录 Mac", Action: "wizard"}
	case d.SSH == nil:
		o.WindowsToMac = Item{State: "error", Text: "找不到 ssh 程序", Detail: "请在 Windows 的可选功能里安装 OpenSSH 客户端。"}
	case win == "":
		if err := d.SSH.Ping(ctx, mac); err != nil {
			o.WindowsToMac = Item{State: "error", Text: "无法登录 Mac", Detail: err.Error()}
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
				o.MacToWindows = Item{State: "error", Text: "Mac 回连 Windows 检测失败", Detail: err.Error()}
			} else {
				o.MacToWindows = Item{State: "ok", Text: "可以免密登录", Detail: "在 Mac 终端输入 ssh " + win + " 即可登录这台 Windows"}
			}
			return
		}
		o.WindowsToMac = Item{State: "error", Text: "无法登录 Mac"}
		if err != nil {
			o.WindowsToMac.Detail = err.Error()
		}
	}
	next()
	if mac == "" || win == "" {
		o.MacToWindows = Item{State: "unconfigured", Text: "还没有配置 Mac 登录 Windows", Action: "wizard"}
	} else {
		o.MacToWindows = Item{State: "skipped", Text: "未检测", Detail: "未能登录 Mac，已跳过回连测试"}
	}
}

func checkSync(ctx context.Context, d Deps, cfg config.Config) (Item, *sessions.Summary) {
	if d.Mutagen == nil {
		return Item{State: "error", Text: "找不到内置的 Mutagen", Detail: "请检查 bothside 安装文件夹里是否有 mutagen.exe，必要时重新安装 bothside。"}, nil
	}
	list, err := d.Mutagen.List(ctx)
	switch {
	case errors.Is(err, mutagen.ErrDaemonNotRunning):
		return Item{State: "error", Text: "没有运行", Detail: "同步服务没有运行，所有共享目录都暂停同步。", Action: "start-daemon"}, nil
	case errors.Is(err, mutagen.ErrVersionMismatch):
		return Item{State: "warning", Text: "版本不一致",
			Detail: "正在运行的同步服务不是 bothside 内置的版本（" + mutagen.Version + "），请用内置版本重启。", Action: "restart-daemon"}, nil
	case err != nil:
		return Item{State: "error", Text: "无法读取同步状态", Detail: err.Error()}, nil
	}

	s := sessions.Summarize(sessions.Views(list, cfg))
	return Item{State: "ok", Text: "正在运行", Detail: fmt.Sprintf("共 %d 个同步会话", len(list))}, &s
}

func checkDevices(ctx context.Context, d Deps, cfg config.Config) Item {
	if cfg.Mac.TailscaleIP == "" || d.Tailscale == nil {
		return Item{State: "unconfigured", Text: "未配置双机向导"}
	}
	st, err := d.Tailscale(ctx)
	switch {
	case errors.Is(err, tailscale.ErrNotInstalled):
		return Item{State: "error", Text: "没有找到 Tailscale", Detail: "请先安装并登录 Tailscale，见设置向导的「连接 Mac」。", Action: "wizard"}
	case err != nil:
		return Item{State: "error", Text: "无法读取 Tailscale 状态", Detail: err.Error()}
	case st.BackendState != "Running":
		return Item{State: "error", Text: "Tailscale 没有连接", Detail: "Tailscale 当前状态：" + st.BackendState + "。请打开 Tailscale 并登录。"}
	case cfg.Mac.TailscaleIP == "":
		return Item{State: "unconfigured", Text: "还没有选择 Mac", Detail: "请在新手向导里选择要连接的 Mac。", Action: "wizard"}
	}
	self := fmt.Sprintf("Windows：%s（%s）", st.Self.ShortName(), st.Self.IPv4())
	mac, ok := st.FindPeer(cfg.Mac.TailscaleIP)
	if !ok {
		return Item{State: "error", Text: "找不到这台 Mac",
			Detail: fmt.Sprintf("Tailscale 网络里没有地址为 %s 的设备。如果 Mac 换过 Tailscale 账号，请重新运行新手向导。", cfg.Mac.TailscaleIP)}
	}
	macText := fmt.Sprintf("Mac：%s（%s）", mac.ShortName(), mac.IPv4())
	if !mac.Online {
		return Item{State: "warning", Text: "Mac 不在线", Detail: self + "；" + macText + "，可能在睡眠、关机或断网。"}
	}
	return Item{State: "ok", Text: "两台电脑都在线", Detail: self + "；" + macText}
}
