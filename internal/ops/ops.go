// Package ops 记录每一次耗时操作的过程：分成哪几步、执行了哪些命令、命令输出了什么。
//
// 页面通过它实时显示操作进度（见 docs/ui-redesign.md 第 8 节）。执行命令的代码不需要
// 关心页面：proc 包启动程序时会从 context 里取出当前操作，自动记下命令和输出。
package ops

import (
	"context"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Kind 是过程记录里一行的类型。
type Kind string

const (
	KindCommand Kind = "cmd"   // 执行的命令
	KindInput   Kind = "in"    // 通过标准输入传给命令的脚本
	KindStdout  Kind = "out"   // 命令的标准输出
	KindStderr  Kind = "err"   // 命令的错误输出
	KindInfo    Kind = "info"  // bothside 自己的说明
	KindWarn    Kind = "warn"  // 需要注意的情况
	KindError   Kind = "error" // 出错
)

// Logger 接收操作过程。Step 开始新的一步（上一步自动算作完成），Log 记一行内容。
type Logger interface {
	Step(title string)
	Log(kind Kind, text string)
}

type loggerKey struct{}

// With 返回带有 Logger 的 context。在这个 context 里执行的命令都会记进 Logger。
func With(ctx context.Context, l Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, l)
}

// From 取出 context 里的 Logger；没有时返回一个什么都不做的 Logger，调用方不用判断。
func From(ctx context.Context) Logger {
	if l, ok := ctx.Value(loggerKey{}).(Logger); ok {
		return l
	}
	return nop{}
}

// Enabled 判断 context 里是否有正在记录的操作。
func Enabled(ctx context.Context) bool {
	_, ok := ctx.Value(loggerKey{}).(Logger)
	return ok
}

type nop struct{}

func (nop) Step(string)      {}
func (nop) Log(Kind, string) {}

// Info 是记一行说明的简写。
func Info(ctx context.Context, text string) { From(ctx).Log(KindInfo, text) }

// maxLineLen 是一行的最大长度，超出部分省略（比如一整段 JSON 输出）。
const maxLineLen = 2000

func clip(s string) string {
	if len(s) <= maxLineLen {
		return s
	}
	cut := maxLineLen
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…（省略 " + strconv.Itoa(len(s)-cut) + " 个字节）"
}

// LineWriter 把写入的内容按行切开交给 emit，用于接收命令的输出。最后一行没有换行符时，
// 要调用 Flush 才会交出。decode 把不是 UTF-8 的一行转成文字（Windows 上有些命令按系统
// 代码页输出中文），可以为 nil。
type LineWriter struct {
	emit   func(string)
	decode func([]byte) string
	buf    []byte
}

// NewLineWriter 创建一个按行切分的 Writer。
func NewLineWriter(emit func(string), decode func([]byte) string) *LineWriter {
	return &LineWriter{emit: emit, decode: decode}
}

func (w *LineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	rest := w.buf
	for {
		i := indexLineEnd(rest)
		if i < 0 {
			break
		}
		w.send(rest[:i])
		// "\r\n" 算一个换行。
		if rest[i] == '\r' && i+1 < len(rest) && rest[i+1] == '\n' {
			i++
		}
		rest = rest[i+1:]
	}
	// 一直没有换行的超长输出，先交出一部分，避免无限占用内存。
	if len(rest) > 64*1024 {
		w.send(rest)
		rest = nil
	}
	// 只留下尚未结束的一行，下次写入复用原来的空间。
	w.buf = append(w.buf[:0], rest...)
	return len(p), nil
}

// Flush 交出最后一行没有换行符的内容。
func (w *LineWriter) Flush() {
	if len(w.buf) > 0 {
		w.send(w.buf)
		w.buf = w.buf[:0]
	}
}

func (w *LineWriter) send(b []byte) {
	var s string
	if !utf8.Valid(b) && w.decode != nil {
		s = w.decode(b)
	} else {
		s = string(b)
	}
	s = strings.TrimRight(s, " \t")
	if s == "" {
		return
	}
	w.emit(clip(s))
}

// indexLineEnd 返回第一个 '\n' 或 '\r' 的位置。末尾单独的 '\r' 可能是 "\r\n" 的前半，
// 先不当作换行，等后面的内容。
func indexLineEnd(b []byte) int {
	for i, c := range b {
		if c == '\n' {
			return i
		}
		if c == '\r' {
			if i+1 == len(b) {
				return -1
			}
			return i
		}
	}
	return -1
}
