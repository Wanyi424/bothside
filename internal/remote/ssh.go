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

	"bothside/internal/i18n"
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
	lang     i18n.Lang
	Stderr   string
	Err      error
}

func (e *RunError) Error() string { return e.Message(e.lang) }

// Message 返回给用户看的说明，语言由 lang 决定。
func (e *RunError) Message(lang i18n.Lang) string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = e.Err.Error()
	}
	return Explain(msg, lang)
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
		return stdout.Bytes(), &RunError{lang: i18n.From(ctx), ExitCode: code, Stderr: stderr.String(), Err: err}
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
		return errors.New(i18n.F(ctx, "登录成功，但返回内容不对：%q", "Login succeeded, but the response was unexpected: %q", string(out)))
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
			return errors.New(i18n.T(ctx, "已登录 Mac，等待回连 Windows 的结果超时", "Connected to the Mac, but the SSH connection back to Windows timed out."))
		}
		return errors.New(i18n.T(ctx, "Windows 登录 Mac 超时", "The SSH connection from Windows to the Mac timed out."))
	}
	if !ready {
		if err != nil {
			return fmt.Errorf(i18n.T(ctx, "Windows 登录 Mac 失败：%w", "SSH from Windows to the Mac failed: %w"), err)
		}
		return errors.New(i18n.T(ctx, "未收到 Mac 的登录确认", "The Mac didn’t confirm the SSH login."))
	}
	if err != nil {
		var re *RunError
		if errors.As(err, &re) && re.ExitCode == 1 {
			return fmt.Errorf(i18n.T(ctx, "Mac 登录 Windows 失败：%w", "SSH from the Mac to Windows failed: %w"), err)
		}
		return fmt.Errorf(i18n.T(ctx, "与 Mac 的连接中断，未收到回连结果：%w", "Lost the connection to the Mac before the reverse SSH test finished: %w"), err)
	}
	if !strings.HasSuffix(strings.TrimSpace(string(out)), "\nok") {
		return errors.New(i18n.T(ctx, "未收到 Windows 的登录确认", "Windows didn’t confirm the SSH login."))
	}
	return nil
}

// ErrorHint 根据 SSH 或 Mutagen 的英文错误信息给出说明，语言由 lang 决定。认不出的返回空字符串。
func ErrorHint(message string, lang i18n.Lang) string {
	e := strings.ToLower(message)
	switch {
	case e == "":
		return ""
	case containsAny(e, "permission denied (publickey", "too many authentication failures"):
		return lang.T("SSH 登录被拒绝：对方没有接受这台电脑的密钥。", "The remote device rejected this SSH key.")
	case containsAny(e, "host key verification failed", "remote host identification has changed"):
		return lang.T("对方的主机身份和之前记录的不一致。如果对方重装过系统，需要重新确认它的身份。", "The SSH host key has changed. Verify the new fingerprint with the host administrator before reconnecting.")
	case containsAny(e, "could not resolve hostname", "no such host"):
		return lang.T("找不到对方的地址。请检查 SSH 别名的配置，以及 Tailscale 是否在线。", "Could not find the host. Check the SSH alias and, if you use Tailscale, make sure it’s connected.")
	case containsAny(e, "connection refused"):
		return lang.T("对方拒绝了连接。可能对方没有开启 SSH 服务（Mac 上叫\"远程登录\"）。", "The remote device refused the connection. Check that SSH is running. On a Mac, turn on Remote Login.")
	case containsAny(e, "timed out", "i/o timeout"):
		return lang.T("连接超时。可能对方在睡眠或不在线，或者 Tailscale 没有连接。", "The connection timed out. Check that the device is awake and online. If you use Tailscale, check its connection too.")
	case containsAny(e, "unexpected eof", "connection reset", "broken pipe", "unable to receive poll response",
		"connection closed by"):
		return lang.T("与对方的连接中断了。可能对方进入了睡眠、断网，或者 Tailscale 没有连接。", "The connection dropped. Check that the device is awake and online. If you use Tailscale, check its connection too.")
	case containsAny(e, "operation not permitted"):
		return lang.T("Mac 拒绝访问这个位置。如果是\"文稿\"\"桌面\"\"下载\"等文件夹，需要在 Mac 的\"远程登录\"设置里开启\"允许远程用户完全磁盘访问\"。",
			"The Mac denied access to this folder. For protected locations such as Documents, Desktop, or Downloads, check “Allow full disk access for remote users” in Remote Login settings.")
	default:
		return ""
	}
}

// Explain 按语言把 SSH 或 Mutagen 的原始错误变成给用户看的说明。认不出时原样返回 message。
func Explain(message string, lang i18n.Lang) string {
	if hint := ErrorHint(message, lang); hint != "" {
		return lang.F("%s（原始信息：%s）", "%s (original message: %s)", hint, message)
	}
	return message
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
