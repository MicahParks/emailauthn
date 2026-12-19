package clientip

import (
	"net/netip"
	"strings"
)

type Header interface {
	Values(key string) []string
}

func From(header Header, remoteAddr, trustedHeader string) *netip.Addr {
	if trustedHeader != "" {
		values := strings.Split(strings.Join(header.Values(trustedHeader), ","), ",")
		if addr, ok := Parse(strings.TrimSpace(values[len(values)-1])); ok {
			return &addr
		}
	}
	if addr, ok := Parse(remoteAddr); ok {
		return &addr
	}
	return nil
}

// Key names the client a per-IP limit counts: an IPv4 address, or an IPv6 address's /64, since one host
// commonly holds a whole /64 and could otherwise rotate through it.
func Key(addr netip.Addr) string {
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}
	return netip.PrefixFrom(addr, 64).Masked().String()
}

func Parse(raw string) (netip.Addr, bool) {
	if addrPort, err := netip.ParseAddrPort(raw); err == nil {
		return addrPort.Addr().Unmap(), true
	}
	if addr, err := netip.ParseAddr(raw); err == nil {
		return addr.Unmap(), true
	}
	return netip.Addr{}, false
}
