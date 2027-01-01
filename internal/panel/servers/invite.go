package servers

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/netguard"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/template"
)

// This file answers "what do I send my friends?" The rule for all of it: never
// say that a server can be reached unless something from the internet reached it.

const (
	// Home connections change their address every day, so older proof is none.
	proofLasts   = 24 * time.Hour
	checkTimeout = 4 * time.Second
	checkEvery   = 10 * time.Second // for one server
	listTimeout  = 2 * time.Second

	publicIPVariable = "PUBLIC_IP" // of the template for Bedrock
)

// facts is everything the verdict depends on.
type facts struct {
	host      string // public host of the node, as an admin entered it or as it was detected
	port      int    // that players type
	openPorts bool   // the node may ask the router
	relay     bool   // the server wants to be reached through a relay
	relays    bool   // and there is one that it could use
	net       nodeapi.ServerNetwork
	check     check
	now       time.Time
	bedrock   *bedrock // for that game only
	custom    string   // address that somebody entered for this server, "" = none
}

// bedrock is what matters because this server names its own addresses to its
// players, see template.Template.Bedrock.
type bedrock struct {
	local   string // address of the machine in its network; "" = not known
	told    string // the public address in the settings of the server
	setting bool   // there is such a setting
	restart bool   // the running game does not have the saved settings yet
}

// check is how the panel's own try from outside ended.
type check struct {
	address string
	ok      bool
	at      time.Time
}

type verdict struct {
	host, way, reach, problem string
	port                      int
	steps                     []string
	proof                     *api.InviteProof
	publicIP                  string           // to enter in the settings
	home                      string           // address for the same network, when host is not about it
	relay                     *api.InviteRelay // that is open as well, when host is not about it
}

func (v verdict) address() string { return nodes.Address(v.host, strconv.Itoa(v.port)) }

// judge has no side effects and asks nobody.
func judge(f facts) verdict {
	v := judgeFound(f)
	if host, port, err := parsePublicAddress(f.custom); err == nil {
		if port == 0 {
			port = f.port
		}
		// Whoever enters what the panel found out by itself gets what it knows about that.
		if nodes.Address(host, strconv.Itoa(port)) != v.address() {
			return judgeCustom(f, host, port, v)
		}
	}
	return v
}

// judgeCustom is about an address that somebody typed. It may belong to a tunnel,
// which brings every player in from 127.0.0.1, so the node cannot tell them from
// its own queries, and the panel does not connect to what people type. So there
// is never a proof, and what was seen on other ways is none either.
func judgeCustom(f facts, host string, port int, found verdict) verdict {
	v := verdict{host: host, port: port, way: "custom", reach: "unverified", steps: []string{"custom_try", "custom_look"}}
	if found.way == "local" {
		v.home = found.address()
	}
	if f.relay { // it goes on publishing the server, and nobody should learn that by chance
		v.relay = &api.InviteRelay{Problem: judgeRelay(f).problem}
		if r := f.net.Relay; r.Host != "" && r.Port != 0 {
			v.relay.Address = nodes.Address(r.Host, strconv.Itoa(r.Port))
		}
	}
	switch {
	case f.bedrock != nil:
		v.problem = "custom_game"
		if port != f.port { // the game tells players its own number
			v.reach = "unlikely"
		}
	case localName(host):
		v.problem = "custom_private"
	}
	return v
}

// judgeFound is about what the panel finds out by itself.
func judgeFound(f facts) verdict {
	if f.relay {
		v := judgeRelay(f)
		if f.bedrock != nil {
			v.reach, v.problem, v.steps, v.proof = "unlikely", "relay_game", []string{"relay_leave"}, nil
		}
		return v
	}
	v := judgeDirect(f)
	if f.bedrock != nil {
		v = judgeBedrock(f, v)
	}
	if v.reach == "proven" || v.problem == "searching" || v.problem == "no_address" || v.problem == "offline" {
		return v
	}
	// A relay is second best to a port that is simply open, unless nothing can be opened.
	step, at := "relay_setup", len(v.steps)
	if f.relays {
		step, at = "relay", min(1, at)
	}
	switch {
	case v.reach == "unverified" && v.problem == "", strings.HasPrefix(v.problem, "public_ip"):
		return v
	case f.bedrock != nil:
		step, at = "rented", len(v.steps)
	case f.relays && (v.problem == "cgnat" || v.problem == "double_nat"):
		at = 0
	case v.problem == "closed":
		at = len(v.steps)
	}
	v.steps = slices.Insert(v.steps, at, step)
	if f.bedrock == nil && (v.problem == "cgnat" || v.problem == "double_nat") {
		// A tunnel costs nothing, but needs trust in a stranger: after what needs none.
		at = len(v.steps)
		if !f.relays {
			at-- // before a relay that somebody has to rent a machine for
		}
		v.steps = slices.Insert(v.steps, at, "custom")
	}
	return v
}

func judgeRelay(f facts) verdict {
	r := f.net.Relay
	v := verdict{host: r.Host, port: r.Port, way: "relay", reach: "unlikely"}
	if v.host == "" || v.port == 0 { // it never had one, so the best we know is where the machine is
		v.host, v.port = f.host, f.port
	}
	outside := r.OutsideAt
	if outside != nil && f.now.Sub(*outside) > proofLasts {
		outside = nil
	}
	switch {
	case r.State == "" || r.State == "connecting":
		v.reach, v.problem = "unverified", "relay_connecting"
	case r.State == "idle": // it does not run, and that is said anyway
		v.reach = "unverified"
	case r.State != "open":
		v.problem, v.steps = "relay_"+r.State, []string{"relay_look"}
	case localName(r.Host):
		v.problem, v.steps = "relay_lan", []string{"relay_look"}
	case outside != nil:
		v.reach, v.proof = "proven", &api.InviteProof{Kind: "joined", At: outside.UTC()}
		if r.Tried {
			v.proof.Kind = "checked"
		}
	case r.Closed:
		v.problem, v.steps = "relay_closed", []string{"relay_firewall"}
	default:
		v.reach, v.problem = "unverified", "relay_connecting"
	}
	return v
}

func judgeDirect(f facts) verdict {
	v := verdict{host: f.host, port: f.port, way: "direct", reach: "unverified"}
	router := f.net.Router
	_, err := netip.ParseAddr(f.host)
	literal := err == nil
	switch {
	case router.State == "open" && router.ExternalIP != "" && (literal || localName(f.host)):
		// A name was chosen by a person and may follow the address by itself. A
		// plain address was right once; the router knows today's.
		v.host, v.way = router.ExternalIP, "router"
	case router.State == "direct" && router.ExternalIP != "" && localName(f.host):
		v.host = router.ExternalIP
	case localName(f.host):
		v.way = "local"
	}
	joined := f.net.OutsideAt
	if joined != nil && f.now.Sub(*joined) > proofLasts {
		joined = nil
	}

	if v.way == "local" {
		v.reach = "unlikely"
		switch {
		case joined != nil:
			v.problem, v.steps = "no_address", []string{"host"}
		case !f.openPorts || router.State == "off" || router.State == "":
			v.problem, v.steps = "lan", []string{"open_ports", "forward", "host"}
			if f.openPorts { // it was just turned on, or the node is away
				v.steps = v.steps[1:]
			}
		case router.State == "searching" || router.State == "open" || router.State == "direct":
			v.reach, v.problem = "unverified", "searching"
		default:
			v.problem, v.steps = router.State, routerSteps(router.State)
		}
		return v
	}

	checked := f.check
	if checked.address != v.address() || f.now.Sub(checked.at) > proofLasts {
		checked = check{}
	}
	switch {
	case !checked.at.IsZero() && !checked.ok && (joined == nil || checked.at.After(*joined)):
		v.reach, v.problem, v.steps = "unlikely", "closed", []string{"firewall", "open_ports", "forward"}
		if f.openPorts {
			v.steps = []string{"firewall", "forward"}
		}
	case checked.ok && (joined == nil || checked.at.After(*joined)):
		v.reach, v.proof = "proven", &api.InviteProof{Kind: "checked", At: checked.at.UTC()}
	case joined != nil:
		v.reach, v.proof = "proven", &api.InviteProof{Kind: "joined", At: joined.UTC()}
	default:
		v.steps = []string{"friend", "firewall"}
		if v.way == "direct" {
			// Somebody may have opened the port by hand, so this is a hint, no verdict.
			if steps := routerSteps(router.State); steps != nil {
				v.problem, v.steps = router.State, append([]string{"friend"}, steps...)
			}
		}
	}
	return v
}

// judgeBedrock corrects what was found out about the port: behind a router,
// friends only get in when the server knows the public address.
func judgeBedrock(f facts, v verdict) verdict {
	local, err := netip.ParseAddr(f.bedrock.local)
	if v.way == "local" || err == nil && !netguard.IsPrivate(local) && v.way != "router" {
		return v // nobody elsewhere has an address yet, or the machine has a public one itself
	}
	if (err != nil && v.way != "router") || !f.bedrock.setting {
		if f.bedrock.told == "" && v.reach == "proven" { // the port is open, and more is not known
			v.reach, v.proof = "unverified", nil
		}
		return v
	}
	v.publicIP = publicIP(v.host, f.net.Router.ExternalIP)
	now, _ := netip.ParseAddr(v.publicIP)
	told, _ := netip.ParseAddr(f.bedrock.told)
	now, told = now.Unmap(), told.Unmap()
	problem := ""
	switch {
	case !told.IsValid() || netguard.IsPrivate(told):
		problem = "public_ip"
	case now.IsValid() && now.Is4() == told.Is4() && now != told:
		problem = "public_ip_changed"
	case f.bedrock.restart:
		// It may be another setting that waits for the restart, so nothing is claimed.
		v.reach, v.problem, v.proof, v.steps = "unverified", "public_ip_restart", nil, []string{"restart"}
		return v
	default:
		return v
	}
	if v.problem == "closed" { // first things first
		v.steps = append(v.steps, "public_ip")
		return v
	}
	v.reach, v.problem, v.proof = "unlikely", problem, nil
	v.steps = append([]string{"public_ip"}, v.steps...)
	return v
}

// publicIP is the first public IP address: that friends type, or that the
// router has when they type a name.
func publicIP(hosts ...string) string {
	for _, s := range hosts {
		if a, err := netip.ParseAddr(s); err == nil && !netguard.IsPrivate(a) {
			return a.Unmap().String()
		}
	}
	return ""
}

func routerSteps(state string) []string {
	switch state {
	case "none", "refused":
		return []string{"router", "forward"}
	case "conflict":
		return []string{"port", "forward"}
	case "double_nat":
		return []string{"forward", "provider"}
	case "cgnat":
		return []string{"provider"}
	case "offline":
		return []string{"online"}
	}
	return nil
}

// localName tells whether an address or a name only works at home.
func localName(host string) bool {
	if a, err := netip.ParseAddr(host); err == nil {
		return netguard.IsPrivate(a)
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if !strings.Contains(host, ".") {
		return true
	}
	return slices.ContainsFunc([]string{".local", ".lan", ".home", ".internal", ".home.arpa", ".localdomain"}, func(end string) bool { return strings.HasSuffix(host, end) })
}

// bedrockFacts is nil for other games.
func (s *Service) bedrockFacts(srv store.Server, t template.Template, restart bool) *bedrock {
	if !t.Bedrock() {
		return nil
	}
	home, _ := s.Nodes.Network(srv.NodeID)
	return &bedrock{local: home.LocalIP, told: strings.TrimSpace(srv.Variables[publicIPVariable]), restart: restart,
		setting: slices.ContainsFunc(t.Variables, func(v template.Variable) bool { return v.Key == publicIPVariable })}
}

// facts gathers what is known right now, but for what depends on the game: that
// changes the verdict, never the address.
func (s *Service) facts(srv store.Server) facts {
	f := facts{host: srv.PublicHost, openPorts: srv.NodeOpensPorts, relay: srv.Relay, relays: s.Nodes.RelayFor(srv), custom: srv.PublicAddress, now: time.Now()}
	if len(srv.Ports) > 0 {
		f.port = srv.Ports[0].Port
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.status[srv.ID]; st != nil && st.nodeID == srv.NodeID {
		f.net, f.check = st.network, st.check
	}
	return f
}

// address is what players type, as far as the panel knows.
func (s *Service) address(srv store.Server) string {
	if len(srv.Ports) == 0 {
		return ""
	}
	return judge(s.facts(srv)).address()
}

// RelayChanged implements nodes.Hooks.
func (s *Service) RelayChanged() {
	list, err := s.Store.ListServers(s.ctx, "", true)
	if err != nil {
		return
	}
	for _, srv := range list {
		s.hub.server(api.Frame{Type: "network", ServerID: srv.ID, Address: s.address(srv)})
	}
}

// networkChanged tells open pages about it. Called without locks.
func (s *Service) networkChanged(id string) {
	if srv, err := s.Store.GetServer(s.ctx, id, ""); err == nil {
		s.hub.server(api.Frame{Type: "network", ServerID: id, Address: s.address(srv)})
	}
}

var plainVersion = regexp.MustCompile(`^[0-9]+(\.[0-9A-Za-z_-]+)+$`)

// notYet tells why nobody should be invited to a server; see api.Invite.Wait.
func (s *Service) notYet(srv store.Server) string {
	state := s.state(srv)
	switch {
	case s.getsWorld(srv):
		return "world"
	case awaitsWorld(srv):
		return "world_lost"
	case srv.Suspended:
		return "suspended"
	case state == "installing" || state == "install_failed":
		return state
	}
	return ""
}

func (s *Service) invite(w http.ResponseWriter, c call) error {
	srv := c.srv
	tpl, err := srv.Template()
	if err != nil {
		return err
	}
	if len(srv.Ports) == 0 {
		return httpx.Conflict("This server has no port that players could connect to.")
	}
	if wait := s.notYet(srv); wait != "" {
		return httpx.OK(w, api.Invite{Wait: wait, Game: tpl.Game, Way: "local", Reach: "unlikely", Steps: []string{}, Ports: []api.ServerPort{}, NodeID: srv.NodeID, NodeName: srv.NodeName})
	}
	state, _, node := s.view(srv)
	f := s.facts(srv)
	f.bedrock = s.bedrockFacts(srv, tpl, state == "running" && node.RestartNeeded)
	v := judge(f)
	out := api.Invite{Address: v.address(), Relay: f.relay, RelayReady: f.relays && f.bedrock == nil, PublicIP: v.publicIP, Game: tpl.Game, Version: node.GameVersion, Way: v.way, Reach: v.reach, Proof: v.proof,
		Home: v.home, BesideRelay: v.relay, AllowList: s.allowList(c.Context(), srv, tpl), Problem: v.problem, Steps: v.steps, Ports: []api.ServerPort{}, NodeID: srv.NodeID, NodeName: srv.NodeName,
		Up: state == "running" || state == "sleeping", Checkable: s.checkable(srv, v)}
	if out.Steps == nil {
		out.Steps = []string{}
	}
	if out.Version == "" && plainVersion.MatchString(srv.Variables["VERSION"]) {
		out.Version = srv.Variables["VERSION"]
	}
	for _, p := range srv.Ports {
		if p.Protocol = tpl.PlayerProtocol(p.Name, p.Protocol); p.Protocol != "" {
			out.Ports = append(out.Ports, p)
		}
	}
	s.mu.Lock()
	if st := s.status[srv.ID]; st != nil {
		out.ProblemPort = st.network.Router.Port
	}
	s.mu.Unlock()
	if c.actor.Admin {
		net, _ := s.Nodes.Network(srv.NodeID)
		out.LocalIP = net.LocalIP
	}
	return httpx.OK(w, out)
}

// allowList asks the node what the server was last set to. Not knowing is
// no reason to hold the invitation back.
func (s *Service) allowList(ctx context.Context, srv store.Server, t template.Template) string {
	if t.AllowListKey() == "" {
		return ""
	}
	c, err := s.Nodes.Client(srv.NodeID, srv.NodeName)
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	var list nodeapi.AllowList
	if err := c.Do(ctx, "GET", nodePath(srv.ID)+"/allow-list", nil, &list); err != nil || list.State != "on" && list.State != "off" {
		return "" // older nodes do not know the question
	}
	return list.State
}

// ---------- the panel's own try ----------

// checkable: a try proves something only from outside. That is when the node
// calls from a public address that is not ours, and this address is what
// players use. A panel next to its node, or behind the same router, would only
// reach what is reachable at home anyway.
//
// It only ever connects to where the node calls from. An address of a server's
// own is typed by people who need not be admins, and would make the panel
// connect, or look up names, wherever they like: never tried.
func (s *Service) checkable(srv store.Server, v verdict) bool {
	_, ok := s.target(srv, v)
	return ok
}

func (s *Service) target(srv store.Server, v verdict) (netip.AddrPort, bool) {
	if len(srv.Ports) == 0 || srv.Ports[0].Protocol == "udp" || v.way == "local" || v.way == "relay" || v.way == "custom" {
		return netip.AddrPort{}, false
	}
	home, from := s.Nodes.Network(srv.NodeID)
	local, _ := netip.ParseAddr(home.LocalIP)
	if a, err := netip.ParseAddr(v.host); err == nil && a.Unmap() != from { // a relay, a VPN, or it calls over IPv6
		return netip.AddrPort{}, false
	}
	if !outside(from, local, routeTo(from)) {
		return netip.AddrPort{}, false
	}
	return netip.AddrPortFrom(from, uint16(srv.Ports[0].Port)), true
}

// outside tells whether a machine with the address own is somewhere else than
// a node with the address local that calls from the address from.
func outside(from, local, own netip.Addr) bool {
	if !from.IsValid() || !own.IsValid() || netguard.IsPrivate(from) || own == from {
		return false
	}
	if !netguard.IsPrivate(own) {
		return true
	}
	// In most clouds a machine only knows a private address. Two private
	// addresses that look alike may be neighbours, though.
	if !local.IsValid() || !local.Is4() || !own.Is4() {
		return false
	}
	a, b := local.As4(), own.As4()
	return a[0] != b[0] || a[1] != b[1]
}

// routeTo is the address this machine would use. Nothing is sent.
func routeTo(a netip.Addr) netip.Addr {
	if !a.IsValid() {
		return a
	}
	c, err := net.Dial("udp", netip.AddrPortFrom(a, 9).String())
	if err != nil {
		return netip.Addr{}
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
}

func (s *Service) checkInvite(w http.ResponseWriter, c call) error {
	if s.notYet(c.srv) != "" {
		return s.invite(w, c)
	}
	v := judge(s.facts(c.srv))
	to, ok := s.target(c.srv, v)
	if state, _, _ := s.view(c.srv); state != "running" && state != "sleeping" {
		return httpx.Conflict("The server does not run, so there is nothing to try.")
	}
	if v.way == "custom" {
		return httpx.Conflict("Somebody entered this address, and the panel never connects to addresses that people enter here.")
	}
	if !ok {
		return httpx.Conflict("The panel is not outside of the network of this node, so its own try would prove nothing.")
	}
	address := v.address()
	s.mu.Lock()
	st := s.status[c.srv.ID]
	recent := st == nil || time.Since(st.tried) < checkEvery
	if !recent {
		st.tried = time.Now()
	}
	s.mu.Unlock()
	if recent {
		return s.invite(w, c)
	}
	// The name that players type has to lead there too.
	ctx, cancel := context.WithTimeout(c.Context(), checkTimeout)
	defer cancel()
	if !leadsTo(ctx, v.host, to.Addr()) {
		return httpx.Conflict("%s does not lead to the address this node calls from, so the panel cannot tell.", v.host)
	}
	result := check{address: address, ok: knock(ctx, to), at: time.Now()}
	if c.Context().Err() != nil {
		return c.Context().Err()
	}
	slog.Info("tried to reach a server from outside", "server", c.srv.ID, "address", address, "ok", result.ok)
	s.mu.Lock()
	if st := s.status[c.srv.ID]; st != nil {
		st.check = result
	}
	s.mu.Unlock()
	return s.invite(w, c)
}

func leadsTo(ctx context.Context, host string, want netip.Addr) bool {
	if a, err := netip.ParseAddr(host); err == nil {
		return a.Unmap() == want
	}
	list, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	return err == nil && slices.ContainsFunc(list, func(a netip.Addr) bool { return a.Unmap() == want })
}

func knock(ctx context.Context, to netip.AddrPort) bool {
	d := net.Dialer{Control: netguard.Control}
	c, err := d.DialContext(ctx, "tcp", to.String())
	if err != nil {
		return false
	}
	c.Close()
	return true
}
