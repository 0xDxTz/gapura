package node

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node/portmap"
	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

// networkEvery is how often the node looks where it stands and who is connected.
const networkEvery = 15 * time.Second

// loadSettings runs before anything else does. A node that never heard from
// its panel allows nothing.
func (n *Node) loadSettings() error {
	err := readJSON(n.path("settings.json"), &n.settings)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (n *Node) putSettings(w http.ResponseWriter, r *http.Request) error {
	var req nodeapi.NodeSettings
	if err := readBody(w, r, &req); err != nil {
		return err
	}
	if err := n.configure(req); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (n *Node) configure(set nodeapi.NodeSettings) error {
	n.mu.Lock()
	err := n.configureLocked(set)
	n.mu.Unlock()
	if err == nil {
		n.atPanel.hurry()
		n.atRelay.hurry()
		for _, s := range n.list() { // they may have to change over to another relay
			s.mu.Lock()
			s.expose()
			s.mu.Unlock()
		}
	}
	return err
}

func (n *Node) configureLocked(set nodeapi.NodeSettings) error {
	if set != n.settings {
		if err := n.useRelay(set.RelayCode); err != nil {
			return volume.Invalid("The relay code is not valid.")
		}
		if err := writeJSONFile(n.path("settings.json"), set); err != nil {
			return err
		}
		if set.OpenPorts != n.settings.OpenPorts {
			n.log.Info("opening ports on the router was changed by the panel", "allowed", set.OpenPorts)
		}
		n.settings = set
	}
	n.router.Enable(set.OpenPorts)
	return nil
}

// watchNetwork is one round of looking around; nothing is sent.
func (n *Node) watchNetwork() {
	ip := ownAddress()
	n.mu.Lock()
	moved := n.localIP != ip
	n.localIP = ip
	n.mu.Unlock()
	if moved {
		n.tellNetwork()
	}
	n.tryRelays()
	ports := map[int]*server{}
	for _, s := range n.list() {
		s.mu.Lock()
		if s.reachable() {
			for _, p := range s.playerPorts() {
				if p.Protocol != "udp" {
					ports[p.Port] = s
				}
			}
		}
		s.mu.Unlock()
	}
	if len(ports) == 0 {
		return
	}
	router := n.router.Router().External
	for port, peers := range connected(ports) {
		for _, peer := range peers {
			if n.private(peer) || peer == router || peer == ip { // from here, through the router and back
				continue
			}
			s := ports[port]
			s.mu.Lock()
			now := time.Now().UTC().Truncate(time.Second)
			s.outsideAt = &now
			s.tellNetwork()
			s.mu.Unlock()
			break
		}
	}
}

// ownAddress is the address this machine uses towards others. Connecting a UDP
// socket only looks up the route; the address is reserved for documentation.
func ownAddress() netip.Addr {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return netip.Addr{}
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
}

// tellNetwork publishes what changed for the node and each server.
func (n *Node) tellNetwork() {
	n.events.emit(nodeapi.Event{Type: "network", NodeNetwork: n.network()})
	for _, s := range n.list() {
		s.mu.Lock()
		if ext := n.router.Router().External; ext != s.external { // another address: what was seen says nothing about it
			if s.external.IsValid() {
				s.outsideAt = nil
			}
			s.external = ext
		}
		s.tellNetwork()
		s.mu.Unlock()
	}
}

func (n *Node) network() *api.NodeNetwork {
	n.mu.Lock()
	defer n.mu.Unlock()
	return &api.NodeNetwork{LocalIP: text(n.localIP), Router: portStatus(n.router.Router()), Relay: n.atRelay.state()}
}

func portStatus(st portmap.Status) api.PortStatus {
	return api.PortStatus{State: st.State, ExternalIP: text(st.External), Method: st.Method, Port: st.Port, Detail: st.Detail}
}

func text(a netip.Addr) string {
	if !a.IsValid() {
		return ""
	}
	return a.String()
}

// ---------- one server; every method here is called with s.mu held ----------

// reachable tells whether players may come: while the game runs, while it is
// about to come back after a crash, and while it sleeps and can be woken.
func (s *server) reachable() bool {
	op := s.saved.Op
	return !s.retired && (op != nil && op.Kind == shim.KindRun || s.saved.State == sleeping || s.saved.Retry)
}

// playerPorts leaves out what was changed since the game started: until it
// starts again, something else may be there, its rcon for example. And the panel
// is no game.
func (s *server) playerPorts() []api.ServerPort {
	var out []api.ServerPort
	op := s.saved.Op
	for _, p := range s.spec.Ports {
		if slices.Contains(s.n.reserved, p.Port) || op != nil && op.Ports != nil && !slices.Contains(op.Ports, p) {
			continue
		}
		if p.Protocol = s.spec.Template.PlayerProtocol(p.Name, p.Protocol); p.Protocol != "" {
			out = append(out, p)
		}
	}
	return out
}

// expose brings everything outside of this machine in line with the state.
func (s *server) expose() {
	var ports []portmap.Port
	if s.reachable() {
		for _, p := range s.playerPorts() {
			for _, protocol := range []string{"tcp", "udp"} {
				if p.Protocol == protocol || p.Protocol == "both" {
					ports = append(ports, portmap.Port{Protocol: protocol, Port: p.Port})
				}
			}
		}
	}
	s.n.router.Set(s.id, ports)
	s.offer()
	s.tellNetwork()
}

func (s *server) network() nodeapi.ServerNetwork {
	return nodeapi.ServerNetwork{Router: portStatus(s.n.router.Server(s.id)), OutsideAt: s.outsideAt, Relay: s.atRelay()}
}

// tellNetwork says so when something changed. The last sighting alone is news
// once a minute at most.
func (s *server) tellNetwork() {
	now := s.network()
	last := s.told
	if last != nil && last.Router == now.Router && sameMinute(last.OutsideAt, now.OutsideAt) && sameRelay(last.Relay, now.Relay) {
		return
	}
	s.told = &now
	if !s.retired {
		s.n.events.emit(nodeapi.Event{Type: "network", ServerID: s.id, Network: &now})
	}
}

func sameMinute(a, b *time.Time) bool {
	return a == b || a != nil && b != nil && b.Sub(*a) < time.Minute
}

// sawVersion remembers which version of the game answered.
func (s *server) sawVersion(v string) {
	if v == "" || v == s.saved.GameVersion {
		return
	}
	s.saved.GameVersion = v
	s.save()
	s.publish()
}
