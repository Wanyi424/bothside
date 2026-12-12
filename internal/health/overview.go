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
	PingFrom(ctx context.Context, via, target string) error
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
	// State：ok 正常；warning 需要注意；error 有问题；unconfigured 还没配置。
	State  string `json:"state"`
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
	// Action 是页面上可以直接点的处理按钮：start-daemon、restart-daemon、wizard。
	Action string `json:"action,omitempty"`
}

// Summary 是共享目录的概况，每一项是符合条件的共享目录个数。
type Summary struct {
	Total        int `json:"total"`
	Conflicts    int `json:"conflicts"`
	Problems     int `json:"problems"`
	Halted       int `json:"halted"`
	Disconnected int `json:"disconnected"`
	Missing      int `json:"missing"`
	Paused       int `json:"paused"`
}

// Overview 是总览页的全部内容。
type Overview struct {
	Checking     bool      `json:"checking,omitempty"`
	WindowsToMac Item      `json:"windowsToMac"`
	MacToWindows Item      `json:"macToWindows"`
	SyncService  Item      `json:"syncService"`
	Devices      Item      `json:"devices"`
	Shares       *Summary  `json:"shares,omitempty"`
	SetupDone    bool      `json:"setupDone"`
	CheckedAt    time.Time `json:"checkedAt"`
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

	items := []struct {
		title string
		run   func() Item
	}{
		{"检查 Tailscale 和两台电脑是否在线", func() Item { o.Devices = checkDevices(ctx, d, cfg); return o.Devices }},
		{"测试 Windows 免密登录 Mac", func() Item { o.WindowsToMac = checkWindowsToMac(ctx, d, cfg); return o.WindowsToMac }},
		{"测试 Mac 免密登录 Windows", func() Item { o.MacToWindows = checkMacToWindows(ctx, d, cfg); return o.MacToWindows }},
		{"检查同步服务", func() Item {
			o.SyncService, o.Shares = checkSync(ctx, d, cfg)
			return o.SyncService
		}},
	}
	if report != nil {
		log := ops.From(ctx)
		for _, it := range items {
			log.Step(it.title)
			r := it.run()
			kind := ops.KindInfo
			if r.State != "ok" {
				kind = ops.KindWarn
			}
			log.Log(kind, "结果："+r.Text)
			report(o, r)
		}
	} else {
		var wg sync.WaitGroup
		for _, it := range items {
			wg.Go(func() { it.run() })
		}
		wg.Wait()
	}
	o.CheckedAt = time.Now()
	return o
}

func checkWindowsToMac(ctx context.Context, d Deps, cfg config.Config) Item {
	switch {
	case cfg.Mac.SSHAlias == "":
		return Item{State: "unconfigured", Text: "还没有配置", Detail: "请在新手向导里完成\"Windows → Mac 免密登录\"。", Action: "wizard"}
	case d.SSH == nil:
		return Item{State: "error", Text: "找不到 ssh 程序", Detail: "请在 Windows 设置的\"可选功能\"里安装\"OpenSSH 客户端\"。"}
	}
	if err := d.SSH.Ping(ctx, cfg.Mac.SSHAlias); err != nil {
		return Item{State: "error", Text: "无法登录 Mac", Detail: err.Error()}
	}
	return Item{State: "ok", Text: "可以免密登录", Detail: "SSH 别名：" + cfg.Mac.SSHAlias}
}

func checkMacToWindows(ctx context.Context, d Deps, cfg config.Config) Item {
	switch {
	case cfg.Mac.SSHAlias == "" || cfg.Windows.MacSideAlias == "":
		return Item{State: "unconfigured", Text: "还没有配置", Detail: "请在新手向导里完成\"Mac → Windows 免密登录\"。", Action: "wizard"}
	case d.SSH == nil:
		return Item{State: "error", Text: "找不到 ssh 程序"}
	}
	if err := d.SSH.PingFrom(ctx, cfg.Mac.SSHAlias, cfg.Windows.MacSideAlias); err != nil {
		return Item{State: "error", Text: "无法从 Mac 登录 Windows", Detail: err.Error()}
	}
	return Item{State: "ok", Text: "可以免密登录", Detail: "在 Mac 的终端里输入 ssh " + cfg.Windows.MacSideAlias + " 即可登录这台 Windows"}
}

func checkSync(ctx context.Context, d Deps, cfg config.Config) (Item, *Summary) {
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

	s := &Summary{}
	for _, v := range sessions.Views(list, cfg) {
		s.Total++
		if len(v.Conflicts) > 0 || v.ExcludedConflicts > 0 {
			s.Conflicts++
		}
		if len(v.Problems) > 0 || v.ExcludedProblems > 0 {
			s.Problems++
		}
		switch v.State {
		case "halted":
			s.Halted++
		case "connecting", "disconnected":
			s.Disconnected++
		case "missing":
			s.Missing++
		case "paused":
			s.Paused++
		}
	}
	return Item{State: "ok", Text: "正在运行", Detail: fmt.Sprintf("共 %d 个同步会话", len(list))}, s
}

func checkDevices(ctx context.Context, d Deps, cfg config.Config) Item {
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
