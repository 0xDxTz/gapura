// Package nodes keeps track of the machines that run servers: which ones
// exist, which are connected right now, and what they report.
package nodes

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/tunnel"
	"github.com/0xDxTz/gapura/internal/version"
)

const (
	infoTimeout  = 30 * time.Second
	syncTimeout  = 2 * time.Minute
	saveSeen     = time.Minute
	maxEventLine = 4 << 20
)

// Hooks is implemented by internal/panel/servers.
type Hooks interface {
	// Specs lists every server that belongs on the node, as saved now.
	Specs(ctx context.Context, nodeID string) ([]nodeapi.ServerSpec, error)
	// CleanUp removes servers that were deleted while the node was away. It
	// gets the ids that the node has and Specs did not name, and returns those
	// that nobody deleted.
	CleanUp(ctx context.Context, nodeID string, c *Client, unknown []string) []string
	// Online is called after the node accepted the specs.
	Online(nodeID string, statuses []nodeapi.ServerStatus)
	Event(nodeID string, e nodeapi.Event)
	Offline(nodeID string)
	// Announce sends a frame to every connected admin.
	Announce(f api.Frame)
	// RelayChanged is called when the relay of the panel has other settings.
	RelayChanged()
}

type Service struct {
	ctx       context.Context // ends when the panel stops
	st        *store.Store
	rec       core.Recorder
	seal      core.Sealer
	publicURL string
	hooks     Hooks
	relay     relayService

	mu    sync.Mutex
	live  map[string]*live
	paces map[string]*core.Pace  // per node: how often it may come and go in the activity log
	locks map[string]*sync.Mutex // per node: orders pushes of settings against a full sync
}

type live struct {
	conn    *tunnel.Conn
	client  *Client
	ready   bool // synced; only now does the rest of the panel see the node
	info    *api.NodeInfo
	stats   *api.NodeStats
	network *api.NodeNetwork
	from    netip.Addr // where the connection comes from; not valid for the local node
	unknown []string
}

// New returns a service whose connections last until ctx ends. Attach must be
// called before the first node connects.
func New(ctx context.Context, st *store.Store, seal core.Sealer, rec core.Recorder, publicURL string) *Service {
	return &Service{ctx: ctx, st: st, seal: seal, rec: rec, publicURL: strings.TrimRight(publicURL, "/"),
		live: map[string]*live{}, locks: map[string]*sync.Mutex{}, paces: map[string]*core.Pace{}}
}

func (s *Service) Attach(h Hooks) { s.hooks = h }

// Client returns the connection to a node, or a node_offline error.
func (s *Service) Client(nodeID, name string) (*Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l := s.live[nodeID]; l != nil && l.ready {
		return l.client, nil
	}
	return nil, httpx.NodeOffline(name)
}

func (s *Service) Online(nodeID string) bool {
	_, err := s.Client(nodeID, "")
	return err == nil
}

// Push runs fn with the node's client while no full sync is under way. fn must
// read what it sends from the database, so that whatever is sent last is also
// the newest. A node that stops answering is disconnected: when it comes back,
// the sync brings it up to date.
func (s *Service) Push(ctx context.Context, nodeID, name string, timeout time.Duration, fn func(context.Context, *Client) error) error {
	lock := s.lock(nodeID)
	lock.Lock()
	defer lock.Unlock()
	s.mu.Lock()
	l := s.live[nodeID]
	ready := l != nil && l.ready
	s.mu.Unlock()
	if !ready {
		return httpx.NodeOffline(name)
	}
	// The change is already saved, so it must arrive even if the browser is gone.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	err := fn(ctx, l.client)
	if IsOffline(err) {
		l.conn.Close()
	}
	return err
}

// IsOffline reports whether err means that the node could not be reached.
func IsOffline(err error) bool {
	var e *httpx.Error
	return errors.As(err, &e) && e.Body.Code == "node_offline"
}

func (s *Service) lock(nodeID string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locks[nodeID] == nil {
		s.locks[nodeID] = &sync.Mutex{}
	}
	return s.locks[nodeID]
}

// RunLocal keeps the node inside this process attached until ctx ends.
func (s *Service) RunLocal(ctx context.Context, nodeID string, h http.Handler) {
	for ctx.Err() == nil {
		n, err := s.st.GetNode(ctx, nodeID)
		if err == nil {
			err = s.follow(n, tunnel.Local(h), netip.Addr{})
		}
		if ctx.Err() == nil {
			slog.Error("local node stopped answering", "err", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}

// follow brings a freshly connected node up to date and listens to it until
// the connection ends. from is where a remote one calls from.
func (s *Service) follow(n store.Node, conn *tunnel.Conn, from netip.Addr) error {
	defer conn.Close()
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	defer context.AfterFunc(ctx, conn.Close)()

	l := &live{conn: conn, client: newClient(n.Name, conn), from: from}
	s.mu.Lock()
	old := s.live[n.ID]
	replaced := old != nil && old.ready
	s.live[n.ID] = l
	s.mu.Unlock()
	if old != nil {
		old.conn.Close()
	}
	defer func() {
		s.mu.Lock()
		current := s.live[n.ID] == l
		if current {
			delete(s.live, n.ID)
		}
		s.mu.Unlock()
		if !current || s.ctx.Err() != nil || (!l.ready && !replaced) {
			return // a newer connection took over, or nobody ever saw this one
		}
		s.hooks.Offline(n.ID)
		s.announce(n.ID, false, nil)
		if err := s.st.SeenNode(s.ctx, n.ID, time.Now(), nil); err != nil {
			slog.Error("saving node state failed", "node", n.Name, "err", err)
		}
		s.record(n, "node.offline")
		slog.Warn("node disconnected", "node", n.Name)
	}()

	if err := s.greet(ctx, n, l); err != nil {
		slog.Error("node connected but could not be synced", "node", n.Name, "err", err)
		return err
	}
	if !replaced {
		s.record(n, "node.online")
		slog.Info("node connected", "node", n.Name, "version", l.info.Version, "isolation", l.info.Isolation)
	}
	return s.listen(ctx, n, l)
}

func (s *Service) greet(ctx context.Context, n store.Node, l *live) error {
	infoCtx, cancel := context.WithTimeout(ctx, infoTimeout)
	defer cancel()
	var info nodeapi.Info
	if err := l.client.Do(infoCtx, "GET", "/v1/info", nil, &info); err != nil {
		return fmt.Errorf("info: %w", err)
	}

	// The token may have been replaced, or the node deleted, while it connected.
	if now, err := s.st.GetNode(ctx, n.ID); err != nil || now.TokenHash != n.TokenHash {
		return errors.Join(errors.New("the token is no longer valid"), err)
	}

	lock := s.lock(n.ID)
	lock.Lock()
	defer lock.Unlock()
	specs, err := s.hooks.Specs(ctx, n.ID)
	if err != nil {
		return err
	}
	now, err := s.st.GetNode(ctx, n.ID) // again, now that nobody can push settings in between
	if err != nil {
		return err
	}
	settings := s.settingsOf(now)
	syncCtx, cancel := context.WithTimeout(ctx, syncTimeout)
	defer cancel()
	var res nodeapi.SyncResponse
	if err := l.client.Do(syncCtx, "POST", "/v1/sync", nodeapi.SyncRequest{Servers: specs, Settings: &settings}, &res); err != nil {
		return fmt.Errorf("sync: %w", err)
	}
	// A node can only speak for its own servers.
	res.Servers = slices.DeleteFunc(res.Servers, func(st nodeapi.ServerStatus) bool {
		return !slices.ContainsFunc(specs, func(sp nodeapi.ServerSpec) bool { return sp.ID == st.ID })
	})
	unknown := s.hooks.CleanUp(ctx, n.ID, l.client, res.Unknown)
	if err := s.st.SeenNode(ctx, n.ID, time.Now(), &info.Info); err != nil {
		return err
	}
	s.mu.Lock()
	l.info, l.stats, l.unknown, l.ready = &info.Info, &info.Stats, cutAll(unknown, maxWord), true
	s.mu.Unlock()
	s.hooks.Online(n.ID, res.Servers)
	s.announce(n.ID, true, &info.Stats)
	return nil
}

func (s *Service) listen(ctx context.Context, n store.Node, l *live) error {
	req, err := http.NewRequestWithContext(ctx, "GET", "http://node/v1/events", nil)
	if err != nil {
		return err
	}
	res, err := l.client.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return l.client.failure(res)
	}
	seen := time.Now()
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(make([]byte, 0, 16<<10), maxEventLine)
	for lines.Scan() {
		var e nodeapi.Event
		if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
			return fmt.Errorf("event: %w", err)
		}
		tidy(&e)
		if e.NodeNetwork != nil {
			s.mu.Lock()
			l.network = e.NodeNetwork
			s.mu.Unlock()
			online := true
			s.hooks.Announce(api.Frame{Type: "node", NodeID: n.ID, Online: &online, Network: e.NodeNetwork})
		} else if e.NodeStats != nil {
			s.mu.Lock()
			l.stats = e.NodeStats
			s.mu.Unlock()
			s.announce(n.ID, true, e.NodeStats)
		} else {
			s.hooks.Event(n.ID, e)
		}
		if time.Since(seen) > saveSeen {
			seen = time.Now()
			if err := s.st.SeenNode(ctx, n.ID, seen, nil); err != nil {
				slog.Error("saving node state failed", "node", n.Name, "err", err)
			}
		}
	}
	if err := lines.Err(); err != nil {
		return err
	}
	return errors.New("event stream ended")
}

func (s *Service) announce(nodeID string, online bool, stats *api.NodeStats) {
	s.hooks.Announce(api.Frame{Type: "node", NodeID: nodeID, Online: &online, NodeStats: stats})
}

// record skips the local node: it comes and goes with the panel itself.
func (s *Service) record(n store.Node, event string) {
	if n.Local {
		return
	}
	s.mu.Lock()
	if s.paces[n.ID] == nil {
		s.paces[n.ID] = &core.Pace{}
	}
	ok := s.paces[n.ID].Allow(20, time.Minute)
	s.mu.Unlock()
	if ok {
		s.rec.Record(s.ctx, core.Actor{Name: "system"}, event, nil, map[string]any{"node_id": n.ID, "name": n.Name})
	}
}

// View adds the live part to a stored node.
func (s *Service) View(n store.Node) api.Node {
	out := n.Node
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.live[n.ID]
	if l == nil || !l.ready {
		return out
	}
	now := time.Now().UTC()
	info := *l.info
	info.Warnings = slices.Clone(info.Warnings)
	if info.Warnings == nil {
		info.Warnings = []string{}
	}
	if info.Version != version.Version {
		info.Warnings = append(info.Warnings, fmt.Sprintf("This node runs version %s and the panel %s. Update the older one.", info.Version, version.Version))
	}
	if len(l.unknown) > 0 {
		info.Warnings = append(info.Warnings, "The panel does not know these servers, which are still on the node's disk and may be running: "+strings.Join(l.unknown, ", ")+".")
	}
	out.Online, out.LastSeenAt, out.Info, out.Stats, out.Network = true, &now, &info, l.stats, l.network
	out.System = store.SystemOf(out.Info)
	return out
}

// Network tells where a connected node stands: what it says itself, and the
// address it calls from as the panel sees it.
func (s *Service) Network(nodeID string) (net api.NodeNetwork, from netip.Addr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.live[nodeID]
	if l == nil || !l.ready {
		return net, from
	}
	if l.network != nil {
		net = *l.network
	}
	return net, l.from
}

func (s *Service) settingsOf(n store.Node) nodeapi.NodeSettings {
	out := nodeapi.NodeSettings{OpenPorts: n.OpenPorts}
	if n.RelayCode != "" {
		var err error
		if out.RelayCode, err = s.seal.Open(n.RelayCode); err != nil {
			slog.Error("the relay code of a node cannot be read; enter it again", "node", n.Name, "err", err)
		}
	}
	return out
}

func (s *Service) List(ctx context.Context) ([]api.Node, error) {
	list, err := s.st.ListNodes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]api.Node, len(list))
	for i, n := range list {
		out[i] = s.View(n)
	}
	return out, nil
}

// Candidate describes a node for placement; memory defaults to what the
// machine has.
func Candidate(n api.Node) store.Candidate {
	c := store.Candidate{NodeID: n.ID, MemoryMB: n.MemoryMB, DiskMB: n.DiskMB}
	if c.MemoryMB == 0 && n.Info != nil {
		c.MemoryMB = n.Info.MemoryMB
	}
	return c
}

// ---------- tokens ----------

func newToken() (token, hash string) {
	b := make([]byte, 32)
	rand.Read(b) //nolint:errcheck // never fails since Go 1.24
	token = "gpn_" + base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// EnsureLocal returns the node inside this process, creating it on first run.
// A public host given on the command line wins over the saved one.
func (s *Service) EnsureLocal(ctx context.Context, detectedHost, givenHost string) (store.Node, error) {
	n, err := s.st.LocalNode(ctx)
	if errors.Is(err, store.ErrNotFound) {
		_, hash := newToken() // never shown: nobody else may connect as this node
		n = store.Node{TokenHash: hash, Node: api.Node{ID: store.NewID(), Name: "Local", Local: true, PublicHost: detectedHost,
			PortStart: store.DefaultPortStart, PortEnd: store.DefaultPortEnd, CreatedAt: time.Now().UTC()}}
		if givenHost != "" {
			n.PublicHost = givenHost
		}
		return n, s.st.CreateNode(ctx, n)
	}
	if err == nil && givenHost != "" && givenHost != n.PublicHost {
		return s.st.UpdateNode(ctx, n.ID, func(n *store.Node) error { n.PublicHost = givenHost; return nil })
	}
	return n, err
}

func (s *Service) disconnect(nodeID string) {
	s.mu.Lock()
	l := s.live[nodeID]
	s.mu.Unlock()
	if l != nil {
		l.conn.Close()
	}
	s.relay.drop(nodeID)
}
