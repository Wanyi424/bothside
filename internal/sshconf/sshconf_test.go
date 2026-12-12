package sshconf

import (
	"strings"
	"testing"
)

const sample = `
# Windows 上的 SSH 配置示例
Host mac-dev
    HostName 100.64.0.2
    User alice
    IdentityFile C:/Users/Alice/.ssh/id_ed25519
    IdentitiesOnly yes
    BatchMode yes

Host *.example github.com
  User git

Match host foo
  User nobody

Host=quoted
  HostName="my mac.local"
  Port 2222
`

func TestParse(t *testing.T) {
	hosts := Parse(sample)
	if len(hosts) != 3 {
		t.Fatalf("应解析出 3 个 Host 段，实际 %d：%+v", len(hosts), hosts)
	}
	mac := hosts[0]
	if mac.Alias != "mac-dev" || mac.HostName != "100.64.0.2" || mac.User != "alice" ||
		mac.IdentityFile != "C:/Users/Alice/.ssh/id_ed25519" {
		t.Errorf("mac-dev 解析错误：%+v", mac)
	}
	if hosts[1].Alias != "github.com" || hosts[1].User != "git" {
		t.Errorf("应跳过通配符，取第一个具体名称：%+v", hosts[1])
	}
	if hosts[2].Alias != "quoted" || hosts[2].HostName != "my mac.local" || hosts[2].Port != "2222" {
		t.Errorf("带等号和引号的写法解析错误：%+v", hosts[2])
	}
}

func TestFindByAddress(t *testing.T) {
	hosts := Parse(sample)
	if h, ok := FindByAddress(hosts, "", "100.64.0.2"); !ok || h.Alias != "mac-dev" {
		t.Errorf("应按 IP 找到 mac-dev：%+v", h)
	}
	if h, ok := FindByAddress(hosts, "MY MAC.local."); !ok || h.Alias != "quoted" {
		t.Errorf("应不区分大小写、忽略末尾的点：%+v", h)
	}
	if _, ok := FindByAddress(hosts, "100.1.1.1"); ok {
		t.Error("不应找到不存在的地址")
	}
	if !HasAlias(hosts, "MAC-DEV") || HasAlias(hosts, "bothside-mac") {
		t.Error("HasAlias 判断错误")
	}
}

func TestBlockAndAlias(t *testing.T) {
	b := Block("Windows → Mac", "bothside-mac", Option{"HostName", "100.1.2.3"}, Option{"IdentityFile", "~/.ssh/my key"})
	for _, want := range []string{"# 以下由 bothside 添加（Windows → Mac）", "Host bothside-mac", "    HostName 100.1.2.3", `IdentityFile "~/.ssh/my key"`} {
		if !strings.Contains(b, want) {
			t.Errorf("缺少 %q：\n%s", want, b)
		}
	}
	if hosts := Parse(b); len(hosts) != 1 || hosts[0].IdentityFile != "~/.ssh/my key" {
		t.Errorf("生成的内容应能被重新解析：%+v", hosts)
	}
	for _, ok := range []string{"bothside-mac", "win.2", "a_b"} {
		if CheckAlias(ok) != nil {
			t.Errorf("%q 应合法", ok)
		}
	}
	for _, bad := range []string{"", "-a", "a b", "中文", "a*"} {
		if CheckAlias(bad) == nil {
			t.Errorf("%q 应不合法", bad)
		}
	}
}
