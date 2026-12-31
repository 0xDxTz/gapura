// Package portmap asks the home router to pass the ports of running games on to
// this machine, with NAT-PMP or UPnP IGD.
//
// Nothing is sent before Enable. Then it talks to one address only, the default
// gateway of this machine (UPnP also knocks on the multicast address that finds
// it), and treats every answer as if an attacker had written it: small limits,
// no redirects, no addresses but the gateway's, and no text of the router ever
// reaches a person.
package portmap

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/netguard"
)

// States of the router, and of the ports of one server.
const (
	Off       = "off"
	Searching = "searching"
	Open      = "open"       // of a server: the router says its ports are open. Of the router: it does what we ask
	None      = "none"       // no router answered
	Direct    = "direct"     // this machine has a public address itself, there is nothing to open
	CGNAT     = "cgnat"      // the provider shares one public address among many customers
	DoubleNAT = "double_nat" // another router, or the provider's, stands before this one
	Offline   = "offline"    // the router is there but not connected to the internet
	Refused   = "refused"
	Conflict  = "conflict" // the port already leads to another device
)

const (
	lease      = time.Hour
	renewEvery = 15 * time.Minute // also how long it takes to notice that the router was restarted
	lookEvery  = 30 * time.Second // for another network; reads the routing table, sends nothing
	firstRetry = 30 * time.Second
	stepLimit  = 45 * time.Second
	maxPorts   = 64 // on this machine; home routers have small tables
)

// Port is one external port that leads to the same port of this machine.
type Port struct {
	Protocol string `json:"protocol"` // tcp|udp
	Port     int    `json:"port"`
}

func (p Port) String() string { return fmt.Sprintf("%d/%s", p.Port, p.Protocol) }

// Status is what there is to say about the router, or about one server.
type Status struct {
	State    string
	External netip.Addr // the router's, as it says; valid also when it is not a public one
	Method   string     // nat-pmp|upnp
	Port     int        // which port is refused or in conflict
	Detail   string     // more about a problem, in our words; for the log and the curious
}

var (
	errConflict = errors.New("the port already leads to another device in the network")
	errNoAnswer = errors.New("no answer")
	errOffline  = errors.New("the router is not connected to the internet")
)

// gateway is a router that answered.
type gateway interface {
	method() string
	external(ctx context.Context) (netip.Addr, error)
	// open makes or renews a mapping. ours is false when somebody else made
	// the same one, which then is not ours to remove.
	open(ctx context.Context, p Port, lease time.Duration) (ours bool, err error)
	close(ctx context.Context, p Port) error
}

type Options struct {
	Log *slog.Logger
	// File remembers what was opened, so that a node that was killed can still
	// close it.
	File string
	// Changed is called without locks after a status changed.
	Changed func()
	// Tests put a router of their own here.
	Route    func() (Route, error)
	SSDP     netip.AddrPort // besides the gateway itself
	SSDPPort uint16
	PMPPort  uint16
}

// Manager keeps the router in line with what is wanted. All methods can be
// called at any time and return at once.
type Manager struct {
	o    Options
	kick chan struct{}

	mu      sync.Mutex
	enabled bool
	want    map[string][]Port // by server
	router  Status
	ports   map[Port]portState
	mem     memory

	// Only Run touches these.
	gw    gateway
	route Route
}

type portState struct{ state, detail string }

// memory is the file.
type memory struct {
	ID   string `json:"id"` // tells our mappings from those of other programs
	Made []Port `json:"made"`
}

func New(o Options) *Manager {
	if o.Route == nil {
		o.Route = DefaultRoute
	}
	if !o.SSDP.IsValid() {
		o.SSDP = netip.MustParseAddrPort("239.255.255.250:1900")
	}
	if o.SSDPPort == 0 {
		o.SSDPPort = 1900
	}
	if o.PMPPort == 0 {
		o.PMPPort = 5351
	}
	m := &Manager{o: o, kick: make(chan struct{}, 1), want: map[string][]Port{}, router: Status{State: Off}, ports: map[Port]portState{}}
	if b, err := os.ReadFile(o.File); err == nil {
		json.Unmarshal(b, &m.mem) //nolint:errcheck // a broken file is an empty one; leases end by themselves
	}
	if len(m.mem.ID) != 8 {
		b := make([]byte, 4)
		rand.Read(b) //nolint:errcheck // never fails
		m.mem.ID = hex.EncodeToString(b)
	}
	return m
}

// Enable is the owner's word. Off closes everything that is open.
func (m *Manager) Enable(on bool) {
	m.mu.Lock()
	changed := m.enabled != on
	m.enabled = on
	if changed && on {
		m.router = Status{State: Searching}
	}
	m.mu.Unlock()
	if changed {
		m.wake()
	}
}

// Set names the ports that a server needs right now; none closes them.
func (m *Manager) Set(server string, ports []Port) {
	m.mu.Lock()
	changed := !slices.Equal(m.want[server], ports)
	if len(ports) == 0 {
		delete(m.want, server)
	} else {
		m.want[server] = slices.Clone(ports)
	}
	m.mu.Unlock()
	if changed {
		m.wake()
	}
}

func (m *Manager) wake() {
	select {
	case m.kick <- struct{}{}:
	default:
	}
}

// Router tells what is known about the router.
func (m *Manager) Router() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.router
}

// Server tells how the ports of one server are doing. The worst one counts:
// a game with half of its ports open does not work.
func (m *Manager) Server(id string) Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.router
	if st.State != Open {
		return st
	}
	if len(m.want[id]) == 0 {
		return Status{State: Off}
	}
	for _, p := range m.want[id] {
		if ps := m.ports[p]; ps.state != Open {
			st.State, st.Port, st.Detail = ps.state, p.Port, ps.detail
			if st.State == "" {
				st.State = Searching
			}
			return st
		}
	}
	return st
}

// Run does the work until ctx ends. It leaves open what is open: games outlive
// the node, and what nobody renews the router forgets within the hour.
func (m *Manager) Run(ctx context.Context) {
	retry := firstRetry
	next := time.Now()
	look := time.NewTicker(lookEvery)
	defer look.Stop()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.kick:
			next = time.Now()
		case <-look.C:
			m.mu.Lock()
			on := m.enabled
			m.mu.Unlock()
			if r, err := m.o.Route(); on && err == nil && r != m.route { // another network, or another address in it
				m.gw = nil
				next = time.Now()
			}
		case <-timer.C:
		}
		if time.Now().Before(next) {
			continue
		}
		stepCtx, cancel := context.WithTimeout(ctx, stepLimit)
		ok := m.step(stepCtx)
		cancel()
		wait := renewEvery
		if ok {
			retry = firstRetry
		} else {
			wait, retry = retry, min(2*retry, renewEvery)
		}
		next = time.Now().Add(wait)
		timer.Reset(wait)
	}
}

// step brings everything in line once and reports whether all is well.
func (m *Manager) step(ctx context.Context) bool {
	m.mu.Lock()
	on := m.enabled
	want := map[Port]bool{}
	for _, id := range slices.Sorted(maps.Keys(m.want)) {
		for _, p := range m.want[id] {
			if on && len(want) < maxPorts {
				want[p] = true
			}
		}
	}
	made := slices.Clone(m.mem.Made)
	m.mu.Unlock()

	if !on && len(made) == 0 {
		m.gw = nil
		m.tell(Status{State: Off}, nil)
		return true
	}
	router := m.find(ctx)
	ports := map[Port]portState{}
	usable := router.State == Open
	if m.gw != nil {
		for _, p := range made {
			if usable && want[p] {
				continue
			}
			if err := m.gw.close(ctx, p); err != nil {
				m.o.Log.Warn("a port could not be closed on the router", "port", p, "err", err)
				if ctx.Err() == nil && !errors.Is(err, errNoAnswer) {
					m.forget(p) // it does not want to; asking for ever changes nothing
				}
				continue
			}
			m.o.Log.Info("port closed on the router", "port", p)
			m.forget(p)
		}
	}
	good := router.State != None && router.State != Offline
	if usable {
		for _, p := range sorted(want) {
			had := m.has(p)
			ours, err := m.gw.open(ctx, p, lease)
			switch {
			case err == nil:
				ports[p] = portState{state: Open}
				if ours && !had {
					m.remember(p)
					m.o.Log.Info("port opened on the router", "port", p, "external", router.External, "method", router.Method)
				}
			case errors.Is(err, errConflict):
				good = false
				ports[p] = portState{state: Conflict}
			default:
				good = false
				ports[p] = portState{Refused, err.Error()}
				m.o.Log.Warn("the router did not open a port", "port", p, "err", err)
			}
			if errors.Is(err, errNoAnswer) { // it is gone or another one now; look for it again
				m.gw = nil
				break
			}
		}
	}
	if !on {
		m.gw = nil
		router = Status{State: Off}
	}
	m.tell(router, ports)
	return good
}

// find makes sure that there is a gateway to talk to and asks for its address,
// which many providers change every day.
func (m *Manager) find(ctx context.Context) Status {
	r, err := m.o.Route()
	if err != nil {
		m.gw = nil
		return Status{State: None, Detail: err.Error()}
	}
	if r != m.route {
		m.route, m.gw = r, nil
	}
	if !netguard.IsPrivate(r.Local) {
		m.gw = nil
		return Status{State: Direct, External: r.Local}
	}
	if !netguard.IsPrivate(r.Gateway) {
		m.gw = nil
		return Status{State: None, Detail: "the gateway of this machine is not in the local network"}
	}
	var ext netip.Addr
	if m.gw != nil {
		if ext, err = m.gw.external(ctx); err != nil {
			m.gw = nil
		}
	}
	if m.gw == nil {
		m.gw, ext, err = m.discover(ctx, r)
	}
	if err != nil {
		m.o.Log.Info("no router that opens ports", "gateway", r.Gateway, "err", err)
		st := Status{State: None, Detail: err.Error()}
		if errors.Is(err, errOffline) {
			st.State = Offline
		}
		return st
	}
	st := Status{State: Open, External: ext, Method: m.gw.method()}
	if netguard.IsPrivate(ext) {
		st.State = DoubleNAT
		if cgnat.Contains(ext) {
			st.State = CGNAT
		}
	}
	return st
}

// cgnat is what providers use between themselves and their customers (RFC 6598).
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// discover prefers NAT-PMP: one datagram to the gateway instead of a search
// through the whole network, and binary answers instead of XML.
func (m *Manager) discover(ctx context.Context, r Route) (gateway, netip.Addr, error) {
	m.mu.Lock()
	id := m.mem.ID
	m.mu.Unlock()
	pmp := &natpmp{to: netip.AddrPortFrom(r.Gateway, m.o.PMPPort)}
	ext, err := pmp.external(ctx)
	if err == nil {
		return pmp, ext, nil
	}
	igd, ext, err2 := findIGD(ctx, r, m.o.SSDP, m.o.SSDPPort, "Gapura "+id)
	if err2 != nil {
		return nil, ext, fmt.Errorf("nat-pmp: %w; upnp: %w", err, err2)
	}
	return igd, ext, nil
}

func (m *Manager) tell(router Status, ports map[Port]portState) {
	m.mu.Lock()
	if m.enabled && router.State == Off { // turned on again meanwhile; the next step is due already
		m.mu.Unlock()
		return
	}
	changed := m.router != router || !maps.Equal(m.ports, ports)
	m.router, m.ports = router, ports
	m.mu.Unlock()
	if changed && m.o.Changed != nil {
		m.o.Changed()
	}
}

func (m *Manager) has(p Port) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Contains(m.mem.Made, p)
}

func (m *Manager) remember(p Port) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mem.Made = append(m.mem.Made, p)
	m.save()
}

func (m *Manager) forget(p Port) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mem.Made = slices.DeleteFunc(m.mem.Made, func(q Port) bool { return p == q })
	m.save()
}

// save is called with m.mu held.
func (m *Manager) save() {
	if m.o.File == "" {
		return
	}
	b, _ := json.Marshal(m.mem)
	tmp := filepath.Join(filepath.Dir(m.o.File), ".tmp-"+filepath.Base(m.o.File))
	if err := errors.Join(os.WriteFile(tmp, b, 0o600), os.Rename(tmp, m.o.File)); err != nil {
		m.o.Log.Warn("what was opened on the router is not saved", "err", err)
	}
}

func sorted(set map[Port]bool) []Port {
	return slices.SortedFunc(maps.Keys(set), func(a, b Port) int {
		if a.Port != b.Port {
			return a.Port - b.Port
		}
		return int(a.Protocol[0]) - int(b.Protocol[0])
	})
}
