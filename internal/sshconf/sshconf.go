// Package sshconf 读写 OpenSSH 的配置：SSH 配置文件（~/.ssh/config）、已知主机（known_hosts）。
// Windows 和 Mac 上的格式相同，向导在两边都会用到。
package sshconf

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"bothside/internal/i18n"
)

// Host 是 SSH 配置文件里的一个 Host 段。
type Host struct {
	// Alias 是这一段的第一个具体名称（不含通配符），也就是 ssh 命令里用的别名。
	Alias        string
	HostName     string
	User         string
	Port         string
	IdentityFile string
}

// Target 返回这个别名实际连接的地址：有 HostName 用 HostName，否则就是别名本身。
func (h Host) Target() string {
	if h.HostName != "" {
		return h.HostName
	}
	return h.Alias
}

// Parse 读取 SSH 配置文件的内容。只识别 bothside 用到的几项；Match 段会被跳过。
func Parse(text string) []Host {
	var hosts []Host
	var cur *Host
	inMatch := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value := splitLine(line)
		switch strings.ToLower(key) {
		case "host":
			inMatch = false
			hosts = append(hosts, Host{Alias: firstConcrete(value)})
			cur = &hosts[len(hosts)-1]
			continue
		case "match":
			inMatch = true
			cur = nil
			continue
		}
		if cur == nil || inMatch {
			continue
		}
		switch strings.ToLower(key) {
		case "hostname":
			cur.HostName = value
		case "user":
			cur.User = value
		case "port":
			cur.Port = value
		case "identityfile":
			if cur.IdentityFile == "" {
				cur.IdentityFile = value
			}
		}
	}
	return hosts
}

func splitLine(line string) (key, value string) {
	i := strings.IndexAny(line, " \t=")
	if i < 0 {
		return line, ""
	}
	key = line[:i]
	value = strings.TrimLeft(line[i:], " \t=")
	value = strings.TrimSpace(value)
	if len(value) >= 2 && strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) {
		value = value[1 : len(value)-1]
	}
	return key, value
}

func firstConcrete(patterns string) string {
	for _, p := range strings.Fields(patterns) {
		if !strings.ContainsAny(p, "*?!") {
			return p
		}
	}
	return ""
}

// FindByAddress 查找连接到 addrs 中任意一个地址的别名。
func FindByAddress(hosts []Host, addrs ...string) (Host, bool) {
	for _, h := range hosts {
		if h.Alias == "" {
			continue
		}
		target := strings.TrimSuffix(h.Target(), ".")
		for _, a := range addrs {
			if a != "" && strings.EqualFold(target, strings.TrimSuffix(a, ".")) {
				return h, true
			}
		}
	}
	return Host{}, false
}

// HasAlias 判断配置里是否已经有这个别名。
func HasAlias(hosts []Host, alias string) bool {
	for _, h := range hosts {
		if strings.EqualFold(h.Alias, alias) {
			return true
		}
	}
	return false
}

var aliasPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CheckAlias 检查别名是否合法：字母或数字开头，只含字母、数字、点、下划线和短横线。
func CheckAlias(alias string) error { return CheckAliasIn(alias, i18n.Zh) }

// CheckAliasIn 按向导的界面语言返回别名校验提示。
func CheckAliasIn(alias string, lang i18n.Lang) error {
	if alias == "" {
		return errors.New(lang.T("请填写别名", "Enter an SSH alias."))
	}
	if !aliasPattern.MatchString(alias) {
		return errors.New(lang.T("别名只能使用英文字母、数字、点、下划线和短横线，并以字母或数字开头",
			"Start the alias with a letter or number. Use only A–Z, a–z, 0–9, periods, underscores, and hyphens."))
	}
	return nil
}

// Option 是 Host 段里的一行设置。
type Option struct{ Key, Value string }

// Block 生成要追加到 SSH 配置文件末尾的一段内容，带上"由 bothside 添加"的注释。
func Block(note, alias string, options ...Option) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n# 以下由 bothside 添加（%s）\n", note)
	fmt.Fprintf(&b, "Host %s\n", alias)
	for _, o := range options {
		value := o.Value
		if strings.ContainsAny(value, " \t") {
			value = `"` + value + `"`
		}
		fmt.Fprintf(&b, "    %s %s\n", o.Key, value)
	}
	return b.String()
}
