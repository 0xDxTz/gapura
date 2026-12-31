// Package status shows strangers whether a server is up, for those servers
// whose owner turned on a public page.
package status

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/store"
)

const cacheFor = 10 * time.Second

// Servers is implemented by internal/panel/servers.
type Servers interface {
	Describe(store.Server) (api.Server, error)
}

type Service struct {
	st      *store.Store
	servers Servers
	limit   limiter
	now     func() time.Time

	mu    sync.Mutex
	cache map[string]api.PublicStatus // by slug; UpdatedAt tells the age
}

func New(st *store.Store, s Servers) *Service {
	return &Service{st: st, servers: s, now: time.Now, cache: map[string]api.PublicStatus{}}
}

// PublicRoutes registers the API. It needs no sign-in and ignores cookies, so
// it may be registered in front of the authentication.
func (s *Service) PublicRoutes(r core.Router) {
	r.Handle("GET /api/public/status/{slug}", s.public(func(w http.ResponseWriter, p api.PublicStatus) error {
		return httpx.OK(w, p)
	}))
	r.Handle("GET /api/public/status/{slug}/badge.svg", s.public(func(w http.ResponseWriter, p api.PublicStatus) error {
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		_, err := w.Write(badge(p))
		return err
	}))
}

func (s *Service) public(show func(http.ResponseWriter, api.PublicStatus) error) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		// Other sites may embed this. Nothing here depends on who asks, and
		// "*" keeps browsers from sending credentials along.
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
		if !s.limit.allow(httpx.ClientIP(r), s.now()) {
			w.Header().Set("Retry-After", strconv.Itoa(int(window/time.Second)))
			return httpx.RateLimited()
		}
		p, err := s.get(r.Context(), r.PathValue("slug"))
		if err != nil {
			return err
		}
		w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(int(cacheFor/time.Second)))
		return show(w, p)
	})
}

// get answers from the cache when it can. The lock is held meanwhile, so many
// visitors at once cause one lookup. Unknown slugs are not kept: strangers
// choose them and could fill the memory.
func (s *Service) get(ctx context.Context, slug string) (api.PublicStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if p, ok := s.cache[slug]; ok && now.Sub(p.UpdatedAt) < cacheFor {
		return p, nil
	}
	delete(s.cache, slug)
	srv, err := s.st.ServerByStatusSlug(ctx, slug)
	if errors.Is(err, store.ErrNotFound) || err == nil && srv.Suspended {
		return api.PublicStatus{}, httpx.NotFound("Status page")
	} else if err != nil {
		return api.PublicStatus{}, err
	}
	full, err := s.servers.Describe(srv)
	if err != nil {
		return api.PublicStatus{}, err
	}
	p := reduce(full, srv.StatusPlayers)
	p.UpdatedAt = now.UTC()
	s.cache[slug] = p
	return p, nil
}

// reduce copies, field by field, what a stranger may see.
func reduce(srv api.Server, names bool) api.PublicStatus {
	p := api.PublicStatus{Name: srv.Name, Game: srv.Game, Color: srv.Color, Emblem: srv.Emblem, Address: srv.Address}
	switch srv.State {
	case "running":
		p.State = "online"
		if srv.ClosedPort != 0 { // nobody can join, whatever the game says
			p.State = "offline"
		}
	case "starting", "installing":
		p.State = "starting"
	case "sleeping":
		p.State = "sleeping"
	default: // a crash or a lost node is the owner's business
		p.State = "offline"
	}
	if p.State == "online" && srv.Stats != nil && srv.Stats.Players != nil {
		p.Players = &api.Players{Online: srv.Stats.Players.Online, Max: srv.Stats.Players.Max}
		if names {
			p.Players.Names = srv.Stats.Players.Names
		}
	}
	return p
}
