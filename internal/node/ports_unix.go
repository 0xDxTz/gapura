//go:build unix

package node

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// withoutReuse takes back the SO_REUSEADDR that Go sets on every listener.
func withoutReuse(_, _ string, c syscall.RawConn) error {
	var err error
	if e := c.Control(func(fd uintptr) { err = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEADDR, 0) }); e != nil {
		return e
	}
	return err
}
