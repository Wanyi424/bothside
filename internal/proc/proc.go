// Package proc 用来启动外部程序（mutagen、ssh 等）。
//
// bothside 在 Windows 上是窗口程序，直接启动命令行程序会闪出黑色的命令行窗口，
// 所以统一通过这里启动，并在 Windows 上隐藏子进程的窗口。
// 参数以列表形式直接传给程序，不经过命令行解释器拼接，路径里有空格也没问题。
//
// 在带有操作记录的 context 里运行时（见 ops 包），命令本身和它的每一行输出都会
// 实时记进操作过程，页面上就能看到正在执行什么。
package proc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"bothside/internal/i18n"
	"bothside/internal/ops"
)

// Cmd 是一个外部程序命令。
type Cmd struct {
	*exec.Cmd
	ctx context.Context

	// Display 是记进操作过程的命令文字；为空时用程序名和参数生成。
	Display string
	// Script 是通过标准输入传给程序的脚本（Stdin 仍需调用方设置），会一并记进操作过程。
	Script string
	// QuietStdout 表示不记录标准输出（比如很长的 JSON），调用方可以自己记一行摘要。
	QuietStdout bool

	combined bool // CombinedOutput：两路输出写进同一个地方
}

// Command 创建一个启动外部程序的命令。
func Command(ctx context.Context, name string, args ...string) *Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	hideWindow(cmd)
	return &Cmd{Cmd: cmd, ctx: ctx}
}

// Run 运行命令并等它结束。
func (c *Cmd) Run() error {
	if !ops.Enabled(c.ctx) {
		return c.Cmd.Run()
	}
	log := ops.From(c.ctx)
	log.Log(ops.KindCommand, c.display())
	if c.Script != "" {
		log.Log(ops.KindInput, strings.TrimRight(c.Script, "\n"))
	}
	var writers []*ops.LineWriter
	wrap := func(w io.Writer, kind ops.Kind) io.Writer {
		lw := ops.NewLineWriter(func(s string) { log.Log(kind, s) }, decodeOutput)
		writers = append(writers, lw)
		if w == nil {
			return lw
		}
		return io.MultiWriter(w, lw)
	}
	if !c.QuietStdout {
		c.Stdout = wrap(c.Stdout, ops.KindStdout)
	}
	if c.combined && !c.QuietStdout {
		c.Stderr = c.Stdout // 两路合在一起记录，保持输出的先后顺序
	} else {
		c.Stderr = wrap(c.Stderr, ops.KindStderr)
	}

	start := time.Now()
	err := c.Cmd.Run()
	for _, w := range writers {
		w.Flush()
	}
	lang := i18n.From(c.ctx)
	took := lang.F("%.1f 秒", "%.1fs", time.Since(start).Seconds())
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		log.Log(ops.KindInfo, lang.F("↳ 完成，用时 %s", "↳ Completed in %s", took))
	case errors.As(err, &exitErr):
		log.Log(ops.KindWarn, lang.F("↳ 退出代码 %d，用时 %s", "↳ Exit code %d after %s", exitErr.ExitCode(), took))
	default:
		log.Log(ops.KindWarn, lang.T("↳ 无法运行：", "↳ Could not run command: ")+err.Error())
	}
	return err
}

// Output 运行命令并返回标准输出。
func (c *Cmd) Output() ([]byte, error) {
	var b bytes.Buffer
	c.Stdout = &b
	err := c.Run()
	return b.Bytes(), err
}

// CombinedOutput 运行命令并返回标准输出和错误输出的合并内容。
func (c *Cmd) CombinedOutput() ([]byte, error) {
	var b bytes.Buffer
	c.Stdout = &b
	c.Stderr = &b
	c.combined = true
	err := c.Run()
	return b.Bytes(), err
}

func (c *Cmd) display() string {
	if c.Display != "" {
		return c.Display
	}
	parts := []string{strings.TrimSuffix(filepath.Base(c.Path), ".exe")}
	for _, a := range c.Args[1:] {
		parts = append(parts, quoteArg(a))
	}
	return strings.Join(parts, " ")
}

// quoteArg 给含空格或引号的参数加上引号，只用于显示。
func quoteArg(a string) string {
	if a == "" {
		return `""`
	}
	if !strings.ContainsAny(a, " \t\"'") {
		return a
	}
	return `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
}
