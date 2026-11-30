package adb

import (
	"net/netip"
	"sort"
	"strings"
)

const (
	KindTailscale = "tailscale"
	KindLAN       = "lan"
)

var (
	tailscaleV4 = netip.MustParsePrefix("100.64.0.0/10")
	tailscaleV6 = netip.MustParsePrefix("fd7a:115c:a1e0::/48")
)

type Address struct {
	IP        string
	Interface string
	Kind      string
}

type ifaceAddr struct {
	iface string
	ip    netip.Addr
}

func parseIPAddr(out string) []ifaceAddr {
	var list []ifaceAddr
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || (fields[2] != "inet" && fields[2] != "inet6") {
			continue
		}
		iface, _, _ := strings.Cut(strings.TrimSuffix(fields[1], ":"), "@")
		prefix, err := netip.ParsePrefix(fields[3])
		if err != nil {
			continue
		}
		list = append(list, ifaceAddr{iface: iface, ip: prefix.Addr()})
	}
	return list
}

// ParseAddresses reads `ip -o addr show` from the phone and returns the addresses
// another machine can use to reach it: Tailscale first, then the local network.
func ParseAddresses(out string) []Address {
	seen := map[string]bool{}
	var list []Address
	for _, item := range parseIPAddr(out) {
		kind := classify(item.iface, item.ip)
		if kind == "" || seen[item.ip.String()] {
			continue
		}
		seen[item.ip.String()] = true
		list = append(list, Address{IP: item.ip.String(), Interface: item.iface, Kind: kind})
	}
	sort.SliceStable(list, func(i, j int) bool { return rank(list[i]) < rank(list[j]) })
	return list
}

// OtherVPN reports a VPN on the phone that is not Tailscale. Android runs one VPN
// at a time, so Tailscale cannot be on while it is.
func OtherVPN(out string) bool {
	for _, item := range parseIPAddr(out) {
		if strings.HasPrefix(item.iface, "tun") && item.ip.Is4() && !item.ip.IsLoopback() &&
			!item.ip.IsLinkLocalUnicast() && !tailscaleV4.Contains(item.ip) {
			return true
		}
	}
	return false
}

func classify(iface string, ip netip.Addr) string {
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return ""
	}
	if strings.HasPrefix(iface, "tun") && (tailscaleV4.Contains(ip) || tailscaleV6.Contains(ip)) {
		return KindTailscale
	}
	if ip.Is4() && ip.IsPrivate() && isLANInterface(iface) {
		return KindLAN
	}
	return ""
}

func isLANInterface(iface string) bool {
	for _, prefix := range []string{"wlan", "eth", "swlan", "ap", "softap"} {
		if strings.HasPrefix(iface, prefix) {
			return true
		}
	}
	return false
}

func rank(a Address) int {
	ip, _ := netip.ParseAddr(a.IP)
	switch {
	case a.Kind == KindTailscale && ip.Is4():
		return 0
	case a.Kind == KindTailscale:
		return 1
	default:
		return 2
	}
}
