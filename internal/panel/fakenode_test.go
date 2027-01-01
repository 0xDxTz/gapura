package panel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

// fakeNode speaks the node API from memory. The panel must not import the real
// node; the end-to-end run of the binary covers the two together.
type fakeNode struct {
	refuseInstall atomic.Bool
	syncs         atomic.Int32
	slowBackups   atomic.Bool            // accepted, but never finished
	dropped       sync.Map               // ids of backups the panel had deleted
	stored        atomic.Int64           // bytes of the last upload
	claims        []nodeapi.ServerStatus // sent with every sync, whatever the panel asked
	info          atomic.Pointer[nodeapi.Info]
	report        atomic.Pointer[nodeapi.Report] // nil = older than this route

	mu     sync.Mutex
	specs  map[string]nodeapi.ServerSpec
	states map[string]string
	events map[chan nodeapi.Event]struct{}
	seen   http.Header // of the last file request

	settings []nodeapi.NodeSettings // as they came, also with a sync
	allow    string                 // what it says about every allow list; "" = it does not know the question
	*http.ServeMux
}

func newFakeNode() *fakeNode {
	n := &fakeNode{specs: map[string]nodeapi.ServerSpec{}, states: map[string]string{}, events: map[chan nodeapi.Event]struct{}{}, ServeMux: http.NewServeMux()}
	read := func(r *http.Request, v any) { json.NewDecoder(r.Body).Decode(v) }
	write := func(w http.ResponseWriter, v any) { json.NewEncoder(w).Encode(v) }
	fail := func(w http.ResponseWriter, status int, code, msg string) {
		w.WriteHeader(status)
		write(w, api.Error{Code: code, Message: msg})
	}
	n.HandleFunc("GET /v1/info", func(w http.ResponseWriter, r *http.Request) {
		if i := n.info.Load(); i != nil {
			write(w, i)
			return
		}
		write(w, nodeapi.Info{Info: api.NodeInfo{Version: "dev", MemoryMB: 8192, Isolation: "none"}})
	})
	n.HandleFunc("POST /v1/sync", func(w http.ResponseWriter, r *http.Request) {
		var req nodeapi.SyncRequest
		read(r, &req)
		var res nodeapi.SyncResponse
		n.mu.Lock()
		defer n.mu.Unlock()
		if req.Settings != nil {
			n.settings = append(n.settings, *req.Settings)
		}
		for _, s := range req.Servers {
			n.specs[s.ID] = s
			if n.states[s.ID] == "" {
				n.states[s.ID] = "offline"
			}
			res.Servers = append(res.Servers, nodeapi.ServerStatus{ID: s.ID, State: n.states[s.ID]})
		}
		for id := range n.states {
			if !slices.ContainsFunc(req.Servers, func(s nodeapi.ServerSpec) bool { return s.ID == id }) {
				res.Unknown = append(res.Unknown, id)
			}
		}
		res.Servers = append(res.Servers, n.claims...)
		n.syncs.Add(1)
		write(w, res)
	})
	n.HandleFunc("GET /v1/report", func(w http.ResponseWriter, r *http.Request) {
		if rep := n.report.Load(); rep != nil {
			write(w, rep)
			return
		}
		fail(w, 404, "not_found", "This node has no such address; it may be older than the panel.")
	})
	n.HandleFunc("GET /v1/events", func(w http.ResponseWriter, r *http.Request) {
		ch := make(chan nodeapi.Event, 100)
		n.mu.Lock()
		n.events[ch] = struct{}{}
		n.mu.Unlock()
		defer func() { n.mu.Lock(); delete(n.events, ch); n.mu.Unlock() }()
		w.(http.Flusher).Flush()
		for {
			select {
			case e := <-ch:
				write(w, e)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	n.HandleFunc("PUT /v1/settings", func(w http.ResponseWriter, r *http.Request) {
		var s nodeapi.NodeSettings
		read(r, &s)
		n.mu.Lock()
		defer n.mu.Unlock()
		n.settings = append(n.settings, s)
		w.WriteHeader(204)
	})
	n.HandleFunc("PUT /v1/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		var s nodeapi.ServerSpec
		read(r, &s)
		n.mu.Lock()
		defer n.mu.Unlock()
		n.specs[s.ID] = s
		if n.states[s.ID] == "" {
			n.states[s.ID] = "offline"
		}
		write(w, nodeapi.ServerStatus{ID: s.ID, State: n.states[s.ID]})
	})
	n.HandleFunc("DELETE /v1/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		defer n.mu.Unlock()
		delete(n.specs, r.PathValue("id"))
		delete(n.states, r.PathValue("id"))
		w.WriteHeader(204)
	})
	n.HandleFunc("POST /v1/servers/{id}/install", func(w http.ResponseWriter, r *http.Request) {
		if n.refuseInstall.Load() {
			fail(w, 500, "internal", "the disk is full")
			return
		}
		w.WriteHeader(202)
		n.set(r.PathValue("id"), "installing")
		n.set(r.PathValue("id"), "offline")
	})
	n.HandleFunc("POST /v1/servers/{id}/power", func(w http.ResponseWriter, r *http.Request) {
		var req api.PowerRequest
		read(r, &req)
		w.WriteHeader(202)
		n.set(r.PathValue("id"), map[string]string{"start": "running", "restart": "running", "stop": "offline", "kill": "offline"}[req.Action])
	})
	n.HandleFunc("POST /v1/servers/{id}/command", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) })
	n.HandleFunc("GET /v1/servers/{id}/allow-list", func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		defer n.mu.Unlock()
		if n.allow == "" {
			fail(w, 404, "not_found", "This node has no such address; it may be older than the panel.")
			return
		}
		write(w, nodeapi.AllowList{State: n.allow})
	})
	n.HandleFunc("GET /v1/servers/{id}/console", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		line := func(i int64) []api.ConsoleLine { return []api.ConsoleLine{{Seq: i, Text: fmt.Sprint("line ", i)}} }
		wsjson.Write(r.Context(), ws, api.Frame{Type: "hello", Lines: line(1)})
		for i := int64(2); wsjson.Write(r.Context(), ws, api.Frame{Type: "line", Lines: line(i)}) == nil; i++ {
			time.Sleep(20 * time.Millisecond)
		}
	})
	n.HandleFunc("GET /v1/servers/{id}/files", func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		n.seen = r.Header.Clone()
		n.mu.Unlock()
		w.Header().Set("Set-Cookie", "gapura_session=stolen")
		w.Header().Set("Content-Type", "application/json")
		write(w, api.FileList{Path: r.URL.Query().Get("path"), Entries: []api.FileEntry{}})
	})
	n.HandleFunc("GET /v1/servers/{id}/files/content", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("path") == "/breaks" { // chunked, and cut off midway
			io.CopyN(w, zeros{}, 1<<20)
			panic(http.ErrAbortHandler)
		}
		if r.URL.Query().Get("path") == "/early" {
			w.Header().Set("Set-Cookie", "gapura_session=stolen")
			w.WriteHeader(http.StatusEarlyHints)
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, "<script>")
			return
		}
		if r.URL.Query().Get("path") == "/switch" {
			conn, _, _ := http.NewResponseController(w).Hijack()
			io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: x\r\n\r\nHTTP/1.1 200 OK\r\nContent-Length: 4\r\n\r\nfake")
			conn.Close()
			return
		}
		io.CopyN(w, zeros{}, 200<<20)
	})
	n.HandleFunc("PUT /v1/servers/{id}/files/content", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-Unmodified-Since-Ms") == "1" {
			fail(w, 409, "conflict", "The file changed meanwhile.")
			return
		}
		size, _ := io.Copy(io.Discard, r.Body)
		n.stored.Store(size)
		write(w, api.FileEntry{Path: r.URL.Query().Get("path"), Size: size})
	})
	n.HandleFunc("POST /v1/servers/{id}/files/ops", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	n.HandleFunc("POST /v1/servers/{id}/backups", func(w http.ResponseWriter, r *http.Request) {
		var req nodeapi.BackupRequest
		read(r, &req)
		w.WriteHeader(202)
		if n.slowBackups.Load() {
			return
		}
		n.emit(nodeapi.Event{Type: "backup", ServerID: r.PathValue("id"), Backup: &nodeapi.BackupResult{BackupID: req.BackupID, OK: true, SizeBytes: 3, SHA256: "abc"}})
	})
	n.HandleFunc("GET /v1/servers/{id}/backups/{bid}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("bid") == "lost" {
			fail(w, 404, "not_found", "No such backup.")
			return
		}
		w.Header().Set("ETag", `"abc"`)
		w.Header().Set("Content-Length", "3")
		io.WriteString(w, "zst")
	})
	n.HandleFunc("DELETE /v1/servers/{id}/backups/{bid}", func(w http.ResponseWriter, r *http.Request) {
		n.dropped.Store(r.PathValue("bid"), true)
		w.WriteHeader(204)
	})
	n.HandleFunc("POST /v1/servers/{id}/backups/{bid}/restore", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) })
	return n
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func (n *fakeNode) emit(e nodeapi.Event) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for ch := range n.events {
		ch <- e
	}
}

func (n *fakeNode) set(id, state string) {
	n.mu.Lock()
	n.states[id] = state
	n.mu.Unlock()
	n.emit(nodeapi.Event{Type: "state", ServerID: id, Status: &nodeapi.ServerStatus{ID: id, State: state}})
}

// wake says that a player woke the server.
func (n *fakeNode) wake(id, player string) {
	n.mu.Lock()
	n.states[id] = "starting"
	n.mu.Unlock()
	n.emit(nodeapi.Event{Type: "state", ServerID: id, Status: &nodeapi.ServerStatus{ID: id, State: "starting", WokenBy: player}})
}

func (n *fakeNode) spec(id string) nodeapi.ServerSpec {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.specs[id]
}
