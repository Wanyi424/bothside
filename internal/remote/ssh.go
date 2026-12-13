// Package remote 通过 Windows 自带的 ssh.exe 在另一台电脑（Mac）上执行命令。
// 使用系统的 ssh 程序，是为了和 Mutagen 共用同一套 SSH 配置（别名、密钥、已知主机）。
package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"bothside/internal/ops"
	"bothside/internal/proc"
)

// SSH 代表系统的 ssh 程序。
type SSH struct {
	exe string
}

// FindSSH 查找 ssh 程序。Windows 上优先用系统自带的 OpenSSH 客户端。
func FindSSH() (*SSH, error) {
	if runtime.GOOS == "windows" {
		p := filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe")
		if _, err := os.Stat(p); err == nil {
			return &SSH{exe: p}, nil
		}
	}
	p, err := exec.LookPath("ssh")
	if err != nil {
		return nil, errors.New("找不到 ssh 程序。请在 Windows 设置的\"可选功能\"里安装\"OpenSSH 客户端\"")
	}
	return &SSH{exe: p}, nil
}

// Path 返回 ssh 程序的位置。
func (s *SSH) Path() string { return s.exe }

// RunError 是远程命令失败时的详细信息。
type RunError struct {
	// 内外两层 SSH 都可能返回 255，不能仅凭退出码判断失败方向。
	ExitCode int
	Stderr   string
	Err      error
}

func (e *RunError) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = e.Err.Error()
	}
	if hint := ErrorHint(msg); hint != "" {
		return hint + "（原始信息：" + msg + "）"
	}
	return msg
}

func (e *RunError) Unwrap() error { return e.Err }

// Run 在 host（SSH 别名）指向的电脑上用 sh 执行 script，args 依次作为 $1、$2…… 传入。
// 脚本通过标准输入传过去（sh -s），命令行上只有加了引号的参数：多行脚本不必经过
// Windows 命令行的转义，路径里有空格或特殊字符也不会出问题。
func (s *SSH) Run(ctx context.Context, host, script string, args ...string) ([]byte, error) {
	return s.run(ctx, host, script, nil, args...)
}

func (s *SSH) run(ctx context.Context, host, script string, progress io.Writer, args ...string) ([]byte, error) {
	remote := "sh -s"
	if len(args) > 0 {
		remote += " --"
		for _, a := range args {
			remote += " " + ShellQuote(a)
		}
	}
	sshArgs := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=8", host, remote}

	var stdout, stderr bytes.Buffer
	cmd := proc.Command(ctx, s.exe, sshArgs...)
	cmd.Stdin = strings.NewReader(script + "\n")
	cmd.Script = script
	cmd.Stdout = &stdout
	if progress != nil {
		cmd.Stdout = io.MultiWriter(&stdout, progress)
	}
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		code := -1
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		}
		return stdout.Bytes(), &RunError{ExitCode: code, Stderr: stderr.String(), Err: err}
	}
	return stdout.Bytes(), nil
}

// RemoteCommand 生成交给远程 shell 执行的一条命令：sh -c '脚本' sh '参数1' '参数2' ……
// 用于 bothside 内置的 SSH 连接（不经过 Windows 命令行）。
func RemoteCommand(script string, args ...string) string {
	var b strings.Builder
	b.WriteString("sh -c ")
	b.WriteString(ShellQuote(script))
	b.WriteString(" sh")
	for _, a := range args {
		b.WriteByte(' ')
		b.WriteString(ShellQuote(a))
	}
	return b.String()
}

// ShellQuote 用单引号包住字符串，使远程 shell 原样接收。字符串里的单引号写成 '\”。
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Ping 检查能否通过 SSH 免密登录到 host。
func (s *SSH) Ping(ctx context.Context, host string) error {
	out, err := s.Run(ctx, host, "echo ok")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(out)) != "ok" {
		return fmt.Errorf("登录成功，但返回内容不对：%q", string(out))
	}
	return nil
}

// PingFrom 先登录 via（Mac），再从那里登录 target（Mac 上指向 Windows 的别名），检查反向链路。
func (s *SSH) PingFrom(ctx context.Context, via, target string) error {
	return s.Probe(ctx, via, target, func() {})
}

// Probe 在同一条 SSH 连接里检查两个方向。Mac 先确认脚本已启动，
// 再执行内层 SSH。将回连失败映射为 1，保留 255 表示外层连接中断。
func (s *SSH) Probe(ctx context.Context, via, target string, onMac func()) error {
	const script = `echo bothside-mac-ready
ssh -n -o BatchMode=yes -o ConnectTimeout=5 "$1" echo ok || exit 1`
	ready := false
	lines := ops.NewLineWriter(func(line string) {
		if !ready && line == "bothside-mac-ready" {
			ready = true
			onMac()
		}
	}, nil)
	out, err := s.run(ctx, via, script, lines, target)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		if ready {
			return errors.New("已登录 Mac，等待回连 Windows 的结果超时")
		}
		return errors.New("Windows 登录 Mac 超时")
	}
	if !ready {
		if err != nil {
			return fmt.Errorf("Windows 登录 Mac 失败：%w", err)
		}
		return errors.New("未收到 Mac 的登录确认")
	}
	if err != nil {
		var re *RunError
		if errors.As(err, &re) && re.ExitCode == 1 {
			return fmt.Errorf("Mac 登录 Windows 失败：%w", err)
		}
		return fmt.Errorf("与 Mac 的连接中断，未收到回连结果：%w", err)
	}
	if !strings.HasSuffix(strings.TrimSpace(string(out)), "\nok") {
		return errors.New("未收到 Windows 的登录确认")
	}
	return nil
}

// ErrorHint 根据 SSH 或 Mutagen 的英文错误信息给出中文说明。认不出的返回空字符串。
func ErrorHint(message string) string {
	e := strings.ToLower(message)
	switch {
	case e == "":
		return ""
	case containsAny(e, "permission denied (publickey", "too many authentication failures"):
		return "SSH 登录被拒绝：对方没有接受这台电脑的密钥。"
	case containsAny(e, "host key verification failed", "remote host identification has changed"):
		return "对方的主机身份和之前记录的不一致。如果对方重装过系统，需要重新确认它的身份。"
	case containsAny(e, "could not resolve hostname", "no such host"):
		return "找不到对方的地址。请检查 SSH 别名的配置，以及 Tailscale 是否在线。"
	case containsAny(e, "connection refused"):
		return "对方拒绝了连接。可能对方没有开启 SSH 服务（Mac 上叫\"远程登录\"）。"
	case containsAny(e, "timed out", "i/o timeout"):
		return "连接超时。可能对方在睡眠或不在线，或者 Tailscale 没有连接。"
	case containsAny(e, "unexpected eof", "connection reset", "broken pipe", "unable to receive poll response",
		"connection closed by"):
		return "与对方的连接中断了。可能对方进入了睡眠、断网，或者 Tailscale 没有连接。"
	case containsAny(e, "operation not permitted"):
		return "Mac 拒绝访问这个位置。如果是\"文稿\"\"桌面\"\"下载\"等文件夹，需要在 Mac 的\"远程登录\"设置里开启\"允许远程用户完全磁盘访问\"。"
	default:
		return ""
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
