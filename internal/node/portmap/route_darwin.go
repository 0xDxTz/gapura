package portmap

import (
	"net/netip"
	"syscall"
)

// defaultGateway reads the routing table of the kernel.
func defaultGateway() (netip.Addr, error) {
	table, err := syscall.RouteRIB(syscall.NET_RT_DUMP, 0) //nolint:staticcheck // the replacement is a module of its own
	if err != nil {
		return netip.Addr{}, err
	}
	messages, err := syscall.ParseRoutingMessage(table) //nolint:staticcheck
	if err != nil {
		return netip.Addr{}, err
	}
	const want = syscall.RTF_UP | syscall.RTF_GATEWAY
	for _, m := range messages {
		r, ok := m.(*syscall.RouteMessage) //nolint:staticcheck
		// Routes bound to one interface (IFSCOPE) are not the main one.
		if !ok || r.Header.Flags&want != want || r.Header.Flags&syscall.RTF_IFSCOPE != 0 {
			continue
		}
		addrs, err := syscall.ParseRoutingSockaddr(m) //nolint:staticcheck
		if err != nil || len(addrs) < 2 {
			continue
		}
		dst, ok1 := addrs[syscall.RTAX_DST].(*syscall.SockaddrInet4)
		gw, ok2 := addrs[syscall.RTAX_GATEWAY].(*syscall.SockaddrInet4)
		if ok1 && ok2 && dst.Addr == [4]byte{} {
			return netip.AddrFrom4(gw.Addr), nil
		}
	}
	return netip.Addr{}, errNoRoute
}
