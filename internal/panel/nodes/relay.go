package nodes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/relay"
	"github.com/0xDxTz/gapura/internal/tunnel"
)

// The panel as a relay: nodes that cannot be reached call a second time, for
// players only. What may be published is decided here, from the database; what a
// node asks for is only compared with it.

const (
	relayPorts   = "relay_ports"
	maxRelaySpan = 1000 // ports; each has a listener when it is used
)

// relayService holds the running relay, if it is on.
type relayService struct {
	mu   sync.Mutex
	exit *relay.Exit
}

func (r *relayService) get() *relay.Exit {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.exit
}

func (r *relayService) drop(nodeID string) {
	if e := r.get(); e != nil {
		e.Drop(nodeID)
	}
}

// Relay returns the settings, complete also before anybody saved some.
func (s *Service) Relay(ctx context.Context) (api.Relay, error) {
	out := api.Relay{PortStart: 30000, PortEnd: 30099, Mbit: relay.DefaultLimits.Mbit}
	if u, err := url.Parse(s.publicURL); err == nil {
		out.Host = u.Hostname()
	}
	err := s.st.GetSetting(ctx, store.RelaySetting, &out)
	if errors.Is(err, store.ErrNotFound) {
		err = nil
	}
	return out, err
}

// StartRelay brings up what was saved. The panel calls it once.
func (s *Service) StartRelay(ctx context.Context) error {
	set, err := s.Relay(ctx)
	if err != nil {
		return err
	}
	return s.runRelay(ctx, set)
}

// runRelay replaces the running relay by one with these settings.
func (s *Service) runRelay(ctx context.Context, set api.Relay) error {
	var next *relay.Exit
	if set.Enabled {
		var ports []relay.Entry
		if err := s.st.GetSetting(ctx, relayPorts, &ports); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		limits := relay.DefaultLimits
		limits.Ports, limits.Mbit = set.PortEnd-set.PortStart+1, set.Mbit // each port is checked against the database
		next = relay.NewExit(relay.ExitOptions{Log: slog.Default(), Host: set.Host, First: set.PortStart, Last: set.PortEnd, Limits: limits, Allow: s.mayPublish,
			Book: relay.NewBook(ports, func(list []relay.Entry) {
				if err := s.st.SetSetting(s.ctx, relayPorts, list); err != nil {
					slog.Error("saving the ports of the relay failed", "err", err)
				}
			})})
	}
	s.relay.mu.Lock()
	old := s.relay.exit
	s.relay.exit = next
	s.relay.mu.Unlock()
	if old != nil {
		old.DropAll()
	}
	return nil
}

// mayPublish compares an offer with what an admin allowed. Offers are named
// "<server id>/<port name>".
func (s *Service) mayPublish(nodeID string, o relay.Offer) bool {
	id, name, _ := strings.Cut(o.ID, "/")
	srv, err := s.st.GetServer(s.ctx, id, "")
	if err != nil || srv.NodeID != nodeID || !srv.Relay || srv.Suspended || srv.NodeRelay != "" {
		return false
	}
	t, err := srv.Template()
	if err != nil {
		return false
	}
	for _, p := range srv.Ports {
		if p.Name == name {
			return p.Port == o.Port && o.Protocol != "" && t.PlayerProtocol(p.Name, p.Protocol) == o.Protocol
		}
	}
	return false
}

// RecheckRelay is called after servers or nodes changed.
func (s *Service) RecheckRelay() {
	if e := s.relay.get(); e != nil {
		e.Recheck()
	}
}

func (s *Service) acceptRelay(w http.ResponseWriter, r *http.Request) error {
	n, err := s.caller(r)
	if err != nil {
		return err
	}
	exit := s.relay.get()
	if exit == nil {
		return httpx.Forbidden("The relay of this panel is turned off.")
	}
	conn, err := tunnel.AcceptMany(w, r)
	if err != nil {
		return nil // AcceptMany has answered
	}
	exit.Serve(s.ctx, n.ID, conn, func() bool { //nolint:errcheck // it only says that the connection ended
		// The token may have been replaced, or the relay turned off, while it connected.
		now, err := s.st.GetNode(s.ctx, n.ID)
		return err == nil && now.TokenHash == n.TokenHash && s.relay.get() == exit
	})
	return nil
}

func (s *Service) getRelay(w http.ResponseWriter, r *http.Request, _ core.Actor) error {
	set, err := s.Relay(r.Context())
	if err != nil {
		return err
	}
	return httpx.OK(w, set)
}

func (s *Service) putRelay(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	var set api.Relay
	if err := httpx.Decode(r, &set); err != nil {
		return err
	}
	fields := map[string]string{}
	set.Host = strings.TrimSpace(set.Host)
	if !ValidHost(set.Host) {
		fields["host"] = "Enter the host name or IP address players connect to, without a port."
	}
	switch {
	case set.PortStart < 1024 || set.PortStart > 65535:
		fields["port_start"] = "A port for the relay is a number from 1024 to 65535."
	case set.PortEnd < set.PortStart || set.PortEnd > 65535:
		fields["port_end"] = "Must be between the first port and 65535."
	case set.PortEnd-set.PortStart >= maxRelaySpan:
		fields["port_end"] = fmt.Sprintf("Use at most %d ports.", maxRelaySpan)
	}
	if set.Mbit < 0 || set.Mbit > 100_000 {
		fields["mbit"] = "Must be 0 (no limit) or more."
	}
	// Games of the node on this machine would find their ports taken.
	if n, err := s.st.LocalNode(r.Context()); err == nil && len(fields) == 0 && set.Enabled {
		used, err := s.st.PortsOn(r.Context(), n.ID)
		if err != nil {
			return err
		}
		if set.PortStart <= n.PortEnd && n.PortStart <= set.PortEnd {
			fields["port_start"] = fmt.Sprintf("The node on this machine uses %d to %d for its own servers. Choose other ports.", n.PortStart, n.PortEnd)
		} else if i := slices.IndexFunc(used, func(p int) bool { return set.PortStart <= p && p <= set.PortEnd }); i >= 0 {
			fields["port_start"] = fmt.Sprintf("A server on this machine already uses %d. Choose other ports.", used[i])
		}
	}
	if len(fields) > 0 {
		return httpx.Invalid("Check the highlighted fields.", fields)
	}
	if err := s.st.SetSetting(r.Context(), store.RelaySetting, set); err != nil {
		return err
	}
	if err := s.runRelay(r.Context(), set); err != nil {
		return err
	}
	s.rec.Record(r.Context(), a, "relay.save", nil, map[string]any{"enabled": set.Enabled, "host": set.Host, "port_start": set.PortStart, "port_end": set.PortEnd})
	s.hooks.RelayChanged()
	if set.Enabled { // nodes that were refused before would only try again after a while
		s.mu.Lock()
		online := slices.Collect(maps.Keys(s.live))
		s.mu.Unlock()
		for _, id := range online {
			go func() {
				if err := s.configure(s.ctx, store.Node{Node: api.Node{ID: id}}); err != nil {
					slog.Warn("a node was not told about the relay", "node", id, "err", err)
				}
			}()
		}
	}
	return httpx.OK(w, set)
}

// RelayFor tells whether servers on a node have a relay to use.
func (s *Service) RelayFor(srv store.Server) bool {
	return srv.NodeRelay != "" || !srv.NodeLocal && s.relay.get() != nil
}
