package platformtest

import (
	"net"
	"testing"
)

// Loopback skips a test that needs more addresses of this machine than
// 127.0.0.1. Linux and Windows have all of 127.0.0.0/8; a Mac has one, until
// somebody adds others: sudo ifconfig lo0 alias 127.0.0.2
func Loopback(t testing.TB, addresses ...string) {
	t.Helper()
	for _, a := range addresses {
		c, err := net.ListenPacket("udp", net.JoinHostPort(a, "0"))
		if err != nil {
			t.Skipf("this machine does not have the address %s", a)
		}
		c.Close()
	}
}
