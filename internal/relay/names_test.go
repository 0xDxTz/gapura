package relay

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// A friend types survival.budi.play.example and nothing else.
func TestNames(t *testing.T) {
	java, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(t, func(o *ExitOptions) {
		o.Host, o.Domain, o.Java, o.Label = "203.0.113.5", "play.example", java, func(link string) string {
			if link == "home" {
				return "budi"
			}
			return ""
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); r.exit.Run(ctx) }()
	defer func() { cancel(); <-done }()
	one, two := newEcho(t), newEcho(t)
	r.offer("a", Offer{ID: "a/game", Protocol: "tcp", Port: one.port, Name: "Survival!", Java: true}, Offer{ID: "a/map", Protocol: "udp", Port: one.port, Name: "Survival!"})
	r.offer("b", Offer{ID: "b/game", Protocol: "tcp", Port: two.port, Name: "survival", Java: true})
	r.offer("c", Offer{ID: "c/game", Protocol: "tcp", Port: two.port, Name: "生存", Java: true})
	r.eventually("names", func() bool { return len(r.home.Status().Ports) == 4 })
	s := r.home.Status()
	shared := addrPort(java)
	for id, want := range map[string]string{"a/game": "survival.budi.play.example", "b/game": "survival-2.budi.play.example", "c/game": "server.budi.play.example"} {
		if got := s.Ports[id]; got.Host != want || got.Port != shared {
			t.Errorf("%s: %+v, want %s", id, got, want)
		}
	}
	if s.Host != "budi.play.example" || s.Ports["a/map"].Host != "" || s.Ports["a/map"].Port == shared {
		t.Errorf("other games keep a number: %+v", s)
	}
	join := func(host, more string) (string, error) {
		c, err := net.Dial("tcp", java.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(3 * time.Second))
		c.Write(append(JavaHello(host, 25565), more...))
		b := make([]byte, len(JavaHello(host, 25565))+len(more))
		n, err := io.ReadFull(c, b)
		return string(b[:n]), err
	}
	for _, host := range []string{"survival.budi.play.example", "SURVIVAL.budi.play.example.", "survival.budi.play.example\x00FML3\x00", "survival-2.budi.play.example"} {
		if got, err := join(host, "and more"); err != nil || got != string(JavaHello(host, 25565))+"and more" {
			t.Errorf("%q: the game heard %q, %v", host, got, err)
		}
	}
	if len(two.visitors()) != 1 || len(one.visitors()) != 1 {
		t.Error("went to the wrong game")
	}
	for _, host := range []string{"", "budi.play.example", "creative.budi.play.example", "survival.siti.play.example", "203.0.113.5", "a/game"} {
		if got, err := join(host, ""); err == nil {
			t.Errorf("%q led to %q", host, got)
		}
	}
	r.offer("a")
	r.eventually("the name is free", func() bool { _, err := join("survival.budi.play.example", ""); return err != nil })
	if _, err := join("survival-2.budi.play.example", ""); err != nil {
		t.Errorf("the other one is gone too: %v", err)
	}
	// Nobody may hold the door open without a word.
	c, _ := net.Dial("tcp", java.Addr().String())
	defer c.Close()
	start := time.Now()
	c.Read(make([]byte, 1))
	if d := time.Since(start); d > helloTime+2*time.Second {
		t.Errorf("waited %v", d)
	}
}

func TestHelloHost(t *testing.T) {
	good := JavaHello("a.example", 25565)
	size, n := binary.Uvarint(good)
	if h, err := helloHost(good[n : n+int(size)]); h != "a.example" || err != nil {
		t.Errorf("%q %v", h, err)
	}
	for _, bad := range [][]byte{nil, {0}, {1, 0, 1, 'a', 0, 0, 1}, {0, 0, 200, 'a', 0, 0, 1}, {0, 0, 1, 'a'}, {0, 0, 1, 0xff, 0, 0, 1}, bytes.Repeat([]byte{0xff}, 40)} {
		if h, err := helloHost(bad); err == nil {
			t.Errorf("%x is %q", bad, h)
		}
	}
}

func TestLabel(t *testing.T) {
	for in, want := range map[string]string{"Survival!": "survival", " Budi & Siti ": "budi-siti", "a--b": "a-b", "生存": "", "": "", "Ünder": "nder", strings.Repeat("x", 100): strings.Repeat("x", 40)} {
		if got := Label(in); got != want {
			t.Errorf("%q gave %q", in, got)
		}
	}
	for i := range 3 {
		if l := Label(fmt.Sprint("a.b/", i)); l != fmt.Sprint("a-b-", i) {
			t.Error(l)
		}
	}
}

func FuzzHello(f *testing.F) {
	f.Add(JavaHello("a.example", 1))
	f.Fuzz(func(t *testing.T, b []byte) {
		ours, theirs := net.Pipe()
		go func() { theirs.Write(b); theirs.Close() }()
		readHello(ours)
		ours.Close()
	})
}
