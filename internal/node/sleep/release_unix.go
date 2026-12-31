//go:build unix

package sleep

import (
	"net"

	"golang.org/x/sys/unix"
)

// release closes a listener so that it hears nothing more at once. Closing
// alone would leave it open in a child that was forked a moment ago, by another
// server that starts, and holds a copy until it runs its program.
func release(ln net.Listener) {
	if t, ok := ln.(*net.TCPListener); ok {
		if raw, err := t.SyscallConn(); err == nil {
			raw.Control(func(fd uintptr) { unix.Shutdown(int(fd), unix.SHUT_RDWR) }) //nolint:errcheck // closing follows
		}
	}
	ln.Close()
}
