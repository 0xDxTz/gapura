package node

import (
	"bufio"
	"context"
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

// listens reads the tables of the kernel, so the game does not notice.
func listens(_ context.Context, protocol string, port int) (open, known bool) {
	for _, name := range []string{"/proc/self/net/" + protocol, "/proc/self/net/" + protocol + "6"} {
		f, err := os.Open(name)
		if errors.Is(err, fs.ErrNotExist) && known { // no IPv6 here
			continue
		}
		if err != nil {
			return false, false
		}
		lines := bufio.NewScanner(f)
		for lines.Scan() {
			if p, ok := parseListener(lines.Text(), protocol); ok && p == port {
				open = true
			}
		}
		f.Close()
		if lines.Err() != nil && !open {
			return false, false
		}
		known = true
	}
	return open, known
}

// parseListener reads the same lines as parsePeer. A listener has state 0A. For
// UDP, 07 is a socket that hears everybody.
func parseListener(line, protocol string) (port int, ok bool) {
	want := "0A"
	if protocol == "udp" {
		want = "07"
	}
	f := strings.Fields(line)
	if len(f) < 4 || f[3] != want {
		return 0, false
	}
	_, local, _ := strings.Cut(f[1], ":")
	p, err := strconv.ParseUint(local, 16, 16)
	return int(p), err == nil
}
