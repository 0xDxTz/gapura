package panel

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/tunnel"
)

// movingNode adds to a fakeNode what a transfer needs.
func (e *env) movingNode(name string, routes map[string]http.HandlerFunc) (id string, n *fakeNode) {
	e.Helper()
	n = newFakeNode()
	mux := http.NewServeMux()
	mux.Handle("/", n)
	mux.HandleFunc("PUT /v1/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		var s nodeapi.ServerSpec
		json.NewDecoder(r.Body).Decode(&s)
		n.mu.Lock()
		n.specs[s.ID], n.states[s.ID] = s, "offline"
		n.mu.Unlock()
		res := nodeapi.ServerStatus{ID: s.ID, State: "offline"}
		if s.Moving {
			res.Busy = "transfer"
		}
		json.NewEncoder(w).Encode(res)
	})
	for pattern, h := range routes {
		mux.HandleFunc(pattern, h)
	}
	var j api.NodeJoin
	e.admin.must(201, "POST", "/api/nodes", api.CreateNodeRequest{Name: name, PublicHost: "192.0.2.1", PortStart: 30000, PortEnd: 30010}, &j)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		tunnel.Run(ctx, tunnel.Options{Panel: e.srv.URL, Token: j.Token, Handler: mux, Log: slog.New(slog.DiscardHandler)})
	}()
	e.Cleanup(func() { cancel(); <-done })
	e.eventually("node online", func() bool { return e.online(j.Node.ID) })
	return j.Node.ID, n
}

// The end of a cancelled transfer can be reported when the next one has begun.
// It says nothing about that one.
func TestLateNewsOfAnEarlierTransfer(t *testing.T) {
	e := start(t, false)
	var packed atomic.Bool
	var a *fakeNode
	archive := strings.Repeat("archive", 100)
	from, a := e.movingNode("a", map[string]http.HandlerFunc{
		"POST /v1/servers/{id}/backups": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(202)
			a.emit(nodeapi.Event{Type: "backup", ServerID: r.PathValue("id"), Backup: &nodeapi.BackupResult{BackupID: nodeapi.MoveID, Error: "The backup was cancelled."}})
			time.AfterFunc(300*time.Millisecond, func() {
				packed.Store(true)
				a.emit(nodeapi.Event{Type: "backup", ServerID: r.PathValue("id"), Backup: &nodeapi.BackupResult{BackupID: nodeapi.MoveID, OK: true}})
			})
		},
		"GET /v1/servers/{id}/world": func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(nodeapi.WorldState{Import: "imported", Started: true, KnownMS: 7})
		},
		"GET /v1/servers/{id}/backups/{bid}": func(w http.ResponseWriter, r *http.Request) {
			if !packed.Load() {
				w.WriteHeader(409)
				return
			}
			w.Header().Set("ETag", `"`+strings.Repeat("ab", 32)+`"`)
			io.WriteString(w, archive)
		},
	})
	got := make(chan string, 1)
	to, _ := e.movingNode("b", map[string]http.HandlerFunc{
		"POST /v1/servers/{id}/restore": func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			var was nodeapi.WorldState
			if err := json.Unmarshal([]byte(r.URL.Query().Get("world")), &was); err != nil || was.Import != "imported" || !was.Started || was.KnownMS != 7 {
				t.Errorf("the new node hears %+v (%v)", was, err)
			}
			got <- string(b) + r.URL.Query().Get("sha256")
			w.WriteHeader(204)
		},
	})
	req := generic("Mover")
	req.NodeID = from
	var d api.ServerDetail
	e.admin.must(201, "POST", "/api/servers", req, &d)
	path := "/api/servers/" + d.ID
	e.eventually("installed", func() bool { return e.state(d.ID) == "offline" })
	e.admin.must(202, "POST", path+"/transfer", api.TransferRequest{NodeID: to}, nil)
	e.eventually("moved", func() bool {
		e.admin.must(200, "GET", path, nil, &d)
		if d.Transfer != nil && d.Transfer.State == "failed" {
			t.Fatal(d.Transfer.Error)
		}
		return d.NodeID == to
	})
	if s := <-got; s != archive+strings.Repeat("ab", 32) {
		t.Errorf("%d bytes arrived", len(s))
	}
}
