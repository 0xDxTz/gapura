package node

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

const maxPeers = 64 // for each port and round; one from outside is enough

// connected lists who has a TCP connection to one of the ports right now, from
// the tables of the kernel.
func connected[T any](ports map[int]T) map[int][]netip.Addr {
	out := map[int][]netip.Addr{}
	for _, name := range []string{"/proc/self/net/tcp", "/proc/self/net/tcp6"} {
		f, err := os.Open(name)
		if err != nil {
			continue
		}
		lines := bufio.NewScanner(f)
		for lines.Scan() {
			if port, peer, ok := parsePeer(lines.Text()); ok {
				if _, ours := ports[port]; ours && len(out[port]) < maxPeers {
					out[port] = append(out[port], peer)
				}
			}
		}
		f.Close()
	}
	return out
}

// parsePeer reads "0: 0100007F:63DD 0200007F:C350 01 ...": our end, the other
// end, and state 1 for an established connection.
func parsePeer(line string) (port int, peer netip.Addr, ok bool) {
	f := strings.Fields(line)
	if len(f) < 4 || f[3] != "01" {
		return 0, peer, false
	}
	_, local, _ := strings.Cut(f[1], ":")
	remote, _, _ := strings.Cut(f[2], ":")
	p, err := strconv.ParseUint(local, 16, 16)
	b, err2 := hex.DecodeString(remote)
	if err != nil || err2 != nil || len(b)%4 != 0 {
		return 0, peer, false
	}
	for i := 0; i < len(b); i += 4 { // printed as numbers of this machine's byte order
		binary.NativeEndian.PutUint32(b[i:], binary.BigEndian.Uint32(b[i:]))
	}
	peer, ok = netip.AddrFromSlice(b)
	return int(p), peer.Unmap(), ok
}
