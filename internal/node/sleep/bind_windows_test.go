package sleep

import (
	"net"
	"strconv"
	"testing"
)

// rawListen binds the way a game does; nobody sets SO_REUSEADDR on Windows.
func rawListen(t *testing.T, port int) (release func()) {
	t.Helper()
	ln, err := net.Listen("tcp4", "0.0.0.0:"+strconv.Itoa(port))
	if err != nil {
		t.Errorf("the port is still taken: %v", err)
		return func() {}
	}
	return func() { ln.Close() }
}
