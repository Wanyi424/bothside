// Package i18n 为 bothside 提供中文和英文界面。
// Windows 原生界面通过 System 读取显示语言。网页请求沿用浏览器 Cookie
// 选择的语言，通过 context 传给 T、F、P，独立于本机的托盘和安装程序。
package i18n

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// Lang 是界面语言。
type Lang string

const (
	Zh Lang = "zh"
	En Lang = "en"
)

// Cookie 是页面保存所选语言的 Cookie 名。
const Cookie = "bothside_lang"

type langKey struct{}

// With 返回带有语言 L 的 context。
func With(ctx context.Context, l Lang) context.Context {
	return context.WithValue(ctx, langKey{}, l)
}

// From 取出 context 里的语言；没有时是中文。
func From(ctx context.Context) Lang {
	if l, ok := ctx.Value(langKey{}).(Lang); ok {
		return l
	}
	return Zh
}

// FromRequest 按页面带来的 Cookie 判断语言；没有 Cookie 或无法识别时是中文。
func FromRequest(r *http.Request) Lang {
	if c, err := r.Cookie(Cookie); err == nil {
		if c.Value == string(En) {
			return En
		}
	}
	return Zh
}

// T 在两种文字里选一种。
func (l Lang) T(zh, en string) string {
	if l == En {
		return en
	}
	return zh
}

// F 按语言选用格式串，两种格式串共用同一组参数。两种语言里参数顺序不同时，用 %[1]s 这样的写法。
func (l Lang) F(zh, en string, args ...any) string {
	return fmt.Sprintf(l.T(zh, en), args...)
}

// P 用于带数量的短语。英文在数量是 1 时用 enOne，其余用 enOther，例如：
//
//	l.P(n, "%d 个冲突", "%d conflict", "%d conflicts")
func (l Lang) P(n int64, zh, enOne, enOther string) string {
	if l == En && n != 1 {
		return fmt.Sprintf(enOther, n)
	}
	if l == En {
		return fmt.Sprintf(enOne, n)
	}
	return fmt.Sprintf(zh, n)
}

// Join 用适合该语言的分隔符连接若干项。中文用顿号，不加空格；英文用逗号加空格。
func (l Lang) Join(items []string) string {
	if len(items) == 0 {
		return ""
	}
	if l == En {
		if len(items) == 2 {
			return items[0] + " and " + items[1]
		}
		return strings.Join(items[:len(items)-1], ", ") + ", and " + items[len(items)-1]
	}
	return strings.Join(items, "、")
}

// T、F、P 的简写：直接从 context 里取语言。
func T(ctx context.Context, zh, en string) string { return From(ctx).T(zh, en) }
func F(ctx context.Context, zh, en string, args ...any) string {
	return From(ctx).F(zh, en, args...)
}
func P(ctx context.Context, n int64, zh, enOne, enOther string) string {
	return From(ctx).P(n, zh, enOne, enOther)
}
