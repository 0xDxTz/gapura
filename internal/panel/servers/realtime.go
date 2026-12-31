package servers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/auth"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/store"
)

const (
	subQueue     = 256 // frames a slow browser may lag behind before it is cut off
	writeTimeout = 15 * time.Second
	heartbeat    = 25 * time.Second
	recheckEvery = time.Minute // finds expired sessions and keys
	maxFrameUp   = 64 << 10
	maxFrameDown = 8 << 20 // a hello with the whole backlog
)

// hub delivers frames to open browser connections. A subscriber that does not
// keep up is disconnected rather than buffered; the browser reconnects and
// starts from the present.
type hub struct {
	mu   sync.Mutex
	subs map[*sub]struct{}
}

// sub is one connection: /api/events when serverID is empty, else one console.
type sub struct {
	who      auth.Principal
	serverID string
	ch       chan api.Frame
	cancel   context.CancelFunc
	checking sync.Mutex // held by recheck, or an older answer could replace a newer one

	// Guarded by hub.mu.
	admin   bool
	visible map[string][]string // events: servers this user sees and what they may do there; unused for admins
}

func (h *hub) init() { h.subs = map[*sub]struct{}{} }

// add fails when the user has too many connections of this kind open.
func (h *hub) add(s *sub) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for x := range h.subs {
		if x.who.User.ID == s.who.User.ID && (x.serverID == "") == (s.serverID == "") {
			n++
		}
	}
	if n >= maxStreams {
		return tooManyStreams()
	}
	h.subs[s] = struct{}{}
	return nil
}

func (h *hub) remove(s *sub) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.subs, s)
}

// send requires h.mu.
func (h *hub) send(s *sub, f api.Frame) {
	select {
	case s.ch <- f:
	default:
		delete(h.subs, s)
		s.cancel()
	}
}

// server delivers a frame about one server.
func (h *hub) server(f api.Frame) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if s.serverID == f.ServerID {
			f := f
			f.ServerID = "" // a console knows which server it is
			h.send(s, f)
		} else if s.serverID == "" && (f.Type == "state" || f.Type == "stats" || f.Type == "network") && (s.admin || s.visible[f.ServerID] != nil) {
			h.send(s, f)
		}
	}
}

// admins delivers frames about nodes.
func (h *hub) admins(f api.Frame) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if s.serverID == "" && s.admin {
			h.send(s, f)
		}
	}
}

func (h *hub) created(svc *Service, id string) {
	h.mu.Lock()
	users := map[string]bool{}
	for s := range h.subs {
		if s.serverID != "" {
			continue
		}
		if s.admin {
			h.send(s, api.Frame{Type: "server_created", ServerID: id})
		} else {
			users[s.who.User.ID] = true
		}
	}
	h.mu.Unlock()
	for u := range users {
		svc.Recheck(u)
	}
}

func (h *hub) deleted(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		switch {
		case s.serverID == id:
			delete(h.subs, s)
			s.cancel()
		case s.serverID == "" && (s.admin || s.visible[id] != nil):
			delete(s.visible, id)
			h.send(s, api.Frame{Type: "server_deleted", ServerID: id})
		}
	}
}

// Recheck looks again at what a user may see and closes or adjusts their open
// connections. It is called right after anything that could take access away.
func (s *Service) Recheck(userID string) {
	s.hub.mu.Lock()
	var list []*sub
	for x := range s.hub.subs {
		if x.who.User.ID == userID {
			list = append(list, x)
		}
	}
	s.hub.mu.Unlock()
	for _, x := range list {
		if err := s.recheck(x); err != nil {
			x.cancel()
		}
	}
}

func (s *Service) recheck(x *sub) error {
	x.checking.Lock()
	defer x.checking.Unlock()
	a, err := s.Auth.Revalidate(s.ctx, x.who)
	if err != nil {
		return err
	}
	if x.serverID != "" {
		_, _, err := s.access(s.ctx, a, x.serverID, api.PermConsoleRead)
		return err
	}
	list, err := s.Store.ListServers(s.ctx, a.UserID, false)
	if err != nil {
		return err
	}
	now := make(map[string][]string, len(list))
	for _, srv := range list {
		now[srv.ID] = permissions(a, srv)
	}
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	was := x.visible
	wasAdmin := x.admin
	x.visible, x.admin = now, a.Admin
	if _, open := s.hub.subs[x]; !open {
		return nil // cut off meanwhile, or still being set up
	}
	if wasAdmin != a.Admin {
		return io.EOF // too much changes at once; the browser starts over
	}
	if a.Admin {
		return nil
	}
	for id, perms := range now {
		if was[id] == nil || !slices.Equal(was[id], perms) {
			s.hub.send(x, api.Frame{Type: "server_created", ServerID: id})
		}
	}
	for id := range was {
		if now[id] == nil {
			s.hub.send(x, api.Frame{Type: "server_deleted", ServerID: id})
		}
	}
	return nil
}

// ---------- GET /api/events ----------

func (s *Service) events(w http.ResponseWriter, r *http.Request) error {
	who, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	x := &sub{who: who, ch: make(chan api.Frame, subQueue), cancel: cancel, admin: who.User.Admin()}
	if err := s.recheck(x); err != nil {
		return err
	}
	// Subscribe before reading the present state and check access once more, so
	// that no change falls in between.
	if err := s.hub.add(x); err != nil {
		return err
	}
	defer s.hub.remove(x)
	if err := s.recheck(x); err != nil {
		return err
	}
	now, err := s.present(ctx, who.Actor())
	if err != nil {
		return err
	}

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx would hold the stream back
	rc := http.NewResponseController(w)
	write := func(frames ...api.Frame) error {
		extend := func() error { return rc.SetWriteDeadline(time.Now().Add(writeTimeout)) }
		if err := extend(); err != nil {
			return err
		}
		if len(frames) == 0 {
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return err
			}
		}
		for _, f := range frames {
			b, err := json.Marshal(f)
			if err != nil {
				return err
			}
			if _, err := w.Write(append(append([]byte("data: "), b...), "\n\n"...)); err != nil {
				return err
			}
			if err := extend(); err != nil { // the first burst may take a phone a while
				return err
			}
		}
		return rc.Flush()
	}
	if write() != nil || write(now...) != nil {
		return nil
	}
	ping, check := time.NewTicker(heartbeat), time.NewTicker(recheckEvery)
	defer ping.Stop()
	defer check.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return nil
		case f := <-x.ch:
			err = write(f)
		case <-ping.C:
			err = write()
		case <-check.C:
			err = s.recheck(x)
		}
		if err != nil {
			return nil // the browser is gone or may no longer listen
		}
	}
}

// present describes everything the actor sees as frames.
func (s *Service) present(ctx context.Context, a core.Actor) ([]api.Frame, error) {
	list, err := s.Store.ListServers(ctx, a.UserID, a.Admin)
	if err != nil {
		return nil, err
	}
	frames := []api.Frame{}
	for _, srv := range list {
		_, stats, _ := s.view(srv)
		frames = append(frames, s.stateFrame(srv), api.Frame{Type: "network", ServerID: srv.ID, Address: s.address(srv)})
		if stats == nil {
			continue
		}
		// The browser draws its sparklines from these; the last one is the present.
		for _, old := range s.past(srv.ID, stats.At) {
			frames = append(frames, api.Frame{Type: "stats", ServerID: srv.ID, Stats: &old})
		}
		frames = append(frames, api.Frame{Type: "stats", ServerID: srv.ID, Stats: stats})
	}
	if a.Admin {
		nodes, err := s.Nodes.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, n := range nodes {
			frames = append(frames, api.Frame{Type: "node", NodeID: n.ID, Online: &n.Online, NodeStats: n.Stats, Network: n.Network})
		}
	}
	return frames, nil
}

// ---------- GET /api/servers/{id}/ws ----------

func (s *Service) console(w http.ResponseWriter, c call) error {
	who, ok := auth.PrincipalFrom(c.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	x := &sub{who: who, serverID: c.srv.ID, ch: make(chan api.Frame, subQueue), cancel: cancel}
	if err := s.hub.add(x); err != nil {
		return err
	}
	defer s.hub.remove(x)
	// The origin was checked together with the cookie.
	ws, err := websocket.Accept(w, c.Request, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return nil // Accept has answered
	}
	defer ws.CloseNow() //nolint:errcheck // best effort
	ws.SetReadLimit(maxFrameUp)
	if err := s.recheck(x); err != nil { // access may have ended before the hub knew about us
		return nil
	}

	// Unbuffered: the node's stream moves only as fast as the browser reads.
	lines := make(chan api.Frame)
	go s.relay(ctx, c.srv, lines)
	go func() {
		defer cancel()
		s.typed(ctx, ws, x)
	}()

	ping, check := time.NewTicker(heartbeat), time.NewTicker(recheckEvery)
	defer ping.Stop()
	defer check.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return nil
		case f := <-lines:
			err = send(ctx, ws, f)
		case f := <-x.ch:
			err = send(ctx, ws, f)
		case <-ping.C:
			pingCtx, done := context.WithTimeout(ctx, writeTimeout)
			err = ws.Ping(pingCtx)
			done()
		case <-check.C:
			err = s.recheck(x)
		}
		if err != nil {
			return nil
		}
	}
}

func send(ctx context.Context, ws *websocket.Conn, f api.Frame) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return wsjson.Write(ctx, ws, f)
}

// typed runs the commands a browser sends until it disconnects.
func (s *Service) typed(ctx context.Context, ws *websocket.Conn, x *sub) {
	for {
		var f api.Frame
		if wsjson.Read(ctx, ws, &f) != nil {
			return
		}
		if f.Type != "command" {
			continue
		}
		a, err := s.Auth.Revalidate(ctx, x.who)
		if err != nil {
			return // signed out, suspended or deleted
		}
		if err := s.Command(ctx, a, x.serverID, f.Command); err != nil {
			s.hub.mu.Lock()
			s.hub.send(x, api.Frame{Type: "error", Message: reason(err)})
			s.hub.mu.Unlock()
		}
	}
}

// relay copies the node's console into out, for as long as the browser stays,
// across disconnects of the node. Each new start is announced by a hello.
func (s *Service) relay(ctx context.Context, srv store.Server, out chan<- api.Frame) {
	put := func(f api.Frame) bool {
		select {
		case out <- f:
			return true
		case <-ctx.Done():
			return false
		}
	}
	greeted := false
	for ctx.Err() == nil {
		if fresh, err := s.Store.GetServer(ctx, srv.ID, ""); err == nil {
			srv = fresh // it may have moved to another node
		}
		ws := s.openConsole(ctx, srv)
		if ws == nil {
			if !greeted && !put(s.hello(ctx, srv, nil)) {
				return
			}
			greeted = true
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
			continue
		}
		for {
			var f api.Frame
			if wsjson.Read(ctx, ws, &f) != nil {
				break
			}
			switch f.Type {
			case "hello":
				f = s.hello(ctx, srv, f.Lines)
			case "line", "install":
				f = api.Frame{Type: f.Type, Lines: f.Lines}
			default:
				continue // states come from the hub, in order with everything else
			}
			if !put(f) {
				break
			}
		}
		ws.CloseNow() //nolint:errcheck // done with it
		greeted = false
		select { // do not spin if the node hangs up at once
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

func (s *Service) openConsole(ctx context.Context, srv store.Server) *websocket.Conn {
	n, err := s.Nodes.Client(srv.NodeID, srv.NodeName)
	if err != nil {
		return nil
	}
	return dialConsole(ctx, n, srv.ID)
}

func dialConsole(ctx context.Context, n *nodes.Client, id string) *websocket.Conn {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	ws, err := n.Dial(ctx, nodePath(id)+"/console")
	if err != nil {
		return nil // the server is not on the node yet, or the node just left
	}
	ws.SetReadLimit(maxFrameDown)
	return ws
}

func (s *Service) hello(ctx context.Context, srv store.Server, lines []api.ConsoleLine) api.Frame {
	if fresh, err := s.Store.GetServer(ctx, srv.ID, ""); err == nil {
		srv = fresh
	}
	state, stats, node := s.view(srv)
	return api.Frame{Type: "hello", State: state, Busy: node.Busy, ClosedPort: node.ClosedPort, Stats: stats, Lines: lines}
}
