package portmap

import (
	"errors"
	"math"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

// defaultGateway takes the gateway of the adapter that Windows prefers for IPv4.
func defaultGateway() (netip.Addr, error) {
	size := uint32(16 << 10)
	var first *windows.IpAdapterAddresses
	for range 4 {
		buf := make([]byte, size)
		first = (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS, 0, first, &size)
		if err == nil {
			break
		}
		if first = nil; !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			return netip.Addr{}, err
		}
	}
	best, found := uint32(math.MaxUint32), netip.Addr{}
	for a := first; a != nil; a = a.Next {
		if a.OperStatus != windows.IfOperStatusUp || a.Ipv4Metric >= best {
			continue
		}
		for g := a.FirstGatewayAddress; g != nil; g = g.Next {
			if ip, ok := netip.AddrFromSlice(g.Address.IP().To4()); ok && !ip.IsUnspecified() {
				best, found = a.Ipv4Metric, ip
				break
			}
		}
	}
	if !found.IsValid() {
		return found, errNoRoute
	}
	return found, nil
}
