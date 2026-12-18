// Package mutagen 调用随 bothside 一起安装的 mutagen 命令行程序。
//
// bothside 不直接引用 Mutagen 的 Go 代码，只调用它的命令行，原因见 docs/design.md 第 4 节。
package mutagen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"bothside/internal/i18n"
	"bothside/internal/ops"
	"bothside/internal/proc"
)

// Version 是 bothside 内置的 Mutagen 版本。
const Version = "0.18.1"

// 调用失败的几种常见原因，可以用 errors.Is 判断。
var (
	// ErrDaemonNotRunning 表示 Mutagen 的后台同步服务没有运行。
	ErrDaemonNotRunning = errors.New("Mutagen 同步服务没有运行")
	// ErrVersionMismatch 表示正在运行的同步服务和内置的 Mutagen 版本不一致。
	ErrVersionMismatch = errors.New("正在运行的 Mutagen 同步服务与内置版本不一致")
)

// Client 代表一个 mutagen 程序。
type Client struct {
	exe string
	// Env 是额外的环境变量，例如 MUTAGEN_SSH_PATH。
	Env []string
}

// Locate 在 bothside 程序所在的文件夹里查找 mutagen 程序。
// 安装包会把 mutagen.exe 和 mutagen-agents.tar.gz 放在 bothside.exe 旁边。
func Locate() (*Client, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("无法确定 bothside 的位置：%w", err)
	}
	name := "mutagen"
	if runtime.GOOS == "windows" {
		name = "mutagen.exe"
	}
	exe := filepath.Join(filepath.Dir(self), name)
	if _, err := os.Stat(exe); err != nil {
		return nil, fmt.Errorf("找不到内置的 Mutagen：%s", exe)
	}
	return &Client{exe: exe}, nil
}

// Path 返回 mutagen 程序的位置。
func (c *Client) Path() string { return c.exe }

// DaemonStart 启动 Mutagen 的后台同步服务。服务已在运行时什么都不做。
func (c *Client) DaemonStart(ctx context.Context) error {
	_, err := c.run(ctx, true, "daemon", "start")
	return err
}

// DaemonStop 停止 Mutagen 的后台同步服务，所有会话随之停止同步，但会话本身不会被删除。
func (c *Client) DaemonStop(ctx context.Context) error {
	_, err := c.run(ctx, false, "daemon", "stop")
	return err
}

// List 返回全部同步会话的完整信息。同步服务没有运行时返回 ErrDaemonNotRunning。
func (c *Client) List(ctx context.Context) ([]Session, error) {
	out, err := c.runQuiet(ctx, "sync", "list", "--template", "{{ json . }}")
	if err != nil {
		return nil, err
	}
	list, err := parseList(out, i18n.From(ctx))
	if err == nil && ops.Enabled(ctx) {
		ops.Info(ctx, i18n.P(ctx, int64(len(list)), "同步服务正在运行，共 %d 个同步会话", "The sync service is running with %d sync session", "The sync service is running with %d sync sessions"))
	}
	return list, err
}

// Monitor 使用与 List 相同的模板，持续接收所有会话的完整快照。
func (c *Client) Monitor(ctx context.Context, update func([]Session)) error {
	cmd := proc.Command(ctx, c.exe, "sync", "monitor", "--template", "{{ json . }}{{ println }}")
	cmd.Env = append(os.Environ(), c.Env...)
	cmd.Env = append(cmd.Env, "MUTAGEN_DISABLE_AUTOSTART=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	decoder := json.NewDecoder(out)
	for {
		var list []Session
		if err := decoder.Decode(&list); err != nil {
			return err
		}
		update(list)
	}
}

// Pause 暂停会话。
func (c *Client) Pause(ctx context.Context, id string) error {
	_, err := c.run(ctx, false, "sync", "pause", id)
	return err
}

// Resume 恢复会话。
func (c *Client) Resume(ctx context.Context, id string) error {
	_, err := c.run(ctx, false, "sync", "resume", id)
	return err
}

// Flush 让会话立即检查两边的变化并同步。只触发，不等待同步完成。
func (c *Client) Flush(ctx context.Context, id string) error {
	_, err := c.run(ctx, false, "sync", "flush", "--skip-wait", id)
	return err
}

func (c *Client) FlushWait(ctx context.Context, id string) error {
	_, err := c.run(ctx, false, "sync", "flush", id)
	return err
}

// Terminate 删除会话：只停止同步，两边的文件都不受影响。
func (c *Client) Terminate(ctx context.Context, id string) error {
	_, err := c.run(ctx, false, "sync", "terminate", id)
	return err
}

// CreateSpec 是新建会话需要的全部设置。
type CreateSpec struct {
	Name   string
	Labels map[string]string
	Mode   string
	// Alpha、Beta 是 Mutagen 的地址：本机路径，或者 "SSH别名:路径"。
	Alpha, Beta string
	// IgnoreVCS 为 nil 时使用 Mutagen 默认（同步版本控制目录）。
	IgnoreVCS *bool
	Ignores   []string
	Paused    bool
}

// Args 返回 `mutagen sync create` 的参数。
// 总是加上 --no-global-configuration，不读取 Mutagen 的全局配置文件，避免出现看不见的预设。
func (s CreateSpec) Args() []string {
	args := []string{"sync", "create", "--no-global-configuration", "--name", s.Name, "--mode", s.Mode}
	for _, k := range sortedKeys(s.Labels) {
		args = append(args, "--label", k+"="+s.Labels[k])
	}
	if s.IgnoreVCS != nil {
		if *s.IgnoreVCS {
			args = append(args, "--ignore-vcs")
		} else {
			args = append(args, "--no-ignore-vcs")
		}
	}
	for _, p := range s.Ignores {
		args = append(args, "--ignore", p)
	}
	if s.Paused {
		args = append(args, "--paused")
	}
	return append(args, s.Alpha, s.Beta)
}

// Create 新建会话。Mutagen 会先连上两端再返回，Mac 不在线时会失败。
func (c *Client) Create(ctx context.Context, spec CreateSpec) error {
	_, err := c.run(ctx, false, spec.Args()...)
	return err
}

// run 运行 mutagen 并返回标准输出。
//   - Mutagen 的提示信息（比如"已自动启动后台服务"）写在标准错误里，分开读取，避免混进 JSON 输出；
//   - 除了 daemon start，其他命令都关闭"自动启动后台服务"，这样同步服务没运行时能如实反映出来。
func (c *Client) run(ctx context.Context, allowAutostart bool, args ...string) ([]byte, error) {
	return c.exec(ctx, allowAutostart, false, args...)
}

// runQuiet 和 run 一样，但不把标准输出记进操作过程（会话列表的 JSON 很长，对用户没有意义）。
func (c *Client) runQuiet(ctx context.Context, args ...string) ([]byte, error) {
	return c.exec(ctx, false, true, args...)
}

func (c *Client) exec(ctx context.Context, allowAutostart, quiet bool, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := proc.Command(ctx, c.exe, args...)
	cmd.QuietStdout = quiet
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Env = append(os.Environ(), c.Env...)
	if !allowAutostart {
		cmd.Env = append(cmd.Env, "MUTAGEN_DISABLE_AUTOSTART=1")
	}
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = strings.TrimSpace(stdout.String())
		}
		return nil, classify(fmt.Errorf(i18n.From(ctx).T("mutagen %s 失败：%w：%s", "mutagen %s failed: %w: %s"), strings.Join(args, " "), err, detail), detail)
	}
	return stdout.Bytes(), nil
}

// classify 识别几种常见的失败原因，方便上层给出明确的说明。
func classify(err error, detail string) error {
	d := strings.ToLower(detail)
	switch {
	case strings.Contains(d, "version mismatch"):
		return errors.Join(ErrVersionMismatch, err)
	case strings.Contains(d, "unable to connect to daemon") || strings.Contains(d, "daemon autostart disabled") ||
		strings.Contains(d, "is the daemon running"):
		return errors.Join(ErrDaemonNotRunning, err)
	default:
		return err
	}
}

func parseList(data []byte, lang i18n.Lang) ([]Session, error) {
	var list []Session
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf(lang.T("无法解析 Mutagen 的输出：%w", "Could not parse Mutagen's output: %w"), err)
	}
	return list, nil
}
