package sleep

import (
	"testing"

	"golang.org/x/sys/unix"
)

// rawListen binds the way a careless game does: without SO_REUSEADDR.
func rawListen(t *testing.T, port int) (release func()) {
	t.Helper()
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Bind(fd, &unix.SockaddrInet4{Port: port}); err != nil {
		t.Errorf("the port is still taken: %v", err)
	} else if err := unix.Listen(fd, 1); err != nil {
		t.Error(err)
	}
	return func() { unix.Close(fd) }
}
