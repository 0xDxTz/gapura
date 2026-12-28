// Package netguard keeps requests to addresses that others choose away from
// private networks. It is shared by panel and node.
package netguard

import (
	"errors"
	"net/netip"
	"syscall"
)

// ErrPrivate is returned when a connection would leave the public internet.
var ErrPrivate = errors.New("the address is private")

// Control is a net.Dialer.Control that refuses private addresses. It sees the
// address after DNS resolution, right before connecting: checking the URL or a
// separate lookup could be tricked by a name that resolves differently later.
func Control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if IsPrivate(ap.Addr()) {
		return ErrPrivate
	}
	return nil
}

// special lists ranges that netip does not classify but that are not the
// public internet either (IANA special-purpose registries).
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // CGNAT, also Tailscale
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"), // includes Teredo, which embeds IPv4
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), // 6to4, embeds IPv4
	netip.MustParsePrefix("fec0::/10"),
}

var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// IsPrivate reports whether an address is not on the public internet.
func IsPrivate(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if nat64.Contains(ip) { // a gateway would connect to the embedded address
		b := ip.As16()
		ip = netip.AddrFrom4([4]byte(b[12:]))
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return true
	}
	for _, p := range special {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
