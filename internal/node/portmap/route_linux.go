package portmap

import (
	"encoding/binary"
	"math"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

func defaultGateway() (netip.Addr, error) {
	b, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return netip.Addr{}, err
	}
	return parseRoutes(string(b))
}

// parseRoutes finds the default route with the lowest metric. Addresses are
// printed as the hexadecimal number that the bytes make on this machine.
func parseRoutes(table string) (netip.Addr, error) {
	const up, viaGateway = 1, 2
	best, found := uint64(math.MaxUint64), netip.Addr{}
	for line := range strings.Lines(table) {
		f := strings.Fields(line) // Iface Destination Gateway Flags RefCnt Use Metric Mask ...
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		gw, err1 := strconv.ParseUint(f[2], 16, 32)
		flags, err2 := strconv.ParseUint(f[3], 16, 16)
		metric, err3 := strconv.ParseUint(f[6], 10, 32)
		if err1 != nil || err2 != nil || err3 != nil || flags&up == 0 || flags&viaGateway == 0 || metric >= best {
			continue
		}
		var a [4]byte
		binary.NativeEndian.PutUint32(a[:], uint32(gw))
		best, found = metric, netip.AddrFrom4(a)
	}
	if !found.IsValid() {
		return found, errNoRoute
	}
	return found, nil
}
