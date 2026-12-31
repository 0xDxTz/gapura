package sleep

import (
	"net"
	"testing"
)

// A process that was forked but has not run its program yet holds a copy of
// every socket. The game has to get the port all the same.
func TestReleaseReachesCopies(t *testing.T) {
	ln, err := bind(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	copied, err := ln.(*net.TCPListener).File()
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	release(ln)
	if c, err := net.Dial("tcp", (&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}).String()); err == nil {
		c.Close()
		t.Error("somebody still answers")
	}
	game, err := bind(t.Context(), port)
	if err != nil {
		t.Fatal("the game cannot start: ", err)
	}
	game.Close()
}
