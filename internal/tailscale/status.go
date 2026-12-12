package tailscale

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"bothside/internal/ops"
	"bothside/internal/proc"
)

// Status 是 `tailscale status --json` 输出里 bothside 用到的部分。
type Status struct {
	// BackendState 为 Running 表示已登录并连接；NeedsLogin 表示还没登录。
	BackendState string          `json:"BackendState"`
	Self         Peer            `json:"Self"`
	Peer         map[string]Peer `json:"Peer"`
}

// Peer 是 Tailscale 网络中的一台设备。
type Peer struct {
	HostName     string   `json:"HostName"`
	DNSName      string   `json:"DNSName"`
	OS           string   `json:"OS"`
	Online       bool     `json:"Online"`
	TailscaleIPs []string `json:"TailscaleIPs"`
}

// IPv4 返回设备的 Tailscale IPv4 地址。
func (p Peer) IPv4() string {
	for _, ip := range p.TailscaleIPs {
		if !strings.Contains(ip, ":") {
			return ip
		}
	}
	return ""
}

// ShortName 返回设备名（DNSName 的第一段，比如 my-macbook）。
func (p Peer) ShortName() string {
	if name, _, ok := strings.Cut(p.DNSName, "."); ok && name != "" {
		return name
	}
	return p.HostName
}

// Macs 返回网络里所有 macOS 设备。
func (s Status) Macs() []Peer {
	var macs []Peer
	for _, p := range s.Peer {
		if p.OS == "macOS" {
			macs = append(macs, p)
		}
	}
	return macs
}

// FindPeer 按 IPv4 地址查找设备。
func (s Status) FindPeer(ip string) (Peer, bool) {
	for _, p := range s.Peer {
		if p.IPv4() == ip {
			return p, true
		}
	}
	return Peer{}, false
}

// ErrNotInstalled 表示没有找到 Tailscale。
var ErrNotInstalled = errors.New("没有找到 Tailscale")

// ReadStatus 运行 `tailscale status --json`。
func ReadStatus(ctx context.Context) (Status, error) {
	exe, err := FindCLI()
	if err != nil {
		return Status{}, err
	}
	var stdout, stderr bytes.Buffer
	cmd := proc.Command(ctx, exe, "status", "--json")
	cmd.QuietStdout = true // 完整的 JSON 很长，下面记一份摘要
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	var st Status
	if err := json.Unmarshal(stdout.Bytes(), &st); err != nil {
		if runErr != nil {
			return Status{}, fmt.Errorf("无法读取 Tailscale 状态：%v：%s", runErr, strings.TrimSpace(stderr.String()))
		}
		return Status{}, fmt.Errorf("无法解析 Tailscale 的输出：%w", err)
	}
	logSummary(ctx, st)
	return st, nil
}

// logSummary 把 Tailscale 的回答里 bothside 用到的部分记进操作过程。
func logSummary(ctx context.Context, st Status) {
	if !ops.Enabled(ctx) {
		return
	}
	lines := []string{fmt.Sprintf("Tailscale 状态：%s；本机 %s（%s）", st.BackendState, st.Self.ShortName(), st.Self.IPv4())}
	for _, p := range st.Peer {
		online := "不在线"
		if p.Online {
			online = "在线"
		}
		lines = append(lines, fmt.Sprintf("  设备 %s · %s · %s · %s", p.ShortName(), p.OS, p.IPv4(), online))
	}
	ops.Info(ctx, strings.Join(lines, "\n"))
}
