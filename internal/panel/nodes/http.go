package nodes

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/brand"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
	"github.com/0xDxTz/game-panel/internal/tunnel"
)

// The default range holds the usual ports of Minecraft, Source, Rust and
// 7 Days to Die, so first servers get the port players expect.
const (
	defaultPortStart = 25565
	defaultPortEnd   = 28564
)

// PublicRoutes has the tunnel, which authenticates with the node's token.
func (s *Service) PublicRoutes(r core.Router) {
	r.Handle("GET "+tunnel.Path, httpx.Handle(s.accept))
}

func (s *Service) Routes(r core.Router) {
	r.Handle("GET /api/placements", httpx.Handle(s.placements))
	r.Handle("GET /api/nodes", admin(s.list))
	r.Handle("POST /api/nodes", admin(s.create))
	r.Handle("GET /api/nodes/{nid}", admin(s.get))
	r.Handle("PATCH /api/nodes/{nid}", admin(s.update))
	r.Handle("DELETE /api/nodes/{nid}", admin(s.delete))
	r.Handle("POST /api/nodes/{nid}/token", admin(s.rotate))
}

func admin(h func(http.ResponseWriter, *http.Request, core.Actor) error) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		a, err := core.RequireAdmin(r.Context())
		if err != nil {
			return err
		}
		return h(w, r, a)
	})
}

func (s *Service) accept(w http.ResponseWriter, r *http.Request) error {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	n, err := s.st.NodeByToken(r.Context(), hashToken(token))
	if errors.Is(err, store.ErrNotFound) {
		return httpx.Unauthorized()
	}
	if err != nil {
		return err
	}
	conn, err := tunnel.Accept(w, r)
	if err != nil {
		return nil // Accept has answered
	}
	s.follow(n, conn) //nolint:errcheck // logged there
	return nil
}

func (s *Service) find(r *http.Request) (store.Node, error) {
	n, err := s.st.GetNode(r.Context(), r.PathValue("nid"))
	return n, public(err)
}

func public(err error) error {
	var taken *store.TakenError
	switch {
	case errors.Is(err, store.ErrNotFound):
		return httpx.NotFound("Node")
	case errors.Is(err, store.ErrNodeInUse):
		return httpx.Conflict("This node still has servers. Delete them first.")
	case errors.As(err, &taken):
		return &httpx.Error{Status: http.StatusConflict, Body: api.Error{Code: "conflict",
			Message: "Another node already has this name.", Fields: map[string]string{"name": "Already in use."}}}
	}
	return err
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, _ core.Actor) error {
	list, err := s.List(r.Context())
	if err != nil {
		return err
	}
	return httpx.OK(w, list)
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, _ core.Actor) error {
	n, err := s.find(r)
	if err != nil {
		return err
	}
	return httpx.OK(w, s.View(n))
}

// placements is what people without access to nodes need to create a server.
func (s *Service) placements(w http.ResponseWriter, r *http.Request) error {
	a, _ := core.ActorFrom(r.Context())
	out := []api.Node{}
	if !a.Admin {
		u, err := s.st.GetUser(r.Context(), a.UserID)
		if err != nil {
			return err
		}
		if u.Quota.Servers == 0 {
			return httpx.OK(w, out)
		}
	}
	list, err := s.List(r.Context())
	if err != nil {
		return err
	}
	for _, n := range list {
		out = append(out, api.Node{ID: n.ID, Name: n.Name, PublicHost: n.PublicHost, Online: n.Online,
			MemoryMB: Candidate(n).MemoryMB, Reserved: api.Quota{MemoryMB: n.Reserved.MemoryMB}})
	}
	return httpx.OK(w, out)
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	var req api.CreateNodeRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if req.PortStart == 0 && req.PortEnd == 0 {
		req.PortStart, req.PortEnd = defaultPortStart, defaultPortEnd
	}
	token, hash := newToken()
	n := store.Node{TokenHash: hash, Node: api.Node{ID: store.NewID(), Name: req.Name, PublicHost: req.PublicHost,
		PortStart: req.PortStart, PortEnd: req.PortEnd, MemoryMB: req.MemoryMB, DiskMB: req.DiskMB,
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}}
	if err := check(&n); err != nil {
		return err
	}
	if err := s.st.CreateNode(r.Context(), n); err != nil {
		return public(err)
	}
	s.rec.Record(r.Context(), a, "node.create", nil, map[string]any{"node_id": n.ID, "name": n.Name})
	return httpx.JSON(w, http.StatusCreated, s.join(r, n, token))
}

func (s *Service) join(r *http.Request, n store.Node, token string) api.NodeJoin {
	url := s.publicURL
	if url == "" {
		url = "http://" + r.Host
		if httpx.IsHTTPS(r) {
			url = "https://" + r.Host
		}
	}
	return api.NodeJoin{Node: s.View(n), Token: token, Command: brand.Slug + " node --panel " + url + " --token " + token}
}

func (s *Service) update(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	var req api.UpdateNodeRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	var changed []string
	n, err := s.st.UpdateNode(r.Context(), r.PathValue("nid"), func(n *store.Node) error {
		assign(&changed, "name", &n.Name, req.Name)
		assign(&changed, "public_host", &n.PublicHost, req.PublicHost)
		assign(&changed, "port_start", &n.PortStart, req.PortStart)
		assign(&changed, "port_end", &n.PortEnd, req.PortEnd)
		assign(&changed, "memory_mb", &n.MemoryMB, req.MemoryMB)
		assign(&changed, "disk_mb", &n.DiskMB, req.DiskMB)
		return check(n)
	})
	if err != nil {
		return public(err)
	}
	if len(changed) > 0 {
		s.rec.Record(r.Context(), a, "node.update", nil, map[string]any{"node_id": n.ID, "name": n.Name, "changed": changed})
	}
	return httpx.OK(w, s.View(n))
}

func assign[T comparable](changed *[]string, name string, dst, src *T) {
	if src != nil && *src != *dst {
		*dst = *src
		*changed = append(*changed, name)
	}
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	n, err := s.find(r)
	if err != nil {
		return err
	}
	if n.Local {
		return httpx.Conflict("The local node is part of the panel. Start the panel with --no-local-node to do without it.")
	}
	if err := s.st.DeleteNode(r.Context(), n.ID); err != nil {
		return public(err)
	}
	s.disconnect(n.ID)
	s.rec.Record(r.Context(), a, "node.delete", nil, map[string]any{"node_id": n.ID, "name": n.Name})
	return httpx.NoContent(w)
}

func (s *Service) rotate(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	n, err := s.find(r)
	if err != nil {
		return err
	}
	if n.Local {
		return httpx.Conflict("The local node runs inside the panel and has no token.")
	}
	token, hash := newToken()
	if n, err = s.st.UpdateNode(r.Context(), n.ID, func(n *store.Node) error { n.TokenHash = hash; return nil }); err != nil {
		return public(err)
	}
	s.disconnect(n.ID) // whoever holds the old token is out now
	s.rec.Record(r.Context(), a, "node.token", nil, map[string]any{"node_id": n.ID, "name": n.Name})
	return httpx.OK(w, s.join(r, n, token))
}

var hostPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

func check(n *store.Node) error {
	fields := map[string]string{}
	name, msg := httpx.CleanName(n.Name)
	if n.Name = name; msg != "" {
		fields["name"] = msg
	}
	n.PublicHost = strings.TrimSpace(n.PublicHost)
	if !ValidHost(n.PublicHost) {
		fields["public_host"] = "Enter the host name or IP address players connect to, without a port."
	}
	if n.PortStart < 1 || n.PortStart > 65535 {
		fields["port_start"] = "A port is a number from 1 to 65535."
	}
	if n.PortEnd < n.PortStart || n.PortEnd > 65535 {
		fields["port_end"] = "Must be between the first port and 65535."
	}
	if n.MemoryMB < 0 {
		fields["memory_mb"] = "Must be 0 (all of it) or more."
	}
	if n.DiskMB < 0 {
		fields["disk_mb"] = "Must be 0 (no limit) or more."
	}
	if len(fields) > 0 {
		return httpx.Invalid("Check the highlighted fields.", fields)
	}
	return nil
}

func ValidHost(h string) bool {
	if _, err := netip.ParseAddr(h); err == nil {
		return true
	}
	return hostPattern.MatchString(h)
}

// Address joins host and port the way players type it.
func Address(host string, port string) string { return net.JoinHostPort(host, port) }
