package node

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/brand"
	"github.com/0xDxTz/gapura/internal/netguard"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/relay"
	"github.com/0xDxTz/gapura/internal/tunnel"
	"github.com/0xDxTz/gapura/internal/version"
)

// The relay gets a connection of its own, also when it is the panel's: a backup
// that moves over the same one would make every player wait behind it, and
// whoever holds the other end of it can ask for nothing but offered ports.

const (
	relayLinger = time.Minute // a link without offers stays this long, for restarts
	tryAgain    = time.Minute // after a try that did not arrive
	tryTime     = 8 * time.Second
)

// relayLink keeps the connection to one relay while something is offered.
type relayLink struct {
	home *relay.Home
	n    *Node

	mu     sync.Mutex
	call   *tunnel.Options // how to reach it; nil = there is none
	host   string          // of the address it was called under
	moved  chan struct{}   // closed when call changes
	linked bool
	err    error
}

func (n *Node) newRelayLink() *relayLink {
	return &relayLink{n: n, moved: make(chan struct{}), home: relay.NewHome(relay.HomeOptions{
		Log: n.log, Dial: n.dialFor, Changed: n.relayChanged, Arrived: n.arrived})}
}

// panelRelay turns the way to the panel into the way to its relay.
func panelRelay(o tunnel.Options) *tunnel.Options {
	o.Path, o.Many = relay.PanelPath, true
	return &o
}

// useRelay takes a code, or "" for none.
func (n *Node) useRelay(code string) error {
	var o *tunnel.Options
	if code != "" {
		c, err := relay.ParseCode(code)
		if err != nil {
			return err
		}
		o = &tunnel.Options{Panel: "https://" + c.Address(), Path: relay.PublicPath, Many: true, Token: c.Token, Pin: c.Pin, UserAgent: brand.Slug + "/" + version.Version}
	}
	l := n.atRelay
	l.mu.Lock()
	defer l.mu.Unlock()
	l.call = o
	close(l.moved)
	l.moved = make(chan struct{})
	return nil
}

// hurry tries at once what is waiting for its next try: somebody may just have
// turned the relay on.
func (l *relayLink) hurry() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil && !l.linked {
		close(l.moved)
		l.moved = make(chan struct{})
	}
}

func (l *relayLink) there() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.call != nil
}

// state sums up the link, for the page of the node.
func (l *relayLink) state() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.call == nil:
		return ""
	case l.linked:
		return "open"
	case l.err != nil:
		return refusal(l.err)
	}
	return "idle"
}

func refusal(err error) string {
	switch {
	case errors.Is(err, tunnel.ErrToken):
		return "token"
	case errors.Is(err, tunnel.ErrTurnedOff):
		return "disabled"
	case errors.Is(err, tunnel.ErrWrongKey):
		return "key"
	}
	return "down"
}

func (l *relayLink) run(ctx context.Context) {
	for ctx.Err() == nil {
		l.mu.Lock()
		call, moved := l.call, l.moved
		l.mu.Unlock()
		wanted, changed := l.home.Wanted()
		if call == nil || !wanted {
			select {
			case <-moved:
			case <-changed:
			case <-ctx.Done():
			}
			continue
		}
		l.keep(ctx, *call, moved)
	}
}

// keep holds the connection until it is no longer wanted or leads elsewhere.
func (l *relayLink) keep(ctx context.Context, o tunnel.Options, moved <-chan struct{}) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	o.Handler, o.Log = l.home.Handler(), l.n.log.With("for", "relay")
	o.State = func(err error) {
		l.mu.Lock()
		l.linked, l.err = err == nil, err
		if u, e := url.Parse(o.Panel); e == nil {
			l.host = u.Hostname()
		}
		l.mu.Unlock()
		l.n.relayChanged()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := tunnel.Run(ctx, o); err != nil {
			o.State(err)
			<-ctx.Done()
		}
	}()
	idle := time.NewTimer(relayLinger)
	defer idle.Stop()
	for {
		wanted, changed := l.home.Wanted()
		if wanted {
			idle.Reset(relayLinger)
		}
		select {
		case <-changed:
			continue
		case <-idle.C:
			if wanted {
				continue
			}
		case <-moved:
		case <-ctx.Done():
		}
		break
	}
	cancel()
	<-done
	l.mu.Lock()
	l.linked, l.err = false, nil
	l.mu.Unlock()
	l.home.Lost()
}

// relayChanged is called without locks.
func (n *Node) relayChanged() {
	n.spawn(func() {
		n.events.emit(nodeapi.Event{Type: "network", NodeNetwork: n.network()})
		for _, s := range n.list() {
			s.mu.Lock()
			s.tellNetwork()
			s.mu.Unlock()
		}
		n.tryRelays()
	})
}

// dialFor connects a player to the game behind an offer. The other side only
// named the offer; where it leads is decided here, from the server as it is now.
func (n *Node) dialFor(ctx context.Context, offer, protocol string, from netip.AddrPort) (net.Conn, error) {
	id, name, _ := strings.Cut(offer, "/")
	s, err := n.server(id)
	if err != nil {
		return nil, relay.ErrNotOffered
	}
	s.mu.Lock()
	port := 0
	if s.spec.Relay && s.reachable() {
		for _, p := range s.playerPorts() {
			if p.Name == name && (p.Protocol == protocol || p.Protocol == "both") {
				port = p.Port
			}
		}
	}
	if port == 0 {
		s.mu.Unlock()
		return nil, relay.ErrNotOffered
	}
	if s.saved.State == sleeping && s.sleeper != nil && protocol == "tcp" && port == s.sleeper.Config().Port {
		// Handed over directly, so that the listener sees who it really is.
		ours, theirs := net.Pipe()
		s.sleeper.Take(theirs, from.Addr())
		s.mu.Unlock()
		return ours, nil
	}
	s.mu.Unlock()
	return relay.DialGame(ctx, protocol, port, from.Addr())
}

// ---------- one server; called with s.mu held unless noted ----------

// relayed is what became of the offers of a server.
type relayed struct {
	outsideAt *time.Time
	tried     bool      // outsideAt is from our own try
	trying    time.Time // since when one runs
	address   string    // that the last try was about
	at        time.Time // when it ended
	ok        bool      // it arrived here again

	host string // the public address as last known, for while there is no link
	port int
}

func (s *server) link() *relayLink {
	if s.n.atRelay.there() {
		return s.n.atRelay
	}
	return s.n.atPanel
}

func (s *server) speaksJava(p api.ServerPort) bool {
	q := s.spec.Template.Query
	return q != nil && q.Type == "minecraft" && q.Port == p.Name && p.Protocol != "udp"
}

func (s *server) offer() {
	var list []relay.Offer
	if s.spec.Relay && s.reachable() {
		for _, p := range s.playerPorts() {
			o := relay.Offer{ID: s.id + "/" + p.Name, Protocol: p.Protocol, Port: p.Port, Name: s.spec.Name, Java: s.speaksJava(p)}
			if s.spec.Template.Follows(p.Name) {
				o.Base = s.id + "/" + s.spec.Ports[0].Name
			}
			list = append(list, o)
		}
	}
	for _, l := range []*relayLink{s.n.atPanel, s.n.atRelay} {
		if l == s.link() {
			l.home.Offer(s.id, list)
		} else {
			l.home.Offer(s.id, nil)
		}
	}
}

func (s *server) atRelay() nodeapi.RelayPort {
	if !s.spec.Relay {
		return nodeapi.RelayPort{}
	}
	l := s.link()
	status := l.home.Status()
	l.mu.Lock()
	there, linked, err, host := l.call != nil, l.linked, l.err, l.host
	l.mu.Unlock()
	if status.Host != "" && relay.ValidHost(status.Host) {
		host = status.Host
	}
	r := nodeapi.RelayPort{State: "connecting", Host: host, OutsideAt: s.relayed.outsideAt, Tried: s.relayed.tried}
	port := relay.Assigned{}
	if len(s.spec.Ports) > 0 {
		port = status.Ports[s.id+"/"+s.spec.Ports[0].Name]
	}
	if port.Host != "" && relay.ValidHost(port.Host) {
		r.Host = port.Host
	}
	if r.Port = port.Port; r.Port != 0 {
		s.relayed.host, s.relayed.port = r.Host, r.Port
	} else if s.relayed.port != 0 {
		r.Host, r.Port = s.relayed.host, s.relayed.port
	}
	switch {
	case !there:
		r = nodeapi.RelayPort{State: "missing"}
	case !s.reachable():
		r.State = "idle"
	case err != nil:
		r.State = refusal(err)
	case !linked:
	case port.Error != "":
		r.State = "full"
		if port.Error == "denied" {
			r.State = "disabled"
		}
	case port.Port != 0:
		r.State = "open"
		r.Closed = !s.relayed.ok && s.relayed.address == relayAddress(r)
	}
	return r
}

func relayAddress(r nodeapi.RelayPort) string {
	return net.JoinHostPort(r.Host, strconv.Itoa(r.Port))
}

func sameRelay(a, b nodeapi.RelayPort) bool {
	same := sameMinute(a.OutsideAt, b.OutsideAt)
	a.OutsideAt, b.OutsideAt = nil, nil
	return same && a == b
}

// ---------- does it work? ----------

// tryRelays connects to each public port as a player would, over the internet,
// and waits for that to arrive here again. A firewall in front of the relay is
// the usual reason why it does not, and nobody else would notice before friends do.
// The address comes from the relay, so it is only tried when it is on the internet.
func (n *Node) tryRelays() {
	for _, s := range n.list() {
		s.mu.Lock()
		r := s.atRelay()
		t := &s.relayed
		address := relayAddress(r)
		due := r.State == "open" && time.Since(t.trying) > tryTime && (t.address != address || !t.ok && time.Since(t.at) > tryAgain)
		var p api.ServerPort
		var hello []byte
		if due {
			if t.trying = time.Now(); t.address != address {
				t.outsideAt = nil // it was about another address
			}
			if p = s.spec.Ports[0]; s.speaksJava(p) { // a relay with names wants to hear one first
				hello = relay.JavaHello(r.Host, r.Port)
			}
		}
		s.mu.Unlock()
		if due {
			n.spawn(func() { n.tryRelay(s, address, p.Protocol, hello) })
		}
	}
}

func (n *Node) tryRelay(s *server, address, protocol string, hello []byte) {
	ctx, cancel := context.WithTimeout(n.ctx, tryTime)
	defer cancel()
	if protocol == "both" {
		protocol = "tcp"
	}
	start := time.Now()
	d := net.Dialer{Control: func(_, to string, _ syscall.RawConn) error { // after names were looked up
		if ap, err := netip.ParseAddrPort(to); err != nil || n.private(ap.Addr()) {
			return netguard.ErrPrivate
		}
		return nil
	}}
	arrived := false
	c, err := d.DialContext(ctx, protocol, address)
	if err == nil {
		c.Write(hello) //nolint:errcheck // usually nothing, which over UDP is an empty datagram
		for !arrived && pause(ctx, 100*time.Millisecond) {
			s.mu.Lock()
			arrived = s.relayed.at.After(start) && s.relayed.ok
			s.mu.Unlock()
		}
		c.Close()
	}
	if n.ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.relayed.trying, s.relayed.address = time.Time{}, address
	switch {
	case errors.Is(err, netguard.ErrPrivate): // not tried, so nothing is wrong with it either
		s.relayed.ok, s.relayed.at = true, time.Now()
	case !arrived:
		s.relayed.ok, s.relayed.at = false, time.Now()
		n.log.Warn("the public port of a server at the relay does not answer; a firewall may be in the way", "server", s.id, "address", address)
	}
	s.tellNetwork()
}

// arrived is called for every player who comes through a relay.
func (n *Node) arrived(offer string, from netip.Addr) {
	id, _, _ := strings.Cut(offer, "/")
	s, err := n.server(id)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t := &s.relayed
	ours := !t.trying.IsZero()
	if ours {
		t.at, t.ok = time.Now(), true
	}
	if !n.private(from) {
		now := time.Now().UTC().Truncate(time.Second)
		t.outsideAt, t.tried = &now, ours
	}
	s.tellNetwork()
}
