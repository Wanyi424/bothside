package system

import "strings"

// FirewallRule 是一条防火墙规则里 bothside 关心的部分。
type FirewallRule struct {
	Exists  bool `json:"exists"`
	Enabled bool `json:"enabled"`
	// Remote 是允许访问的远程地址；不限制时为 ["Any"]。
	Remote  []string `json:"remote"`
	Ports   []string `json:"ports"`
	Program string   `json:"program,omitempty"`
}

// ParseFirewallRule 解析 Windows 防火墙保存在注册表里的规则原文（格式见微软文档
// MS-GPFAS 第 2.2.2.10 节），例如：
//
//	v2.33|Action=Allow|Active=TRUE|Dir=In|Protocol=6|LPort=22|RA4=100.64.0.2|App=...|Name=...|
//
// 直接读注册表只要零点几秒，也不需要管理员权限；用 PowerShell 的 Get-NetFirewallRule 要好几秒。
func ParseFirewallRule(raw string) FirewallRule {
	r := FirewallRule{Exists: true}
	for _, field := range strings.Split(raw, "|") {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		switch key {
		case "Active":
			r.Enabled = strings.EqualFold(value, "TRUE")
		case "RA4", "RA6":
			r.Remote = append(r.Remote, value)
		case "LPort":
			r.Ports = append(r.Ports, value)
		case "App":
			r.Program = value
		}
	}
	if len(r.Remote) == 0 {
		r.Remote = []string{"Any"}
	}
	return r
}
