package node

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node/sftpd"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

const (
	maxBody      = 64 << 20 // a sync carries every server with its template
	writeTimeout = 15 * time.Second
	maxCommand   = 4 << 10
)

func (n *Node) routes() http.Handler {
	mux := http.NewServeMux()
	handle := func(pattern string, fn func(w http.ResponseWriter, r *http.Request) error) {
		mux.HandleFunc(pattern, volume.Handle(fn))
	}
	// one wraps routes that act on an existing server.
	one := func(fn func(s *server, w http.ResponseWriter, r *http.Request) error) func(http.ResponseWriter, *http.Request) error {
		return func(w http.ResponseWriter, r *http.Request) error {
			s, err := n.server(r.PathValue("id"))
			if err != nil {
				return err
			}
			return fn(s, w, r)
		}
	}

	handle("GET /v1/info", func(w http.ResponseWriter, r *http.Request) error {
		var m hostMeter
		m.sample(n.dir) // CPU usage is the difference of two readings
		pause(r.Context(), 100*time.Millisecond)
		volume.JSON(w, http.StatusOK, nodeapi.Info{Info: n.info, Stats: m.sample(n.dir)})
		return nil
	})
	handle("GET /v1/report", n.report)
	handle("GET /v1/events", n.streamEvents)
	handle("POST /v1/sync", func(w http.ResponseWriter, r *http.Request) error {
		var req nodeapi.SyncRequest
		if err := readBody(w, r, &req); err != nil {
			return err
		}
		volume.JSON(w, http.StatusOK, n.sync(req))
		return nil
	})
	handle("PUT /v1/settings", n.putSettings)
	handle("PUT /v1/servers/{id}", func(w http.ResponseWriter, r *http.Request) error {
		var spec nodeapi.ServerSpec
		if err := readBody(w, r, &spec); err != nil {
			return err
		}
		if spec.ID != r.PathValue("id") {
			return volume.Invalid("The id in the body does not match the address.")
		}
		s, err := n.put(spec)
		if err != nil {
			return err
		}
		volume.JSON(w, http.StatusOK, s.status())
		return nil
	})
	handle("DELETE /v1/servers/{id}", func(w http.ResponseWriter, r *http.Request) error {
		// Finish what was begun even when the panel hangs up.
		if err := n.remove(context.WithoutCancel(r.Context()), r.PathValue("id")); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
	handle("POST /v1/servers/{id}/install", one(func(s *server, w http.ResponseWriter, r *http.Request) error {
		var req nodeapi.InstallRequest
		if err := readBody(w, r, &req); err != nil {
			return err
		}
		return accepted(w, s.install(req))
	}))
	handle("POST /v1/servers/{id}/power", one(func(s *server, w http.ResponseWriter, r *http.Request) error {
		var req api.PowerRequest
		if err := readBody(w, r, &req); err != nil {
			return err
		}
		return accepted(w, s.power(req.Action))
	}))
	handle("POST /v1/servers/{id}/command", one(func(s *server, w http.ResponseWriter, r *http.Request) error {
		var req api.CommandRequest
		if err := readBody(w, r, &req); err != nil {
			return err
		}
		if len(req.Command) > maxCommand {
			return volume.Invalid("The command is too long.")
		}
		return accepted(w, s.command(r.Context(), req.Command))
	}))
	handle("GET /v1/servers/{id}/allow-list", one(func(s *server, w http.ResponseWriter, r *http.Request) error {
		volume.JSON(w, http.StatusOK, s.allowList())
		return nil
	}))
	handle("GET /v1/servers/{id}/console", one(n.streamConsole))
	handle("GET /v1/servers/{id}/sftp", n.serveSFTP)
	handle("GET /v1/servers/{id}/world", one(worldState))
	mux.Handle("POST /v1/servers/{id}/world", n.usingFiles(n.putWorld))
	mux.Handle("/v1/servers/{id}/files", n.fileRoutes())
	mux.Handle("/v1/servers/{id}/files/", n.fileRoutes())
	n.backups.Register(mux)
	handle("/", func(http.ResponseWriter, *http.Request) error {
		return volume.NotFound("This node has no such address; it may be older than the panel.")
	})

	// The panel usually connects the moment the node starts. Until surviving
	// servers are re-attached every answer about them could be wrong.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-n.attached:
			mux.ServeHTTP(w, r)
		case <-r.Context().Done():
		}
	})
}

func accepted(w http.ResponseWriter, err error) error {
	if err == nil {
		w.WriteHeader(http.StatusAccepted)
	}
	return err
}

func readBody(w http.ResponseWriter, r *http.Request, v any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		return volume.Invalid("The request is not valid JSON: %s", err)
	}
	return nil
}

// sync brings the settings of all servers up to date. One bad entry must not
// keep the others from it.
func (n *Node) sync(req nodeapi.SyncRequest) nodeapi.SyncResponse {
	res := nodeapi.SyncResponse{Servers: []nodeapi.ServerStatus{}, Unknown: []string{}}
	if req.Settings != nil {
		if err := n.configure(*req.Settings); err != nil {
			n.log.Error("saving the settings of the node", "err", err)
		}
	}
	expected := map[string]bool{}
	for _, spec := range req.Servers {
		expected[spec.ID] = true
		if _, err := n.put(spec); err != nil {
			n.log.Error("sync", "server", spec.ID, "err", err)
		}
	}
	for _, s := range n.list() {
		if expected[s.id] {
			res.Servers = append(res.Servers, s.status())
		} else {
			res.Unknown = append(res.Unknown, s.id)
		}
	}
	return res
}

func (n *Node) streamEvents(w http.ResponseWriter, r *http.Request) error {
	events, cancel := n.events.subscribe() // before reading states, so none is missed
	defer cancel()
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	rc := http.NewResponseController(w)
	enc := json.NewEncoder(w)
	send := func(e nodeapi.Event) error {
		rc.SetWriteDeadline(time.Now().Add(writeTimeout)) // not every transport can
		return enc.Encode(e)
	}
	if err := send(nodeapi.Event{Type: "network", NodeNetwork: n.network()}); err != nil {
		return nil
	}
	for _, s := range n.list() {
		st := s.status()
		s.mu.Lock()
		net := s.network()
		s.mu.Unlock()
		if send(nodeapi.Event{Type: "state", ServerID: s.id, Status: &st}) != nil || send(nodeapi.Event{Type: "network", ServerID: s.id, Network: &net}) != nil {
			return nil
		}
	}
	rc.Flush()
	for {
		select {
		case e, ok := <-events:
			if !ok || send(e) != nil {
				return nil
			}
			for range len(events) { // one flush for a burst
				if e, ok = <-events; !ok || send(e) != nil {
					return nil
				}
			}
			if rc.Flush() != nil {
				return nil
			}
		case <-r.Context().Done():
			return nil
		case <-n.ctx.Done():
			return nil
		}
	}
}

func (n *Node) streamConsole(s *server, w http.ResponseWriter, r *http.Request) error {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return nil // Accept has answered
	}
	defer c.CloseNow()
	ctx, cancel := context.WithCancel(c.CloseRead(context.WithoutCancel(r.Context())))
	defer cancel()
	defer context.AfterFunc(n.ctx, cancel)()
	err = s.console(ctx, func(f api.Frame) error {
		b, err := json.Marshal(f)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, writeTimeout)
		defer cancel()
		return c.Write(ctx, websocket.MessageText, b)
	})
	reason := websocket.StatusGoingAway
	if errors.Is(err, volume.ErrNotFound) {
		reason = websocket.StatusNormalClosure
	}
	c.Close(reason, "")
	return nil
}

func (n *Node) serveSFTP(w http.ResponseWriter, r *http.Request) error {
	s, err := n.server(r.PathValue("id"))
	if err != nil {
		return err
	}
	ctx, done, err := s.useFiles(context.WithoutCancel(r.Context()))
	if err != nil {
		return err
	}
	defer done()
	vol, err := n.Volume(s.id)
	if err != nil {
		return err
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return nil
	}
	defer c.CloseNow()
	c.SetReadLimit(-1) // a byte stream; sftpd limits its own packets
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(n.ctx, cancel)()
	readOnly := r.FormValue("read_only") == "1"
	if err := sftpd.Serve(ctx, websocket.NetConn(ctx, c, websocket.MessageBinary), vol, readOnly); err != nil && ctx.Err() == nil {
		n.log.Debug("sftp session ended", "server", r.PathValue("id"), "err", err)
	}
	return nil
}
