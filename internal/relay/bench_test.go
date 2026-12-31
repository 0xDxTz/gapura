package relay

import (
	"context"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/tunnel"
)

// What a relay costs: go test -run '^$' -bench . ./internal/relay
//
// The line between home and relay is simulated: a delay, a rate, and lost
// packets, for which TCP makes everything behind them wait one round trip. The
// machine itself adds its own noise.

type lineOptions struct {
	delay time.Duration // one way
	mbit  float64       // 0 = as fast as it goes
	loss  float64       // share of packets
}

// line passes TCP connections on to an address under these conditions.
func line(tb testing.TB, to string, o lineOptions) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { l.Close() })
	type packet struct {
		data []byte
		at   time.Time
	}
	pipe := func(dst, src net.Conn) {
		defer dst.Close()
		q := make(chan packet, 1<<12)
		go func() {
			defer close(q)
			var free time.Time // when the line has sent what came before
			for {
				b := make([]byte, 1448)
				n, err := src.Read(b)
				if err != nil {
					return
				}
				now := time.Now()
				if free.Before(now) {
					free = now
				}
				if o.mbit > 0 {
					free = free.Add(time.Duration(float64(n*8) / o.mbit * 1000))
					time.Sleep(time.Until(free) - 5*time.Millisecond) // a short queue, as a good router has
				}
				q <- packet{b[:n], free.Add(o.delay)}
			}
		}()
		var wait time.Time
		for p := range q {
			if o.loss > 0 && rand.Float64() < o.loss {
				wait = p.at.Add(2 * o.delay) // sent again after one round trip
			}
			if p.at.Before(wait) {
				p.at = wait
			}
			time.Sleep(time.Until(p.at))
			if _, err := dst.Write(p.data); err != nil {
				return
			}
		}
	}
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", to)
			if err != nil {
				in.Close()
				continue
			}
			go pipe(in, out)
			go pipe(out, in)
		}
	}()
	return l.Addr().String()
}

// setUp returns the address of an echo game behind a relay with TLS and a
// pinned key, as `gapura relay` has it.
func setUp(b *testing.B, o lineOptions) (relayed string, direct string) {
	log := slog.New(slog.DiscardHandler)
	first := int(firstPort.Add(20)) - 20
	exit := NewExit(ExitOptions{Log: log, First: first, Last: first + 19, Limits: Limits{Ports: 5, Conns: 500, PerIP: 500}, Book: NewBook(nil, nil)})
	ctx, cancel := context.WithCancel(context.Background())
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := tunnel.AcceptMany(w, r); err == nil {
			exit.Serve(ctx, "home", c, nil)
		}
	}))
	var port int
	home := NewHome(HomeOptions{Log: log, Dial: func(ctx context.Context, _, protocol string, from netip.AddrPort) (net.Conn, error) {
		return DialGame(ctx, protocol, port, from.Addr())
	}})
	port = echoFor(b)
	home.Offer("a", []Offer{{ID: "a/game", Protocol: "both", Port: port}})
	done := make(chan struct{})
	go func() {
		defer close(done)
		tunnel.Run(ctx, tunnel.Options{Panel: "https://" + line(b, srv.Listener.Addr().String(), o), Pin: tunnel.KeyPin(srv.Certificate()), Many: true, Token: "x", Handler: home.Handler(), Log: log})
	}()
	b.Cleanup(func() { cancel(); <-done; srv.CloseClientConnections(); srv.Close() })
	for home.Status().Ports["a/game"].Port == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	at := func(p int) string { return netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(p)).String() }
	return at(home.Status().Ports["a/game"].Port), at(port)
}

func echoFor(b *testing.B) int {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		b.Fatal(err)
	}
	u, err := net.ListenPacket("udp", l.Addr().String())
	if err != nil {
		b.Skip(err)
	}
	b.Cleanup(func() { l.Close(); u.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	go func() {
		buf := make([]byte, 65536)
		for {
			n, from, err := u.ReadFrom(buf)
			if err != nil {
				return
			}
			u.WriteTo(buf[:n], from)
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

func report(b *testing.B, all []time.Duration) {
	slices.Sort(all)
	at := func(q float64) float64 { return float64(all[int(q*float64(len(all)-1))].Microseconds()) / 1000 }
	b.ReportMetric(at(.5), "ms-median")
	b.ReportMetric(at(.99), "ms-p99")
	b.ReportMetric(0, "ns/op")
}

func BenchmarkRoundTrip(b *testing.B) {
	relayed, direct := setUp(b, lineOptions{})
	for _, network := range []string{"tcp", "udp"} {
		for name, to := range map[string]string{"direct": direct, "relay": relayed} {
			b.Run(network+"/"+name, func(b *testing.B) {
				c, err := net.Dial(network, to)
				if err != nil {
					b.Fatal(err)
				}
				defer c.Close()
				msg, buf := []byte(strings.Repeat("x", 100)), make([]byte, 200)
				var all []time.Duration
				for b.Loop() {
					start := time.Now()
					c.Write(msg)
					if _, err := io.ReadAtLeast(c, buf, 100); err != nil {
						b.Fatal(err)
					}
					all = append(all, time.Since(start))
				}
				report(b, all)
			})
		}
	}
}

// Ten players over a home line: 40 ms round trip, 40 packets a second each.
func BenchmarkGameOverALine(b *testing.B) {
	for name, o := range map[string]lineOptions{
		"good":    {delay: 20 * time.Millisecond, mbit: 50},
		"loss=1%": {delay: 20 * time.Millisecond, mbit: 50, loss: .01},
	} {
		b.Run(name, func(b *testing.B) {
			relayed, _ := setUp(b, o)
			for b.Loop() {
				var mu sync.Mutex
				var all []time.Duration
				var wg sync.WaitGroup
				lost := 0
				for range 10 {
					wg.Go(func() {
						c, err := net.Dial("udp", relayed)
						if err != nil {
							return
						}
						defer c.Close()
						const packets = 400
						sent := make([]time.Time, packets)
						var m sync.Mutex
						go func() {
							for i := range packets {
								m.Lock()
								sent[i] = time.Now()
								m.Unlock()
								c.Write(append([]byte{byte(i >> 8), byte(i)}, make([]byte, 98)...))
								time.Sleep(25 * time.Millisecond)
							}
						}()
						buf, got := make([]byte, 200), 0
						for got < packets {
							c.SetReadDeadline(time.Now().Add(2 * time.Second))
							if _, err := c.Read(buf); err != nil {
								break
							}
							got++
							m.Lock()
							d := time.Since(sent[int(buf[0])<<8|int(buf[1])])
							m.Unlock()
							mu.Lock()
							all = append(all, d)
							mu.Unlock()
						}
						mu.Lock()
						lost += packets - got
						mu.Unlock()
					})
				}
				wg.Wait()
				report(b, all)
				late := 0
				for _, d := range all {
					if d > 2*o.delay+25*time.Millisecond {
						late++
					}
				}
				b.ReportMetric(100*float64(late)/float64(len(all)), "%late>25ms")
				b.ReportMetric(float64(lost), "lost")
			}
		})
	}
}

func BenchmarkThroughput(b *testing.B) {
	for name, o := range map[string]lineOptions{"loopback": {}, "40ms": {delay: 20 * time.Millisecond}} {
		relayed, direct := setUp(b, o)
		for _, to := range []struct{ name, address string }{{"direct", direct}, {"relay", relayed}} {
			for _, players := range []int{1, 8} {
				if to.name == "direct" && o.delay > 0 {
					continue // the line only stands before the relay
				}
				b.Run(name+"/"+to.name+"/players="+string(rune('0'+players)), func(b *testing.B) {
					const each = 16 << 20
					conns := make([]net.Conn, players)
					for i := range conns {
						c, err := net.Dial("tcp", to.address)
						if err != nil {
							b.Fatal(err)
						}
						defer c.Close()
						conns[i] = c
					}
					for b.Loop() {
						var wg sync.WaitGroup
						for _, c := range conns {
							wg.Go(func() {
								go c.Write(make([]byte, each/players))
								if n, err := io.CopyN(io.Discard, c, int64(each/players)); err != nil {
									b.Errorf("%d bytes, %v", n, err)
								}
							})
						}
						wg.Wait()
					}
					b.SetBytes(each) // of each direction
				})
			}
		}
	}
}
