// Package tailscale 获取本机在 Tailscale 网络中的信息。
package tailscale

import (
	"net"
	"net/netip"
	"strings"
)

// Tailscale 给设备分配的地址都在这个范围内。
var tailnetRange = netip.MustParsePrefix("100.64.0.0/10")

// LocalIPv4 返回本机 Tailscale 网卡上的 IPv4 地址。Tailscale 没有连接时 ok 为 false。
func LocalIPv4() (ip netip.Addr, ok bool) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return netip.Addr{}, false
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || !strings.Contains(strings.ToLower(ifc.Name), "tailscale") {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			prefix, err := netip.ParsePrefix(a.String())
			if err != nil {
				continue
			}
			if addr := prefix.Addr(); addr.Is4() && tailnetRange.Contains(addr) {
				return addr, true
			}
		}
	}
	return netip.Addr{}, false
}
