// Package shares 负责共享目录的各种操作：添加前检查、新建、删除、暂停、恢复、立即同步、
// 修改忽略规则、接管手动创建的会话、重新创建。规则见 docs/design.md 第 16.4 和 17.3 节。
package shares

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"

	"bothside/internal/i18n"
)

// CheckName 检查共享目录名称。规则和 Mutagen 一致：以字母（包括汉字）开头，
// 只能包含字母、汉字、数字和短横线；不能是 UUID 格式，不能是 defaults。
func CheckName(name string, lang i18n.Lang) error {
	if name == "" {
		return errors.New(lang.T("请填写名称", "Enter a task name."))
	}
	for i, r := range name {
		switch {
		case unicode.IsLetter(r):
		case i == 0:
			return errors.New(lang.T("名称必须以字母或汉字开头", "Start the task name with a letter."))
		case unicode.IsNumber(r), r == '-':
		default:
			return fmt.Errorf(lang.T("名称里不能有\"%c\"，只能使用字母、汉字、数字和短横线", "“%c” isn’t allowed. Use only letters, numbers, and hyphens."), r)
		}
	}
	if uuidPattern.MatchString(name) {
		return errors.New(lang.T("名称不能是 UUID 格式", "A task name cannot be a UUID."))
	}
	if name == "defaults" {
		return errors.New(lang.T("名称不能是 defaults", "“defaults” is reserved. Choose another task name."))
	}
	return nil
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var windowsAbs = regexp.MustCompile(`^[A-Za-z]:\\`)

// CleanWindowsPath 统一 Windows 路径的写法：使用反斜杠，去掉末尾多余的反斜杠（磁盘根目录除外）。
func CleanWindowsPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "/", `\`)
	if windowsAbs.MatchString(p) {
		return p[:2] + strings.ReplaceAll(path.Clean(strings.ReplaceAll(p[2:], `\`, "/")), "/", `\`)
	}
	for len(p) > 3 && strings.HasSuffix(p, `\`) {
		p = strings.TrimSuffix(p, `\`)
	}
	if len(p) == 2 && p[1] == ':' {
		p += `\`
	}
	return p
}

// CleanMacPath 统一 Mac 路径的写法。
func CleanMacPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return path.Clean(p)
}

// IsWindowsAbs 判断是否是带盘符的完整 Windows 路径。
func IsWindowsAbs(p string) bool { return windowsAbs.MatchString(p) }

// Overlaps 判断两个路径是否相同或互相包含。比较时不区分大小写，
// 因为 Windows 和 Mac 默认的文件系统都不区分大小写。sep 是路径分隔符。
func Overlaps(a, b, sep string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	if a == b {
		return true
	}
	return strings.HasPrefix(a, withSep(b, sep)) || strings.HasPrefix(b, withSep(a, sep))
}

func withSep(p, sep string) string {
	if strings.HasSuffix(p, sep) {
		return p
	}
	return p + sep
}

// CleanIgnores 去掉忽略规则里的空行和首尾空格。
func CleanIgnores(rules []string) []string {
	out := []string{}
	for _, r := range rules {
		if r = strings.TrimSpace(r); r != "" {
			out = append(out, r)
		}
	}
	return out
}
