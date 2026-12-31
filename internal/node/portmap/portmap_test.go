package portmap

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/node/portmap/igdtest"
	"github.com/0xDxTz/gapura/internal/platform/platformtest"
)

type rig struct {
	*testing.T
	r       *igdtest.Router
	m       *Manager
	o       Options
	changes atomic.Int32
	stop    func()
}

func newRig(t *testing.T, change func(*igdtest.Router)) *rig {
	t.Helper()
	r, err := igdtest.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	if change != nil {
		r.Do(change)
	}
	g := &rig{T: t, r: r}
	g.o = Options{Log: slog.New(slog.NewTextHandler(t.Output(), nil)), File: filepath.Join(t.TempDir(), "router.json"),
		Changed: func() { g.changes.Add(1) },
		Route:   func() (Route, error) { return Route{Gateway: r.LAN, Local: netip.MustParseAddr("127.0.0.1")}, nil },
		SSDP:    r.SSDP, SSDPPort: r.SSDP.Port(), PMPPort: r.PMPPort}
	g.start()
	return g
}

func (g *rig) start() {
	g.m = New(g.o)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); g.m.Run(ctx) }()
	g.stop = func() { cancel(); <-done }
	g.Cleanup(g.stop)
}

func (g *rig) eventually(what string, ok func() bool) {
	g.Helper()
	for range 400 {
		if ok() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	g.Fatalf("timed out: %s; router %+v, server %+v, table %+v", what, g.m.Router(), g.m.Server("a"), g.r.Table())
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// game answers every line and datagram with "pong".
func game(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	port := l.Addr().(*net.TCPAddr).Port
	u, err := net.ListenPacket("udp", fmt.Sprint("127.0.0.1:", port))
	if err != nil {
		t.Skip("the port is taken for UDP")
	}
	t.Cleanup(func() { u.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); bufio.NewReader(c).ReadString('\n'); io.WriteString(c, "pong\n") }()
		}
	}()
	go func() {
		b := make([]byte, 100)
		for {
			_, from, err := u.ReadFrom(b)
			if err != nil {
				return
			}
			u.WriteTo([]byte("pong\n"), from)
		}
	}()
	return port
}

func reach(network, addr string) string {
	c, err := net.DialTimeout(network, addr, time.Second)
	if err != nil {
		return err.Error()
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(time.Second))
	io.WriteString(c, "ping\n")
	s, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return err.Error()
	}
	return strings.TrimSpace(s)
}

func TestOpensAndCloses(t *testing.T) {
	platformtest.Loopback(t, "127.0.0.2")
	for _, method := range []string{"upnp", "nat-pmp"} {
		t.Run(method, func(t *testing.T) {
			g := newRig(t, func(r *igdtest.Router) { r.PMP, r.UPnP = method == "nat-pmp", method == "upnp" })
			port := game(t)
			outside := igdtest.Outside(port)
			g.m.Set("a", []Port{{"tcp", port}, {"udp", port}})
			time.Sleep(300 * time.Millisecond)
			if calls := g.r.Calls(); len(calls) != 0 || g.m.Router().State != Off {
				t.Fatalf("asked the router although nobody allowed it: %v %+v", calls, g.m.Router())
			}
			g.m.Enable(true)
			g.eventually("open", func() bool { return g.m.Server("a").State == Open })
			if st := g.m.Server("a"); st.External.String() != "8.8.4.4" || st.Method != method {
				t.Errorf("%+v", st)
			}
			for _, network := range []string{"tcp", "udp"} {
				if got := reach(network, outside); got != "pong" {
					t.Errorf("%s from outside: %s", network, got)
				}
			}
			if e := g.r.Table()[fmt.Sprint("tcp ", port)]; e.Lease != 3600 {
				t.Errorf("lease %d", e.Lease)
			}
			g.m.Set("a", nil) // it stopped
			g.eventually("closed", func() bool { return len(g.r.Table()) == 0 })
			if got := reach("tcp", outside); got == "pong" {
				t.Error("still reachable after the game stopped")
			}
			g.m.Set("a", []Port{{"tcp", port}})
			g.eventually("open again", func() bool { return g.m.Server("a").State == Open })
			g.m.Enable(false)
			g.eventually("closed when turned off", func() bool { return len(g.r.Table()) == 0 && g.m.Router().State == Off })
			if g.changes.Load() == 0 {
				t.Error("nobody was told")
			}
		})
	}
}

// Renewing is what a step does, so the clock is not needed.
func TestRenewsAfterTheRouterForgot(t *testing.T) {
	g := newRig(t, nil)
	p := Port{"tcp", freePort(t)}
	g.m.Enable(true)
	g.m.Set("a", []Port{p})
	g.eventually("open", func() bool { return g.m.Server("a").State == Open && len(g.r.Table()) == 1 })
	g.r.Reboot()
	g.m.wake() // as the timer does
	g.eventually("open after a restart of the router", func() bool { return len(g.r.Table()) == 1 })
}

func TestAKilledNodeClosesLater(t *testing.T) {
	g := newRig(t, func(r *igdtest.Router) { r.PMP, r.Forever = false, true })
	p := Port{"udp", freePort(t)}
	g.m.Enable(true)
	g.m.Set("a", []Port{p})
	g.eventually("open for ever", func() bool { e, ok := g.r.Table()[fmt.Sprint("udp ", p.Port)]; return ok && e.Lease == 0 })
	g.stop()
	if len(g.r.Table()) != 1 {
		t.Fatal("the game still runs, so its port must stay open while the node restarts")
	}
	g.start() // the server is gone, and the owner may even have turned the feature off
	g.m.wake()
	g.eventually("closed by the next node", func() bool { return len(g.r.Table()) == 0 })
}

func TestLeavesTheMappingsOfOthersAlone(t *testing.T) {
	g := newRig(t, func(r *igdtest.Router) { r.PMP = false })
	tv, hand := Port{"tcp", freePort(t)}, Port{"tcp", freePort(t)}
	g.r.Put("tcp", tv.Port, igdtest.Entry{Client: "192.168.1.50", Port: tv.Port, Description: "TV"})
	g.r.Put("tcp", hand.Port, igdtest.Entry{Client: "127.0.0.1", Port: hand.Port, Description: "by hand"})
	g.m.Enable(true)
	g.m.Set("a", []Port{tv})
	g.m.Set("b", []Port{hand})
	g.eventually("conflict", func() bool { return g.m.Server("a").State == Conflict && g.m.Server("a").Port == tv.Port })
	g.eventually("one made by hand is as good", func() bool { return g.m.Server("b").State == Open })
	g.m.Set("a", nil)
	g.m.Set("b", nil)
	g.m.Enable(false)
	g.eventually("off", func() bool { return g.m.Router().State == Off })
	if got := g.r.Table(); len(got) != 2 {
		t.Fatalf("something was removed: %+v", got)
	}
	if calls := g.r.Calls(); slices.Contains(calls, "AddPortMapping") || slices.Contains(calls, "DeletePortMapping") {
		t.Errorf("the table was touched: %v", calls)
	}
}

func TestConflictOverNATPMP(t *testing.T) {
	g := newRig(t, func(r *igdtest.Router) { r.UPnP = false })
	p := Port{"tcp", freePort(t)}
	g.r.Put("tcp", p.Port, igdtest.Entry{Client: "192.168.1.50", Port: p.Port})
	g.m.Enable(true)
	g.m.Set("a", []Port{p})
	g.eventually("conflict", func() bool { return g.m.Server("a").State == Conflict })
}

func TestRecognisesSharedAddresses(t *testing.T) {
	for ext, want := range map[string]string{"100.72.3.4": CGNAT, "10.20.30.40": DoubleNAT, "192.168.0.7": DoubleNAT, "0.0.0.0": Offline, "8.8.4.4": Open} {
		for _, pmp := range []bool{true, false} {
			t.Run(fmt.Sprint(ext, " pmp=", pmp), func(t *testing.T) {
				t.Parallel()
				g := newRig(t, func(r *igdtest.Router) { r.PMP, r.UPnP, r.External = pmp, !pmp, ext })
				g.m.Set("a", []Port{{"tcp", freePort(t)}})
				g.m.Enable(true)
				g.eventually(want, func() bool { return g.m.Server("a").State == want })
				if want != Open && len(g.r.Table()) != 0 {
					t.Error("opened a port that leads nowhere")
				}
			})
		}
	}
}

func TestSaysWhyItFailed(t *testing.T) {
	g := newRig(t, func(r *igdtest.Router) { r.PMP, r.Refuse = false, 606 })
	p := freePort(t)
	g.m.Enable(true)
	g.m.Set("a", []Port{{"tcp", p}})
	g.eventually("refused", func() bool { return g.m.Server("a").State == Refused })
	if st := g.m.Server("a"); st.Port != p || !strings.Contains(st.Detail, "606") || strings.Contains(st.Detail, "something the router says") {
		t.Errorf("%+v", st)
	}
	none := newRig(t, func(r *igdtest.Router) { r.PMP, r.UPnP = false, false })
	none.m.Enable(true)
	none.eventually("no router", func() bool { return none.m.Router().State == None })
}

func TestPublicMachineNeedsNoRouter(t *testing.T) {
	g := newRig(t, nil)
	g.stop()
	g.o.Route = func() (Route, error) {
		return Route{Gateway: netip.MustParseAddr("8.8.4.1"), Local: netip.MustParseAddr("8.8.4.4")}, nil
	}
	g.start()
	g.m.Enable(true)
	g.eventually("direct", func() bool { return g.m.Router().State == Direct })
	if len(g.r.Calls()) != 0 {
		t.Error("asked somebody")
	}
}

// Whatever a router answers, it can neither send us elsewhere nor fill the
// memory nor hold us up.
func TestHostileRouter(t *testing.T) {
	var elsewhere atomic.Int32
	victim := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { elsewhere.Add(1) }))
	l, err := net.Listen("tcp", "127.0.0.3:0") // another device in the network
	if err != nil {
		t.Skip(err)
	}
	victim.Listener = l
	victim.Start()
	defer victim.Close()
	bad := map[string]func(*igdtest.Router){
		"location elsewhere": func(r *igdtest.Router) { r.Location = victim.URL + "/desc.xml" },
		"location by name":   func(r *igdtest.Router) { r.Location = "http://localhost:80/desc.xml" },
		"other scheme":       func(r *igdtest.Router) { r.Location = "file:///etc/passwd" },
		"redirect": func(r *igdtest.Router) {
			r.Hostile = func(w http.ResponseWriter, q *http.Request) { http.Redirect(w, q, victim.URL, http.StatusFound) }
		},
		"control elsewhere": func(r *igdtest.Router) {
			r.Hostile = func(w http.ResponseWriter, q *http.Request) {
				fmt.Fprintf(w, `<root><URLBase>%s</URLBase><device><serviceList><service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>%s/ctl</controlURL></service></serviceList></device></root>`, victim.URL, victim.URL)
			}
		},
		"endless": func(r *igdtest.Router) {
			r.Hostile = func(w http.ResponseWriter, q *http.Request) {
				for q.Context().Err() == nil {
					if _, err := w.Write([]byte(strings.Repeat("<device>", 1000))); err != nil {
						return
					}
				}
			}
		},
		"deep": func(r *igdtest.Router) {
			r.Hostile = func(w http.ResponseWriter, q *http.Request) {
				io.WriteString(w, "<root>"+strings.Repeat("<device><deviceList>", 12000))
			}
		},
		"nonsense": func(r *igdtest.Router) {
			r.Hostile = func(w http.ResponseWriter, q *http.Request) { w.Write([]byte{0, 1, 2, 0xff}) }
		},
		"hangs": func(r *igdtest.Router) {
			r.Hostile = func(w http.ResponseWriter, q *http.Request) { <-q.Context().Done() }
		},
	}
	for name, change := range bad {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := newRig(t, func(r *igdtest.Router) { r.PMP = false; change(r) })
			g.m.Set("a", []Port{{"tcp", freePort(t)}})
			g.m.Enable(true)
			g.eventually("given up", func() bool { return g.m.Router().State == None })
		})
	}
	t.Cleanup(func() {
		if n := elsewhere.Load(); n != 0 {
			t.Errorf("%d requests went to another device", n)
		}
	})
}

// A device that is not the gateway answers first.
func TestAnswersOfOthersAreIgnored(t *testing.T) {
	impostor, err := igdtest.New()
	if err != nil {
		t.Fatal(err)
	}
	defer impostor.Close()
	g := newRig(t, func(r *igdtest.Router) { r.PMP = false })
	g.stop()
	other := netip.MustParseAddr("127.0.0.4")
	g.o.Route = func() (Route, error) { return Route{Gateway: other, Local: netip.MustParseAddr("127.0.0.1")}, nil }
	g.o.SSDP = impostor.SSDP
	g.start()
	g.m.Enable(true)
	g.eventually("nobody", func() bool { return g.m.Router().State == None })
	if len(impostor.Calls()) != 0 {
		t.Error("listened to somebody who is not the gateway")
	}
}

func TestNATPMPNonsense(t *testing.T) {
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	go func() {
		b := make([]byte, 64)
		for i := 0; ; i++ {
			_, from, err := c.ReadFrom(b)
			if err != nil {
				return
			}
			for _, junk := range [][]byte{{}, {0}, {0, 128}, {0, 128, 0, 0, 0, 0, 0, 0}, {9, 128, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1}, make([]byte, 900)} {
				c.WriteTo(junk, from)
			}
		}
	}()
	n := &natpmp{to: c.LocalAddr().(*net.UDPAddr).AddrPort()}
	if a, err := n.external(context.Background()); err == nil {
		t.Errorf("believed %v", a)
	}
}

func FuzzRouterAnswers(f *testing.F) {
	f.Add([]byte("HTTP/1.1 200 OK\r\nLOCATION: http://192.168.1.1/x\r\n\r\n"))
	f.Add([]byte("<a><b>1</b></a>"))
	f.Fuzz(func(t *testing.T, b []byte) {
		location(b)
		leaves(b)
	})
}
