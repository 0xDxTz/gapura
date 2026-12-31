package relay

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/tunnel"
)

const (
	openTime = 10 * time.Second // until the game at home has answered
	udpIdle  = 90 * time.Second // a flow that says nothing for this long is over

	maxAnswer = 8 << 10 // of the home, before the connection of a player begins
)

type ExitOptions struct {
	Log         *slog.Logger
	Host        string     // where players connect, "" = the name under which Home called
	Listen      netip.Addr // not valid = every address
	First, Last int        // public ports to give out
	Limits      Limits
	Book        *Book
	// Domain gives names to homes and servers, see names.go; "" = none. Label is
	// the part for a link, Java where players of all Java servers connect.
	Domain string
	Label  func(link string) string
	Java   net.Listener
	// Allow has the last word about every offer; nil allows what fits the limits.
	Allow func(link string, o Offer) bool
}

// Exit is the side that players connect to.
type Exit struct {
	o    ExitOptions
	door door

	mu    sync.Mutex
	links map[string]*link
	names map[string]*public // by host name, Java only
}

func NewExit(o ExitOptions) *Exit {
	return &Exit{o: o, links: map[string]*link{}, names: map[string]*public{}}
}

// Run serves the port that Java servers share, if there is one, until ctx ends.
func (e *Exit) Run(ctx context.Context) {
	if e.o.Java != nil {
		e.serveJava(ctx, e.o.Java)
	}
}

type link struct {
	e      *Exit
	name   string
	conn   *tunnel.Conn
	client http.Client
	rate   *bucket
	cancel context.CancelFunc
	done   chan struct{}
	again  chan struct{}
	log    *slog.Logger

	mu    sync.Mutex
	conns int
	bytes int64
	full  time.Time // when it was last said that it is full
}

// Serve publishes what the other end of conn offers until the connection ends.
// There is one link of a name at a time: a new one takes over, because the old
// one is usually a connection that broke without a word. valid tells whether the
// token is still good; it is asked once Drop can find the link, so that no
// revocation slips in between.
func (e *Exit) Serve(ctx context.Context, name string, conn *tunnel.Conn, valid func() bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer conn.Close()
	defer context.AfterFunc(ctx, conn.Close)()
	l := &link{e: e, name: name, conn: conn, client: http.Client{Transport: conn.Transport()}, rate: newBucket(e.o.Limits.Mbit), cancel: cancel,
		done: make(chan struct{}), again: make(chan struct{}, 1), log: e.o.Log.With("link", name)}
	defer close(l.done)
	for {
		e.mu.Lock()
		old := e.links[name]
		if old == nil {
			e.links[name] = l
			e.mu.Unlock()
			break
		}
		e.mu.Unlock()
		old.cancel()
		select {
		case <-old.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	start := time.Now()
	l.log.Info("relay link opened")
	defer func() {
		e.mu.Lock()
		delete(e.links, name)
		e.mu.Unlock()
		l.mu.Lock()
		defer l.mu.Unlock()
		l.log.Info("relay link closed", "seconds", int(time.Since(start).Seconds()), "bytes", l.bytes)
	}()
	if valid != nil && !valid() {
		return errors.New("its token is no longer valid")
	}
	return l.follow(ctx)
}

// Drop ends the link of that name, if there is one, for good reasons such as a
// token that was revoked.
func (e *Exit) Drop(name string) {
	e.mu.Lock()
	l := e.links[name]
	e.mu.Unlock()
	if l != nil {
		l.cancel()
	}
}

// Recheck asks Allow again about everything that is open.
func (e *Exit) Recheck() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, l := range e.links {
		select {
		case l.again <- struct{}{}:
		default:
		}
	}
}

// DropAll ends every link and waits until their ports are free.
func (e *Exit) DropAll() {
	e.mu.Lock()
	all := slices.Collect(maps.Values(e.links))
	e.mu.Unlock()
	for _, l := range all {
		l.cancel()
	}
	for _, l := range all {
		<-l.done
	}
}

// Links names those that are connected.
func (e *Exit) Links() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Sorted(maps.Keys(e.links))
}

// ---------- one link ----------

// public is an offer that players can reach.
type public struct {
	offer  Offer
	link   *link
	socks  *sockets
	host   string // its name, if it has one
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (l *link) follow(ctx context.Context) error {
	open := map[string]*public{}
	defer func() {
		for _, p := range open {
			l.withdraw(p)
		}
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://home"+offersPath, nil)
	if err != nil {
		return err
	}
	res, err := l.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the other side answered %s", res.Status)
	}
	lists, ended := make(chan []Offer), make(chan error, 1)
	go func() { ended <- readOffers(ctx, res.Body, lists) }()
	var list []Offer
	for {
		select {
		case list = <-lists:
		case <-l.again:
		case err := <-ended:
			return err
		}
		if err := l.tell(ctx, l.apply(ctx, open, list)); err != nil {
			return err // the reader ends with the connection
		}
	}
}

func readOffers(ctx context.Context, r io.Reader, out chan<- []Offer) error {
	lines := bufio.NewScanner(r)
	lines.Buffer(make([]byte, 0, 4<<10), maxList)
	for lines.Scan() {
		var list offers
		if err := json.Unmarshal(lines.Bytes(), &list); err != nil {
			return fmt.Errorf("offers: %w", err)
		}
		if len(list.Offers) > maxOffers {
			return errors.New("too many offers")
		}
		select {
		case out <- list.Offers:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return errors.Join(lines.Err(), errors.New("the link ended"))
}

func (l *link) tell(ctx context.Context, s Status) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, "http://home"+statusPath, bytes.NewReader(b))
	if err != nil {
		return err
	}
	res, err := l.client.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	return nil
}

// apply makes the public ports what the list says and tells what became of it.
func (l *link) apply(ctx context.Context, open map[string]*public, list []Offer) Status {
	status := Status{Host: l.e.o.Host, Ports: map[string]Assigned{}}
	if home := l.home(); home != "" {
		status.Host = home
	}
	wanted := map[string]Offer{}
	var order []Offer
	for _, o := range list {
		if _, twice := wanted[o.ID]; twice || !o.valid() {
			continue
		}
		switch {
		case l.e.o.Allow != nil && !l.e.o.Allow(l.name, o):
			l.log.Warn("an offer was refused", "offer", o.ID, "port", o.Port)
			status.Ports[o.ID] = Assigned{Error: "denied"}
		case len(wanted) >= l.e.o.Limits.Ports:
			status.Ports[o.ID] = Assigned{Error: "limit"}
		default:
			wanted[o.ID] = o
			order = append(order, o)
		}
	}
	for id, p := range open {
		if wanted[id] != p.offer {
			l.withdraw(p)
			delete(open, id)
		}
	}
	// Those that others keep their distance to come first.
	slices.SortStableFunc(order, func(a, b Offer) int { return btoi(a.Base != "") - btoi(b.Base != "") })
	for _, o := range order {
		if open[o.ID] != nil || status.Ports[o.ID].Error != "" {
			continue
		}
		if home := l.home(); home != "" && o.Java && o.Protocol == "tcp" && l.e.o.Java != nil {
			p := l.publish(ctx, o, &sockets{port: addrPort(l.e.o.Java)})
			p.host = l.e.takeName(p, home)
			open[o.ID] = p
			continue
		}
		var group []Offer
		if o.Base == "" {
			group = append(group, o)
			for _, f := range order {
				if f.Base == o.ID && open[f.ID] == nil {
					group = append(group, f)
				}
			}
		} else if base := open[o.Base]; base != nil { // came later than its base
			l.place(ctx, open, status, []Offer{o}, base.socks.port-base.offer.Port+o.Port)
			continue
		} else {
			group = []Offer{o}
		}
		l.place(ctx, open, status, group, 0)
	}
	for id, p := range open {
		status.Ports[id] = Assigned{Port: p.socks.port, Host: p.host}
	}
	return status
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// home is the name of the link under the domain.
func (l *link) home() string {
	if l.e.o.Domain == "" || l.e.o.Label == nil {
		return ""
	}
	label := l.e.o.Label(l.name)
	if label == "" {
		return ""
	}
	return label + "." + l.e.o.Domain
}

func (l *link) key(o Offer) string { return l.name + "/" + o.ID }

// place finds public ports for a group of offers that keep their distances. at
// is the only port that will do for the first of them, 0 = any.
func (l *link) place(ctx context.Context, open map[string]*public, status Status, group []Offer, at int) {
	first := group[0]
	try := func(port, promised int) bool {
		var got []*sockets
		for _, o := range group {
			p := port + o.Port - first.Port
			if p < l.e.o.First || p > l.e.o.Last || l.e.o.Book.promised(l.name, l.key(o), p) > promised {
				break
			}
			s, err := listen(l.e.o.Listen, p, o)
			if err != nil {
				break
			}
			got = append(got, s)
		}
		if len(got) < len(group) {
			for _, s := range got {
				s.close()
			}
			return false
		}
		for i, o := range group {
			open[o.ID] = l.publish(ctx, o, got[i])
			l.e.o.Book.set(l.key(o), got[i].port)
		}
		return true
	}
	ports := []int{at}
	if at == 0 {
		ports = []int{l.e.o.Book.port(l.key(first)), first.Port} // the one friends know, then the one the game is known for
		for p := l.e.o.First; p <= l.e.o.Last; p++ {
			ports = append(ports, p)
		}
	}
	// When all are promised, those not in use now go to whoever is here, but first
	// everybody gives up their own.
	for _, promised := range []int{toNobody, toUs, toOthers} {
		for _, p := range ports {
			if p != 0 && try(p, promised) {
				return
			}
		}
	}
	for _, o := range group {
		l.log.Warn("no public port is free for an offer", "offer", o.ID, "port", o.Port)
		status.Ports[o.ID] = Assigned{Error: "full"}
	}
}

func (l *link) publish(ctx context.Context, o Offer, s *sockets) *public {
	ctx, cancel := context.WithCancel(ctx)
	p := &public{offer: o, link: l, socks: s, ctx: ctx, cancel: cancel}
	context.AfterFunc(ctx, s.close)
	if s.tcp != nil {
		p.wg.Go(func() { l.acceptTCP(ctx, p) })
	}
	if s.udp != nil {
		p.wg.Go(func() { l.receiveUDP(ctx, p) })
	}
	l.log.Info("relay port opened", "public", s.port, "offer", o.ID, "protocol", o.Protocol)
	return p
}

func (l *link) withdraw(p *public) {
	if p.host != "" { // first, so that nobody new is counted
		l.e.dropName(p.host)
	}
	p.cancel()
	p.socks.close()
	p.wg.Wait()
	l.log.Info("relay port closed", "public", p.socks.port, "offer", p.offer.ID)
}

// admit counts a player in, or says why not. leave must be called once.
func (l *link) admit(from netip.Addr) (leave func(), ok bool) {
	limits := l.e.o.Limits
	l.mu.Lock()
	full := l.conns >= limits.Conns
	if !full {
		l.conns++
	} else if time.Since(l.full) > time.Minute {
		l.full = time.Now()
		l.log.Warn("the relay link is full", "connections", l.conns)
	}
	l.mu.Unlock()
	if full {
		return nil, false
	}
	if !l.e.door.enter(from, limits.PerIP, time.Now()) {
		l.mu.Lock()
		l.conns--
		l.mu.Unlock()
		l.log.Debug("too many connections from one address", "from", from)
		return nil, false
	}
	return func() {
		l.e.door.leave(from)
		l.mu.Lock()
		l.conns--
		l.mu.Unlock()
	}, true
}

func (l *link) count(n int64) {
	l.mu.Lock()
	l.bytes += n
	l.mu.Unlock()
}

// open asks for a connection to the game behind an offer.
func (l *link) open(ctx context.Context, o Offer, protocol string, from netip.AddrPort) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, openTime)
	defer cancel()
	stream, err := l.conn.Dial(ctx)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { kill(stream) })
	req := &http.Request{Method: http.MethodGet, URL: &url.URL{Scheme: "http", Host: "home", Path: openPath,
		RawQuery: url.Values{"offer": {o.ID}, "protocol": {protocol}, "from": {from.String()}}.Encode()},
		Header: http.Header{"Connection": {"Upgrade"}, "Upgrade": {upgrade}}}
	head := &io.LimitedReader{R: stream, N: maxAnswer} // or it could go on for ever, in our memory
	r := bufio.NewReaderSize(head, 4<<10)
	if err = req.Write(stream); err == nil {
		var res *http.Response
		if res, err = http.ReadResponse(r, req); err == nil && res.StatusCode != http.StatusSwitchingProtocols {
			err = fmt.Errorf("the other side answered %s", res.Status)
		}
	}
	if !stop() && err == nil {
		err = context.Cause(ctx)
	}
	if err != nil {
		kill(stream)
		return nil, err
	}
	head.N = math.MaxInt64
	return buffered{stream, r}, nil
}

func (l *link) acceptTCP(ctx context.Context, p *public) {
	for {
		c, err := p.socks.tcp.Accept()
		if ctx.Err() != nil {
			if err == nil {
				c.Close()
			}
			return
		}
		if err != nil { // too many open files, or one that died in the queue
			time.Sleep(100 * time.Millisecond)
			continue
		}
		p.wg.Go(func() { l.pass(p, c, addrOf(c.RemoteAddr()), nil) })
	}
}

// pass carries one TCP connection to the game and back. head was read from it
// already.
func (l *link) pass(p *public, c net.Conn, from netip.AddrPort, head []byte) {
	defer c.Close()
	leave, ok := l.admit(from.Addr())
	if !ok {
		reset(c)
		return
	}
	defer leave()
	stream, err := l.open(p.ctx, p.offer, "tcp", from)
	if err != nil {
		l.log.Debug("a player could not be passed on", "offer", p.offer.ID, "from", from, "err", err)
		reset(c)
		return
	}
	defer context.AfterFunc(p.ctx, func() { kill(stream); c.Close() })()
	start := time.Now()
	if len(head) > 0 {
		c = buffered{c, io.MultiReader(bytes.NewReader(head), c)}
	}
	out, in := splice(stream, c, l.rate)
	l.count(in + out)
	l.left(p, "tcp", from, start, in, out)
}

// reset refuses a connection without leaving a socket in TIME_WAIT.
func reset(c net.Conn) {
	if t, ok := c.(*net.TCPConn); ok {
		t.SetLinger(0) //nolint:errcheck
	}
	c.Close()
}

func (l *link) left(p *public, protocol string, from netip.AddrPort, start time.Time, in, out int64) {
	level := slog.LevelDebug
	if time.Since(start) > noteAfter {
		level = slog.LevelInfo
	}
	l.log.Log(context.Background(), level, "a player left", "offer", p.offer.ID, "public", p.socks.port, "protocol", protocol,
		"from", from.Addr(), "seconds", int(time.Since(start).Seconds()), "bytes_in", in, "bytes_out", out)
}

// ---------- UDP ----------

type flow struct {
	q    queue
	last time.Time // of the player; guarded by the receive loop's lock
}

func (l *link) receiveUDP(ctx context.Context, p *public) {
	var mu sync.Mutex
	flows := map[netip.AddrPort]*flow{}
	buf := make([]byte, maxDatagram)
	for {
		n, from, err := p.socks.udp.ReadFromUDPAddrPort(buf)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			time.Sleep(20 * time.Millisecond) // an ICMP answer to something we sent
			continue
		}
		if l.rate.drop(n) {
			continue
		}
		key := unmap(from)
		mu.Lock()
		f := flows[key]
		if f == nil {
			leave, ok := l.admit(key.Addr())
			if !ok {
				mu.Unlock()
				continue
			}
			f = &flow{q: newQueue()}
			flows[key] = f
			p.wg.Go(func() {
				defer leave()
				l.carry(ctx, p, f, from, &mu)
				mu.Lock()
				delete(flows, key)
				mu.Unlock()
			})
		}
		f.last = time.Now()
		mu.Unlock()
		f.q.put(append([]byte(nil), buf[:n]...))
	}
}

// carry is one player over UDP, until nothing came for a while.
func (l *link) carry(ctx context.Context, p *public, f *flow, from netip.AddrPort, mu *sync.Mutex) {
	stream, err := l.open(ctx, p.offer, "udp", unmap(from))
	if err != nil {
		l.log.Debug("a player could not be passed on", "offer", p.offer.ID, "from", from, "err", err)
		return
	}
	done := make(chan struct{})
	var once sync.Once
	end := func() { once.Do(func() { close(done); kill(stream) }) }
	defer context.AfterFunc(ctx, end)()
	start := time.Now()
	var in, out int64
	var wg sync.WaitGroup
	wg.Go(func() {
		if sendDatagrams(stream, f.q, done, func(n int) { in += int64(n) }) != nil {
			end()
		}
	})
	wg.Go(func() {
		defer end()
		r, buf := bufio.NewReaderSize(stream, 16<<10), make([]byte, maxDatagram)
		for {
			d, err := readDatagram(r, buf)
			if err != nil {
				return
			}
			if l.rate.drop(len(d)) {
				continue
			}
			out += int64(len(d))
			p.socks.udp.WriteToUDPAddrPort(d, from) //nolint:errcheck // lost datagrams are lost
		}
	})
	idle := time.NewTicker(udpIdle / 6)
	defer idle.Stop()
	for running := true; running; {
		select {
		case <-done:
			running = false
		case now := <-idle.C:
			mu.Lock()
			quiet := now.Sub(f.last) > udpIdle
			mu.Unlock()
			if quiet {
				end()
			}
		}
	}
	wg.Wait()
	l.count(in + out)
	l.left(p, "udp", from, start, in, out)
}
