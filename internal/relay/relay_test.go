package relay

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/platform/platformtest"
	"github.com/0xDxTz/gapura/internal/tunnel"
)

const linkPath = "/relay"

// rig is both sides of a relay, joined over a real HTTP server.
type rig struct {
	*testing.T
	exit  *Exit
	home  *Home
	srv   *httptest.Server
	conns chan *tunnel.Conn
	book  *Book
	ports map[string]int // offer -> port of the game
	mu    sync.Mutex
	came  []netip.Addr
	stop  context.CancelFunc
	ended chan struct{}
}

var firstPort atomic.Int32

func init() { firstPort.Store(23000) }

func newRig(t *testing.T, change func(*ExitOptions)) *rig {
	t.Helper()
	before := runtime.NumGoroutine()
	log := slog.New(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelDebug}))
	r := &rig{T: t, conns: make(chan *tunnel.Conn, 16), ports: map[string]int{}, book: NewBook(nil, nil), ended: make(chan struct{})}
	first := int(firstPort.Add(20)) - 20
	o := ExitOptions{Log: log, First: first, Last: first + 19, Limits: DefaultLimits, Book: r.book, Listen: netip.MustParseAddr("127.0.0.1")}
	if change != nil {
		change(&o)
	}
	r.exit = NewExit(o)
	ctx, cancel := context.WithCancel(context.Background())
	r.stop = cancel
	var serving sync.WaitGroup
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path != linkPath || q.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		c, err := tunnel.AcceptMany(w, q)
		if err != nil {
			return
		}
		serving.Add(1)
		defer serving.Done()
		r.conns <- c
		r.exit.Serve(ctx, "home", c, nil)
	}))
	r.home = NewHome(HomeOptions{Log: log, Arrived: func(_ string, from netip.Addr) { r.mu.Lock(); r.came = append(r.came, from); r.mu.Unlock() },
		Dial: func(ctx context.Context, offer, protocol string, from netip.AddrPort) (net.Conn, error) {
			r.mu.Lock()
			port := r.ports[offer]
			r.mu.Unlock()
			if port == 0 {
				return nil, ErrNotOffered
			}
			return DialGame(ctx, protocol, port, from.Addr())
		}})
	go func() {
		defer close(r.ended)
		tunnel.Run(ctx, tunnel.Options{Panel: r.srv.URL, Path: linkPath, Many: true, Token: "secret", Handler: r.home.Handler(), Log: log})
	}()
	t.Cleanup(func() {
		cancel()
		<-r.ended
		serving.Wait()
		r.srv.Close()
		http.DefaultClient.CloseIdleConnections()
		for i := 0; runtime.NumGoroutine() > before+2; i++ {
			if i > 100 {
				b := make([]byte, 1<<20)
				t.Errorf("goroutines were left behind:\n%s", b[:runtime.Stack(b, true)])
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	return r
}

func (r *rig) offer(server string, list ...Offer) {
	r.mu.Lock()
	for _, o := range list {
		r.ports[o.ID] = o.Port
	}
	r.mu.Unlock()
	r.home.Offer(server, list)
}

func (r *rig) eventually(what string, ok func() bool) {
	r.Helper()
	for range 400 {
		if ok() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	r.Fatalf("timed out: %s; status %+v", what, r.home.Status())
}

// public waits until an offer is open and returns its address.
func (r *rig) public(id string) string {
	r.Helper()
	r.eventually(id+" is open", func() bool { return r.home.Status().Ports[id].Port != 0 })
	return fmt.Sprint("127.0.0.1:", r.home.Status().Ports[id].Port)
}

// echo is a game that sends back what it gets, over TCP and UDP on one port,
// and remembers the addresses it saw.
type echo struct {
	port int
	mu   sync.Mutex
	seen []netip.Addr
}

func newEcho(t *testing.T) *echo {
	t.Helper()
	for range 20 {
		l, err := net.Listen("tcp", ":0")
		if err != nil {
			t.Fatal(err)
		}
		e := &echo{port: l.Addr().(*net.TCPAddr).Port}
		u, err := net.ListenPacket("udp", fmt.Sprint(":", e.port))
		if err != nil {
			l.Close()
			continue
		}
		t.Cleanup(func() { l.Close(); u.Close() })
		note := func(a net.Addr) {
			e.mu.Lock()
			defer e.mu.Unlock()
			if ip := addrOf(a).Addr(); !slices.Contains(e.seen, ip) {
				e.seen = append(e.seen, ip)
			}
		}
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				note(c.RemoteAddr())
				go func() { io.Copy(c, c); c.(*net.TCPConn).CloseWrite(); c.Close() }()
			}
		}()
		go func() {
			b := make([]byte, 65536)
			for {
				n, from, err := u.ReadFrom(b)
				if err != nil {
					return
				}
				note(from)
				u.WriteTo(b[:n], from)
			}
		}()
		return e
	}
	t.Fatal("no port is free for both protocols")
	return nil
}

func (e *echo) visitors() []netip.Addr {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.seen)
}

func dialFrom(t *testing.T, network, ip, to string) net.Conn {
	t.Helper()
	d := net.Dialer{Timeout: 5 * time.Second}
	if network == "tcp" {
		d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(ip)}
	} else {
		d.LocalAddr = &net.UDPAddr{IP: net.ParseIP(ip)}
	}
	c, err := d.Dial(network, to)
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(20 * time.Second))
	return c
}

// answers tells whether a line comes back.
func answers(network, to string) bool {
	c, err := net.DialTimeout(network, to, time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(time.Second))
	io.WriteString(c, "ping\n")
	s, _ := bufio.NewReader(c).ReadString('\n')
	return s == "ping\n"
}

func TestTCP(t *testing.T) {
	platformtest.Loopback(t, "127.0.1.1", "127.0.1.8")
	r, g := newRig(t, nil), newEcho(t)
	r.offer("a", Offer{ID: "a/game", Protocol: "tcp", Port: g.port})
	to := r.public("a/game")
	var wg sync.WaitGroup
	for i := range 8 { // several players, each with a lot to say, who hang up first and still get everything
		wg.Go(func() {
			c := dialFrom(t, "tcp", fmt.Sprint("127.0.1.", i+1), to)
			defer c.Close()
			data := make([]byte, 3<<20+i)
			rand.Read(data)
			go func() { c.Write(data); c.(*net.TCPConn).CloseWrite() }()
			back, err := io.ReadAll(c)
			if err != nil || sha256.Sum256(back) != sha256.Sum256(data) {
				t.Errorf("player %d got %d of %d bytes back, %v", i, len(back), len(data), err)
			}
		})
	}
	wg.Wait()
	seen := g.visitors()
	if runtime.GOOS == "darwin" { // no stand-in addresses there, docs/relay.md
		seen = nil
	} else if len(seen) != 8 {
		t.Errorf("the game tells %d of 8 players apart: %v", len(seen), seen)
	}
	for _, ip := range seen {
		if !ip.IsLoopback() || ip == netip.MustParseAddr("127.0.0.1") {
			t.Errorf("a player looks like %v", ip)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.came) != 8 || !slices.Contains(r.came, netip.MustParseAddr("127.0.1.3")) {
		t.Errorf("the home side heard of %v", r.came)
	}
}

func TestUDP(t *testing.T) {
	platformtest.Loopback(t, "127.0.2.1", "127.0.2.5")
	r, g := newRig(t, nil), newEcho(t)
	r.offer("a", Offer{ID: "a/game", Protocol: "both", Port: g.port})
	to := r.public("a/game")
	if !answers("tcp", to) {
		t.Error("the same port has no TCP")
	}
	var wg sync.WaitGroup
	for i := range 5 {
		wg.Go(func() {
			c := dialFrom(t, "udp", fmt.Sprint("127.0.2.", i+1), to)
			defer c.Close()
			buf := make([]byte, 65536)
			lost := 0
			// The kernel drops datagrams when a buffer is full, as every network does.
			exchange := func(d []byte) bool {
				for range 5 {
					c.Write(d)
					c.SetReadDeadline(time.Now().Add(time.Second))
					for {
						n, err := c.Read(buf)
						if err != nil {
							lost++
							break
						}
						if bytes.Equal(buf[:n], d) {
							return true
						}
					}
				}
				return false
			}
			sizes := []int{0, 1, 33, 1200, 1472, 9000, 65507}
			if runtime.GOOS == "darwin" {
				sizes = sizes[:6] // net.inet.udp.maxdgram is 9216 there
			}
			for _, size := range sizes {
				if !exchange(bytes.Repeat([]byte{byte(i + 1)}, size)) {
					t.Errorf("player %d: %d bytes never came back", i, size)
				}
			}
			for k := range 500 { // like a game: a little, often
				if !exchange([]byte(fmt.Sprintf("%d/%d", i, k))) {
					t.Errorf("player %d: packet %d never came back", i, k)
					return
				}
			}
			if lost > 5 {
				t.Errorf("player %d lost %d of 507", i, lost)
			}
		})
	}
	wg.Wait()
}

func TestOnlyWhatIsOffered(t *testing.T) {
	r, g, private := newRig(t, nil), newEcho(t), newEcho(t)
	r.offer("a", Offer{ID: "a/game", Protocol: "tcp", Port: g.port})
	r.public("a/game")
	c := <-r.conns
	// The public side is in the wrong hands and tries what it can.
	client := http.Client{Transport: c.Transport(), Timeout: 5 * time.Second}
	open := func(query string) int {
		req, _ := http.NewRequest("GET", "http://home"+openPath+"?"+query, nil)
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", upgrade)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	p := strconv.Itoa(private.port)
	for _, q := range []string{
		"offer=a/rcon&protocol=tcp&from=8.8.8.8:1", "offer=" + p + "&protocol=tcp&from=8.8.8.8:1", "offer=127.0.0.1:" + p + "&protocol=tcp&from=8.8.8.8:1",
		"offer=a/game&protocol=udp&from=8.8.8.8:1", "offer=a/game&protocol=unix&from=8.8.8.8:1", "offer=a/game&protocol=tcp&from=nobody",
		"offer=a/game&offer=" + p + "&protocol=tcp", "port=" + p + "&protocol=tcp&from=8.8.8.8:1", "",
	} {
		if code := open(q); code != 404 {
			t.Errorf("%s: %d", q, code)
		}
	}
	for _, path := range []string{"/v1/info", "/v1/servers/a/files", "/", "/relay/v1/", "/relay/v1/offers/../../../v1/info"} {
		res, err := client.Get("http://home" + path)
		if err != nil {
			t.Fatal(err)
		}
		if res.Body.Close(); res.StatusCode != 404 {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
	res, err := client.Do(func() *http.Request {
		b, _ := json.Marshal(Status{Host: "evil.example", Ports: map[string]Assigned{"b/other": {Port: 1}, "a/game": {Port: 99999}}})
		q, _ := http.NewRequest("PUT", "http://home"+statusPath, bytes.NewReader(b))
		return q
	}())
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if s := r.home.Status(); len(s.Ports) != 0 {
		t.Errorf("believed %+v", s)
	}
	if len(private.visitors()) != 0 {
		t.Error("another service of the machine was reached")
	}
}

func TestWithdrawAndReturn(t *testing.T) {
	r, g := newRig(t, nil), newEcho(t)
	o := Offer{ID: "a/game", Protocol: "both", Port: g.port}
	r.offer("a", o)
	to := r.public("a/game")
	playing := dialFrom(t, "tcp", "127.0.0.1", to)
	defer playing.Close()
	io.WriteString(playing, "x")
	io.ReadFull(playing, make([]byte, 1))
	r.offer("b", Offer{ID: "b/game", Protocol: "tcp", Port: g.port}) // no reason to disturb anybody
	r.public("b/game")
	io.WriteString(playing, "y")
	if _, err := io.ReadFull(playing, make([]byte, 1)); err != nil {
		t.Errorf("somebody was thrown out by another server: %v", err)
	}
	r.offer("a")
	if _, err := playing.Read(make([]byte, 1)); err == nil {
		t.Error("still connected to a server that was withdrawn")
	}
	r.eventually("the port is closed", func() bool { return !answers("tcp", to) && !answers("udp", to) })
	r.eventually("the home side knows", func() bool { return r.home.Status().Ports["a/game"].Port == 0 })
	r.offer("a", o)
	if again := r.public("a/game"); again != to {
		t.Errorf("friends know %s, now it is %s", to, again)
	}
	if !answers("udp", to) {
		t.Error("does not answer again")
	}
}

func TestReconnects(t *testing.T) {
	r, g := newRig(t, nil), newEcho(t)
	r.offer("a", Offer{ID: "a/game", Protocol: "tcp", Port: g.port})
	to := r.public("a/game")
	first := <-r.conns
	playing := dialFrom(t, "tcp", "127.0.0.1", to)
	defer playing.Close()
	first.Close()
	if _, err := playing.Read(make([]byte, 1)); err == nil {
		t.Error("a connection survived its link")
	}
	start := time.Now()
	r.eventually("players get through again", func() bool { return answers("tcp", to) })
	t.Logf("back after %v", time.Since(start).Round(time.Millisecond))
}

// The old link is still open for the public side when the home side calls again.
func TestTakesOver(t *testing.T) {
	r, g := newRig(t, nil), newEcho(t)
	r.offer("a", Offer{ID: "a/game", Protocol: "tcp", Port: g.port})
	to := r.public("a/game")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		tunnel.Run(ctx, tunnel.Options{Panel: r.srv.URL, Path: linkPath, Many: true, Token: "secret", Handler: r.home.Handler(), Log: slog.New(slog.DiscardHandler)})
	}()
	time.Sleep(300 * time.Millisecond)
	r.eventually("the port is open once", func() bool { return answers("tcp", to) })
	if n := len(r.exit.Links()); n != 1 {
		t.Errorf("%d links", n)
	}
	cancel()
	<-done
}

func TestRevokedWhileConnecting(t *testing.T) {
	r := newRig(t, nil)
	if err := r.exit.Serve(t.Context(), "x", tunnel.Local(http.NotFoundHandler()), func() bool { return len(r.exit.Links()) == 0 }); err == nil || !strings.Contains(err.Error(), "token") {
		t.Errorf("asked before Drop could find the link, or not at all: %v", err)
	}
}

func TestLimits(t *testing.T) {
	platformtest.Loopback(t, "127.0.3.1", "127.0.3.5")
	r, g := newRig(t, func(o *ExitOptions) { o.Limits = Limits{Ports: 2, Conns: 6, PerIP: 4, Mbit: 0} }), newEcho(t)
	r.offer("a", Offer{ID: "a/1", Protocol: "tcp", Port: g.port}, Offer{ID: "a/2", Protocol: "udp", Port: g.port}, Offer{ID: "a/3", Protocol: "tcp", Port: g.port})
	to := r.public("a/1")
	if e := r.home.Status().Ports["a/3"].Error; e != "limit" {
		t.Errorf("a third port: %q", e)
	}
	in := func(ip string) (net.Conn, bool) {
		d := net.Dialer{Timeout: 5 * time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(ip)}}
		c, err := d.Dial("tcp", to)
		if err != nil {
			return nil, false // turned away so fast that it never felt connected
		}
		c.SetDeadline(time.Now().Add(20 * time.Second))
		io.WriteString(c, "x")
		_, err = io.ReadFull(c, make([]byte, 1))
		return c, err == nil
	}
	var all []net.Conn
	enter := func(ip string, want bool) {
		t.Helper()
		c, ok := in(ip)
		if ok != want {
			t.Errorf("connection %d from %s: let in = %v", len(all)+1, ip, ok)
		}
		if ok {
			all = append(all, c)
		} else if c != nil {
			c.Close()
		}
	}
	for range 4 {
		enter("127.0.3.1", true)
	}
	enter("127.0.3.1", false) // more than one address may have
	enter("127.0.3.2", true)
	enter("127.0.3.3", true)
	enter("127.0.3.4", false) // more than the link may have
	for _, c := range all {
		c.Close()
	}
	r.eventually("room again", func() bool {
		c, ok := in("127.0.3.5")
		if c != nil {
			c.Close()
		}
		return ok
	})
}

func TestFloodFromOneAddress(t *testing.T) {
	var d door
	now := time.Now()
	from := netip.MustParseAddr("203.0.113.9")
	let := 0
	for range 1000 {
		if d.enter(from, 16, now) {
			let++
			d.leave(from)
		}
	}
	if let != newBurst {
		t.Errorf("%d connections in one moment", let)
	}
	if !d.enter(from, 16, now.Add(time.Second)) || !d.enter(netip.MustParseAddr("203.0.113.10"), 16, now) {
		t.Error("shut out for good, or together with others")
	}
	six := netip.MustParseAddr("2001:db8:1:2::1")
	for range 16 {
		if !d.enter(six, 16, now) {
			t.Error("refused early")
		}
		six = six.Next()
	}
	if d.enter(six, 16, now) {
		t.Error("a /64 counts as many")
	}
}

func TestBandwidth(t *testing.T) {
	r, g := newRig(t, func(o *ExitOptions) { o.Limits.Mbit = 40 }), newEcho(t) // 5 MB/s
	r.offer("a", Offer{ID: "a/game", Protocol: "both", Port: g.port})
	to := r.public("a/game")
	c := dialFrom(t, "tcp", "127.0.0.1", to)
	defer c.Close()
	const size = 5 << 20 // there and back again: 10 MB
	start := time.Now()
	go func() { c.Write(make([]byte, size)); c.(*net.TCPConn).CloseWrite() }()
	if n, err := io.Copy(io.Discard, c); n != size || err != nil {
		t.Fatal(n, err)
	}
	if d := time.Since(start); d < 1600*time.Millisecond || d > 5*time.Second {
		t.Errorf("10 MB took %v at 5 MB/s", d)
	}
}

// Whoever has a token can still not get more than the public side gives.
func TestHostileHome(t *testing.T) {
	r, g := newRig(t, func(o *ExitOptions) {
		o.Allow = func(link string, f Offer) bool { return link == "home" && f.ID != "a/forbidden" }
	}), newEcho(t)
	r.offer("a", Offer{ID: "a/forbidden", Protocol: "tcp", Port: g.port}, Offer{ID: "../../x y", Protocol: "tcp", Port: g.port}, Offer{ID: "a/icmp", Protocol: "icmp", Port: 1},
		Offer{ID: "a/zero", Protocol: "tcp"}, Offer{ID: "a/ssh", Protocol: "tcp", Port: 22}, Offer{ID: "a/ssh", Protocol: "udp", Port: 23}, Offer{ID: "a/follows", Protocol: "tcp", Port: 24, Base: "a/nobody"})
	r.public("a/ssh")
	s := r.home.Status()
	if s.Ports["a/forbidden"].Error != "denied" || len(s.Ports) != 3 {
		t.Errorf("%+v", s)
	}
	for id, a := range s.Ports {
		if a.Port != 0 && (a.Port < r.exit.o.First || a.Port > r.exit.o.Last) {
			t.Errorf("%s got port %d", id, a.Port)
		}
	}
	for name, h := range map[string]http.HandlerFunc{
		"endless line": func(w http.ResponseWriter, _ *http.Request) {
			io.Copy(w, io.LimitReader(repeat('a'), 64<<20))
		},
		"too many": func(w http.ResponseWriter, _ *http.Request) {
			var l offers
			for i := range maxOffers + 1 {
				l.Offers = append(l.Offers, Offer{ID: fmt.Sprint("x", i), Protocol: "tcp", Port: 1})
			}
			json.NewEncoder(w).Encode(l)
		},
		"nonsense": func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "[1,2\n") },
		"nothing":  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) },
	} {
		done := make(chan error, 1)
		go func() { done <- r.exit.Serve(t.Context(), "bad "+name, tunnel.Local(h), nil) }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s: no error", name)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s: still served", name)
		}
	}
}

// The answer to a player is read before anybody knows that it is short.
func TestEndlessAnswer(t *testing.T) {
	r := newRig(t, nil)
	took := make(chan int64, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+offersPath, func(w http.ResponseWriter, q *http.Request) {
		json.NewEncoder(w).Encode(offers{[]Offer{{ID: "a/game", Protocol: "tcp", Port: r.exit.o.First}}})
		http.NewResponseController(w).Flush()
		<-q.Context().Done()
	})
	mux.HandleFunc("PUT "+statusPath, func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET "+openPath, func(w http.ResponseWriter, _ *http.Request) {
		c, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nX: ")
		n, _ := io.Copy(c, io.LimitReader(repeat('a'), 64<<20))
		took <- n
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); r.exit.Serve(ctx, "bad", tunnel.Local(mux), nil) }()
	defer func() { cancel(); <-done }()
	r.eventually("a player", func() bool {
		c, err := net.Dial("tcp", fmt.Sprint("127.0.0.1:", r.exit.o.First))
		if err == nil {
			defer c.Close()
			c.SetDeadline(time.Now().Add(10 * time.Second))
			c.Read(make([]byte, 1))
		}
		return err == nil
	})
	if n := <-took; n > 1<<20 {
		t.Errorf("%d MB were taken in", n>>20)
	}
}

type repeat byte

func (r repeat) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(r)
	}
	return len(p), nil
}

// Valheim and others count from their first port, so the distances must stay.
func TestKeepsDistances(t *testing.T) {
	r := newRig(t, nil)
	first := r.exit.o.First
	busy, err := net.ListenPacket("udp", fmt.Sprint("127.0.0.1:", first+1))
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	r.offer("v", Offer{ID: "v/crossplay", Protocol: "udp", Port: 2458, Base: "v/game"}, Offer{ID: "v/game", Protocol: "udp", Port: 2456}, Offer{ID: "v/query", Protocol: "udp", Port: 2457, Base: "v/game"})
	r.public("v/crossplay")
	p := r.home.Status().Ports
	if game := p["v/game"].Port; game != first+2 || p["v/query"].Port != game+1 || p["v/crossplay"].Port != game+2 {
		t.Errorf("%+v, the range starts at %d", p, first)
	}
	// The usual number when it is free, and another one when somebody has it already.
	r.offer("m", Offer{ID: "m/game", Protocol: "tcp", Port: first + 9})
	r.offer("n", Offer{ID: "n/game", Protocol: "tcp", Port: first + 9})
	r.public("m/game")
	r.public("n/game")
	if p := r.home.Status().Ports; p["m/game"].Port != first+9 || p["n/game"].Port != first {
		t.Errorf("%+v", p)
	}
	// Full.
	for i := range 20 {
		r.offer(fmt.Sprint("z", i), Offer{ID: fmt.Sprint("z", i, "/game"), Protocol: "udp", Port: 9})
	}
	r.eventually("full", func() bool {
		return slices.ContainsFunc(slices.Collect(maps2(r.home.Status().Ports)), func(a Assigned) bool { return a.Error == "full" || a.Error == "limit" })
	})
}

// Friends of a home that is away must not land at somebody else's, just because
// that one kept asking for new ports.
func TestTakesNoPromisedPortFromOthers(t *testing.T) {
	r := newRig(t, func(o *ExitOptions) {
		list := []Entry{{"neighbour/x/game", o.First + 7}}
		for p := o.First; p <= o.Last; p++ {
			if p != o.First+7 {
				list = append(list, Entry{fmt.Sprint("home/old/", p), p})
			}
		}
		o.Book = NewBook(list, nil)
	})
	r.offer("a", Offer{ID: "a/game", Protocol: "tcp", Port: r.exit.o.First + 7})
	r.public("a/game")
	if p := r.home.Status().Ports["a/game"].Port; p == r.exit.o.First+7 {
		t.Error("it got the port of a neighbour although it had 19 of its own")
	}
}

func maps2(m map[string]Assigned) func(func(Assigned) bool) {
	return func(yield func(Assigned) bool) {
		for _, v := range m {
			if !yield(v) {
				return
			}
		}
	}
}

func TestGameThatDoesNotAnswer(t *testing.T) {
	r := newRig(t, nil)
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	r.offer("a", Offer{ID: "a/game", Protocol: "tcp", Port: port})
	to := r.public("a/game")
	start := time.Now()
	c, err := net.DialTimeout("tcp", to, 5*time.Second)
	if err != nil {
		if !errors.Is(err, platform.ErrReset) {
			t.Error(err)
		}
		return // turned away so fast that it never felt connected
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil || errors.Is(err, io.EOF) && time.Since(start) > 2*time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
}

func TestDisguise(t *testing.T) {
	seen := map[netip.Addr]string{}
	for i := range 2000 {
		a := netip.AddrFrom4([4]byte{byte(i >> 3), byte(i), 7, byte(i * 13)})
		d := Disguise(a)
		if d != Disguise(a) || !d.IsLoopback() || d.As4()[1] < 64 || d.As4()[1] > 127 || d.As4()[3] == 0 {
			t.Fatalf("%v became %v", a, d)
		}
		seen[d] = a.String()
	}
	if len(seen) < 1990 {
		t.Errorf("2000 players look like %d", len(seen))
	}
	a, b, c := netip.MustParseAddr("2001:db8:1:2::1"), netip.MustParseAddr("2001:db8:1:2:9::9"), netip.MustParseAddr("2001:db8:1:3::1")
	if Disguise(a) != Disguise(b) || Disguise(a) == Disguise(c) {
		t.Error("a household has one face, another household another one")
	}
	if Disguise(netip.MustParseAddr("::ffff:1.2.3.4")) != Disguise(netip.MustParseAddr("1.2.3.4")) {
		t.Error("the same address written differently")
	}
}

func TestQueueDropsTheOldest(t *testing.T) {
	q := newQueue()
	for i := range queueLength + 10 {
		q.put([]byte{byte(i)})
	}
	if d := <-q.ch; d[0] != 10 {
		t.Errorf("the first is %d", d[0])
	}
}

// Strangers choose the size of their datagrams, and a slow line lets them wait.
func TestQueueIsSmall(t *testing.T) {
	q := newQueue()
	for range queueLength {
		q.put(make([]byte, maxDatagram))
	}
	q.put([]byte("last"))
	held, last := 0, ""
	for len(q.ch) > 0 {
		d := q.take(<-q.ch)
		held, last = held+len(d), string(d)
	}
	if held > 200<<10 || last != "last" {
		t.Errorf("one player had %d KB waiting", held>>10)
	}
	q.put(make([]byte, maxDatagram)) // and it is empty again
	if len(q.ch) != 1 || q.bytes.Load() != maxDatagram {
		t.Errorf("%d datagrams, %d bytes", len(q.ch), q.bytes.Load())
	}
}

func FuzzReadDatagram(f *testing.F) {
	f.Add([]byte{0, 3, 'a', 'b', 'c', 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		r, buf := bytes.NewReader(b), make([]byte, 1000)
		for {
			d, err := readDatagram(r, buf)
			if err != nil {
				return
			}
			if len(d) > 1000 {
				t.Fatal("too long")
			}
		}
	})
}
