package worlds

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/auth"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/servers"
	"github.com/0xDxTz/gapura/internal/panel/storage"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/panel/templates"
	"github.com/0xDxTz/gapura/internal/template"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	os.Exit(m.Run())
}

// node is just enough of a node to install servers and take worlds.
// internal/node/files tests what the real one does with an archive.
type node struct {
	*http.ServeMux
	mu      sync.Mutex
	specs   map[string]nodeapi.ServerSpec // as sent last
	worlds  map[string]map[string]string
	refuse  string // what it says to an installation or a world
	hold    string // the step that never ends: installing|copying
	held    chan string
	pause   chan struct{} // set: a copy is complete and waits with its answer
	started []string
	placed  map[string]string    // import by server
	heard   map[string]time.Time // of a server, first
	old     bool                 // it knows nothing of worlds
	events  chan nodeapi.Event
}

func newNode() *node {
	n := &node{ServeMux: http.NewServeMux(), specs: map[string]nodeapi.ServerSpec{}, worlds: map[string]map[string]string{}, placed: map[string]string{}, heard: map[string]time.Time{}, held: make(chan string, 10), events: make(chan nodeapi.Event, 100)}
	write := func(w http.ResponseWriter, status int, v any) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(v)
	}
	n.HandleFunc("GET /v1/info", func(w http.ResponseWriter, r *http.Request) {
		write(w, 200, nodeapi.Info{Info: api.NodeInfo{Version: "dev", MemoryMB: 16384, Isolation: "none", Worlds: !n.old}})
	})
	n.HandleFunc("POST /v1/sync", func(w http.ResponseWriter, r *http.Request) {
		var req nodeapi.SyncRequest
		json.NewDecoder(r.Body).Decode(&req)
		n.mu.Lock()
		defer n.mu.Unlock()
		want := map[string]bool{}
		var res nodeapi.SyncResponse
		for _, s := range req.Servers {
			n.know(s)
			want[s.ID] = true
			res.Servers = append(res.Servers, nodeapi.ServerStatus{ID: s.ID, State: "offline"})
		}
		for id := range n.specs {
			if !want[id] {
				res.Unknown = append(res.Unknown, id)
			}
		}
		write(w, 200, res)
	})
	n.HandleFunc("GET /v1/events", func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		for {
			select {
			case e := <-n.events:
				json.NewEncoder(w).Encode(e)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	n.HandleFunc("PUT /v1/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		var s nodeapi.ServerSpec
		json.NewDecoder(r.Body).Decode(&s)
		n.mu.Lock()
		n.know(s)
		n.mu.Unlock()
		write(w, 200, nodeapi.ServerStatus{ID: s.ID, State: "offline"})
	})
	n.HandleFunc("DELETE /v1/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		delete(n.specs, r.PathValue("id"))
		delete(n.worlds, r.PathValue("id"))
		n.mu.Unlock()
		w.WriteHeader(204)
	})
	n.HandleFunc("POST /v1/servers/{id}/install", func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		hold, refuse := n.hold, n.refuse
		n.mu.Unlock()
		w.WriteHeader(202)
		if hold == "installing" {
			n.held <- r.PathValue("id")
			return
		}
		st := nodeapi.ServerStatus{State: "offline"}
		if refuse != "" {
			st = nodeapi.ServerStatus{State: "install_failed", InstallError: refuse}
		}
		n.events <- nodeapi.Event{Type: "state", ServerID: r.PathValue("id"), Status: &st}
	})
	n.HandleFunc("POST /v1/servers/{id}/power", func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		n.started = append(n.started, r.PathValue("id"))
		n.mu.Unlock()
		w.WriteHeader(202)
	})
	n.HandleFunc("GET /v1/servers/{id}/world", func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		defer n.mu.Unlock()
		id := r.PathValue("id")
		write(w, 200, nodeapi.WorldState{Import: n.placed[id], Started: slices.Contains(n.started, id), KnownMS: time.Since(n.heard[id]).Milliseconds()})
	})
	n.HandleFunc("POST /v1/servers/{id}/world", func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		hold := n.hold
		n.mu.Unlock()
		if hold == "copying" {
			n.held <- r.PathValue("id")
			for { // until the server is deleted or the panel hangs up
				select {
				case <-r.Context().Done():
					return
				case <-time.After(5 * time.Millisecond):
				}
				n.mu.Lock()
				_, there := n.specs[r.PathValue("id")]
				n.mu.Unlock()
				if !there {
					write(w, 404, api.Error{Code: "not_found", Message: "Server not found."})
					return
				}
			}
		}
		got, err := untar(r.Body)
		if err != nil {
			write(w, 400, api.Error{Code: "invalid", Message: "The archive is damaged: " + err.Error() + "."})
			return
		}
		n.mu.Lock()
		n.worlds[r.PathValue("id")], n.placed[r.PathValue("id")] = got, r.FormValue("import")
		n.mu.Unlock()
		if n.pause != nil {
			n.held <- r.PathValue("id")
			<-n.pause
		}
		write(w, 200, struct{}{})
	})
	return n
}

func (n *node) know(s nodeapi.ServerSpec) {
	if n.heard[s.ID].IsZero() {
		n.heard[s.ID] = time.Now()
	}
	n.specs[s.ID] = s
}

func untar(r io.Reader) (map[string]string, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	got := map[string]string{}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			_, err = io.Copy(io.Discard, zr)
			return got, err
		}
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg || h.Mode&0o111 != 0 {
			return nil, fmt.Errorf("%s is not a plain file", h.Name)
		}
		got[h.Name] = string(b)
	}
}

type versions struct{ problem string }

func (v versions) targets(context.Context, string) []api.WorldTarget {
	return []api.WorldTarget{{TemplateID: paper, Problem: v.problem}, {TemplateID: vanilla}}
}

type accounts struct{ *store.Store }

// Refresh is as in internal/panel/auth.
func (s accounts) Refresh(ctx context.Context, a core.Actor) (core.Actor, error) {
	u, err := s.GetUser(ctx, a.UserID)
	if err != nil || u.Suspended {
		return core.Actor{}, httpx.Unauthorized()
	}
	a.Admin = u.Admin()
	return a, nil
}

// events remembers what was recorded about servers.
type events struct {
	mu   sync.Mutex
	list []string
}

func (e *events) Record(_ context.Context, a core.Actor, event string, _ *core.ServerRef, _ map[string]any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, a.Name+" "+event)
}

type recorder struct{}

func (recorder) Record(context.Context, core.Actor, string, *core.ServerRef, map[string]any) {}

type router struct {
	*http.ServeMux
	e *env
}

// Handle lets the request say who sends it.
func (r router) Handle(pattern string, h http.Handler) {
	r.ServeMux.HandleFunc(pattern, func(w http.ResponseWriter, req *http.Request) {
		a := r.e.admin
		if req.Header.Get("As") == "friend" {
			a = r.e.friend
		}
		h.ServeHTTP(w, req.WithContext(core.WithActor(req.Context(), a)))
	})
}

type env struct {
	*testing.T
	dir           string
	node          *node
	offline       bool // the next boot finds the node away
	st            *store.Store
	s             *Service
	srvs          *servers.Service
	events        *events
	http          *httptest.Server
	admin, friend core.Actor
	stop          func()
}

func start(t *testing.T) *env {
	e := &env{T: t, dir: t.TempDir(), node: newNode()}
	e.boot()
	t.Cleanup(func() { e.stop() })
	e.people()
	return e
}

func (e *env) people() {
	t := e.T
	for name, role := range map[string]string{"root": "admin", "friend": "user"} {
		u, err := auth.CreateUser(t.Context(), e.st, api.CreateUserRequest{Username: name, Email: name + "@example.com", Password: "only for this test", Role: role})
		if err != nil {
			t.Fatal(err)
		}
		a := core.Actor{UserID: u.ID, Name: name, Admin: role == "admin"}
		if a.Admin {
			e.admin = a
		} else {
			e.friend = a
		}
	}
}

func (e *env) boot() {
	e.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	st, err := store.Open(ctx, filepath.Join(e.dir, "gapura.db"))
	if err != nil {
		e.Fatal(err)
	}
	e.st = st
	ns := nodes.New(ctx, st, nil, recorder{}, "")
	e.events = &events{}
	srvs := servers.New(ctx, servers.Options{Store: st, Nodes: ns, Recorder: e.events, Templates: templates.New(st, recorder{}), Storage: storage.New(st, nil, recorder{})})
	n, err := ns.EnsureLocal(ctx, "192.0.2.1", "")
	if err != nil {
		e.Fatal(err)
	}
	e.s = New(ctx, Options{Dir: filepath.Join(e.dir, "worlds"), Store: st, Recorder: recorder{}, Servers: srvs, Accounts: accounts{st}})
	e.s.catalog, e.s.poll, e.s.retry, e.s.keepFree = versions{}, time.Millisecond, 20*time.Millisecond, 0
	e.srvs = srvs
	mux := http.NewServeMux()
	e.s.Routes(router{mux, e})
	srvs.Routes(router{mux, e})
	e.http = httptest.NewServer(mux)
	var wg sync.WaitGroup
	if !e.offline {
		wg.Go(func() { ns.RunLocal(ctx, n.ID, e.node) })
	}
	wg.Go(func() { e.s.Run(ctx) })
	e.stop = sync.OnceFunc(func() {
		cancel()
		wg.Wait()
		e.http.CloseClientConnections()
		e.http.Close()
		st.Close()
	})
	if !e.offline {
		e.eventually("the node is online", func() bool { return ns.Online(n.ID) })
	}
}

func (e *env) eventually(what string, ok func() bool) {
	e.Helper()
	for range 1000 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	e.Fatalf("timed out waiting: %s", what)
}

func (e *env) do(as, method, path string, body any, out any) (int, api.Error) {
	e.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case io.Reader:
		r = b
	case []byte:
		r = bytes.NewReader(b)
	default:
		j, _ := json.Marshal(b)
		r = bytes.NewReader(j)
	}
	req, err := http.NewRequest(method, e.http.URL+path, r)
	if err != nil {
		e.Fatal(err)
	}
	req.Header.Set("As", as)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, api.Error{Message: err.Error()}
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var fail api.Error
	if res.StatusCode >= 400 {
		json.Unmarshal(b, &fail)
	} else if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			e.Fatalf("%v in %s", err, b)
		}
	}
	return res.StatusCode, fail
}

func (e *env) must(status int, method, path string, body, out any) api.Error {
	e.Helper()
	got, fail := e.do("root", method, path, body, out)
	if got != status {
		e.Fatalf("%s %s: %d %+v, want %d", method, path, got, fail, status)
	}
	return fail
}

func (e *env) world() (w api.World) {
	e.Helper()
	e.must(200, "GET", "/api/world", nil, &w)
	return w
}

func (e *env) servers() int {
	e.Helper()
	list, err := e.st.ListServers(e.Context(), "", true)
	if err != nil {
		e.Fatal(err)
	}
	return len(list)
}

// wish is about the world that is there now.
func (e *env) wish(templateID string) api.BringWorldRequest {
	return api.BringWorldRequest{Revision: e.world().Revision, Server: api.CreateServerRequest{Name: "Ours", TemplateID: templateID, Limits: template.Limits{MemoryMB: 1024},
		// A lie about the version, which the world decides.
		Variables: map[string]string{"EULA": "true", "VERSION": "latest", "JAVA_VERSION": "25"}, StartAfterInstall: true}}
}

// onDisk lists the uploads.
func (e *env) onDisk() (names []string) {
	filepath.Walk(filepath.Join(e.dir, "worlds"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			names = append(names, info.Name())
		}
		return nil
	})
	return names
}

func TestBringAWorld(t *testing.T) {
	e := start(t)
	if w := e.world(); w.State != "none" || w.MaxBytes == 0 {
		t.Fatalf("%+v", w)
	}
	e.must(409, "POST", "/api/world/server", e.wish(vanilla), nil)
	var w api.World
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld(), files("Home/datapacks/fun.zip")), &w)
	if w.State != "ready" || w.Preview.Version != "1.21.11" || w.ExpiresAt == nil || e.servers() != 0 {
		t.Fatalf("%+v", w)
	}
	// What a person has to agree to or get right, all at once.
	bad := e.wish(vanilla)
	bad.Server.Name, bad.Server.Variables["EULA"], bad.Server.Limits.DiskMB = "", "false", 100
	got := e.must(400, "POST", "/api/world/server", bad, nil)
	for _, f := range []string{"name", "variables.EULA", "limits.disk_mb", "accept_data_packs"} {
		if got.Fields[f] == "" {
			t.Errorf("nothing about %s: %+v", f, got)
		}
	}
	e.must(400, "POST", "/api/world/server", e.wish("generic"), nil)
	if e.servers() != 0 {
		t.Fatal("a refused request made a server")
	}
	good := e.wish(vanilla)
	good.AcceptDataPacks = true
	e.must(202, "POST", "/api/world/server", good, nil)
	e.eventually("done", func() bool { w = e.world(); return w.State == "done" || w.Error != "" })
	if w.Error != "" || w.ServerID == "" || w.Preview != nil {
		t.Fatalf("%+v", w)
	}
	spec := e.node.specs[w.ServerID]
	if spec.Suspended || spec.Variables["VERSION"] != "1.21.11" || spec.Variables["JAVA_VERSION"] != "21" || spec.Start != spec.Template.Start {
		t.Errorf("%+v", spec)
	}
	if got := e.node.worlds[w.ServerID]; got["world/DIM-1/region/r.0.0.mca"] != "content of Home/DIM-1/region/r.0.0.mca" || got["world/datapacks/fun.zip"] == "" || len(got) != 10 {
		t.Errorf("%v", got)
	}
	if len(e.node.started) != 1 {
		t.Errorf("started %v", e.node.started)
	}
	if left := e.onDisk(); len(left) != 1 || left[0] != jsonName {
		t.Errorf("the zip is still there: %v", left)
	}
	e.must(200, "PATCH", "/api/servers/"+w.ServerID, map[string]any{"name": "Yours"}, nil)
}

// A broken, too large, linking or modded archive is refused, and nothing
// changes on any server.
func TestRefusedUploadsChangeNothing(t *testing.T) {
	e := start(t)
	e.s.maxZip = 1 << 20
	if status, got := e.do("root", "PUT", "/api/world", io.MultiReader(strings.NewReader("PK")), nil); status != 411 {
		t.Errorf("without a size: %d %+v", status, got)
	}
	noise := bytes.Repeat([]byte("0123456789abcdef"), 100_000)
	for name, c := range map[string]struct {
		body io.Reader
		want string
	}{
		"broken":    {bytes.NewReader(zipped(t, oldWorld())[:1000]), "not a zip"},
		"too large": {bytes.NewReader(noise), "too large"},
		"linking":   {bytes.NewReader(zipped(t, oldWorld(), []file{{"Home/region/r.9.9.mca", "/etc/passwd", os.ModeSymlink | 0o777}})), "contains a link"},
		"modded":    {bytes.NewReader(zipped(t, oldWorld(), files("mods/create.jar"))), "needs mods"},
	} {
		status, got := e.do("root", "PUT", "/api/world", c.body, nil)
		if status != 400 || !strings.Contains(got.Message, c.want) {
			t.Errorf("%s: %d %+v", name, status, got)
		}
		if w := e.world(); w.State != "none" || e.servers() != 0 || len(e.onDisk()) != 0 {
			t.Errorf("%s: %+v, %d servers, %v", name, w, e.servers(), e.onDisk())
		}
	}
	// Damage that only shows when everything is read comes before the server too.
	b := zipped(t, oldWorld())
	b[bytes.Index(b, []byte("Home/region/r.0.0.mca"))+25] ^= 0xFF
	e.must(200, "PUT", "/api/world", b, nil)
	e.must(202, "POST", "/api/world/server", e.wish(vanilla), nil)
	e.eventually("refused", func() bool { return e.world().State == "ready" })
	if w := e.world(); !strings.Contains(w.Error, "damaged") || len(e.node.specs) != 0 || e.servers() != 0 {
		t.Errorf("%+v", w)
	}
}

func TestVersionsWithoutAServer(t *testing.T) {
	e := start(t)
	e.s.catalog = versions{"There is no stable Paper for Minecraft 1.21.11."}
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
	if got := e.must(409, "POST", "/api/world/server", e.wish(paper), nil); !strings.Contains(got.Message, "no stable Paper") {
		t.Errorf("%+v", got)
	}
	e.must(202, "POST", "/api/world/server", e.wish(vanilla), nil)
	e.eventually("done", func() bool { return e.world().State == "done" })
}

// Interrupting at any point leaves no server that could be started.
func TestInterrupted(t *testing.T) {
	for _, step := range []string{"installing", "copying"} {
		for _, how := range []string{"cancelled", "panel restarted", "panel killed"} {
			t.Run(step+" "+how, func(t *testing.T) {
				e := start(t)
				e.node.hold = step
				e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
				e.must(202, "POST", "/api/world/server", e.wish(vanilla), nil)
				id := <-e.node.held
				var d api.ServerDetail
				e.must(200, "GET", "/api/servers/"+id, nil, &d)
				if d.State != "installing" || d.Suspended || !e.node.specs[id].Suspended {
					t.Errorf("people see %s, suspended %v; the node got %v", d.State, d.Suspended, e.node.specs[id].Suspended)
				}
				for path, body := range map[string]any{"/power": api.PowerRequest{Action: "start"}, "/reinstall": api.ReinstallRequest{}} {
					e.must(409, "POST", "/api/servers/"+id+path, body, nil)
				}
				e.must(409, "PATCH", "/api/servers/"+id, map[string]any{"suspended": false}, nil)
				e.must(409, "POST", "/api/world/server", e.wish(vanilla), nil)
				e.must(409, "PUT", "/api/world", zipped(t, oldWorld()), nil)

				switch how {
				case "cancelled":
					e.must(204, "DELETE", "/api/world?revision="+e.world().Revision, nil, nil)
				case "panel restarted":
					e.stop()
					e.node.hold = ""
					e.boot()
				case "panel killed": // nothing of what it does at the end happened
					dir := filepath.Join(e.dir, "worlds", e.admin.UserID)
					before, err := os.ReadFile(filepath.Join(dir, jsonName))
					if err != nil {
						t.Fatal(err)
					}
					e.stop()
					os.WriteFile(filepath.Join(dir, jsonName), before, 0o600)
					e.node.hold = ""
					e.boot()
				}
				e.eventually("the server is gone", func() bool { return e.servers() == 0 })
				e.eventually("the world is ready again", func() bool { w := e.world(); return w.State == "ready" && w.Error != "" })
				if how == "cancelled" && len(e.node.specs) != 0 {
					t.Error("the node still has it")
				}
				if len(e.node.started) != 0 {
					t.Error("it was started")
				}
				e.node.hold = ""
				e.must(202, "POST", "/api/world/server", e.wish(vanilla), nil) // from the zip that was kept
				e.eventually("done", func() bool { return e.world().State == "done" })
			})
		}
	}
}

// complete brings a world and returns the server and the id of the import.
func (e *env) complete(start bool) (id, importID string) {
	e.Helper()
	e.must(200, "PUT", "/api/world", zipped(e.T, oldWorld()), nil)
	r := e.wish(vanilla)
	r.Server.StartAfterInstall = start
	e.must(202, "POST", "/api/world/server", r, nil)
	e.eventually("done", func() bool { return e.world().State == "done" })
	id = e.world().ServerID
	return id, e.node.placed[id]
}

// past puts the panel back to where it was during the import: always the
// database, and with a note the files of the panel as well.
func (e *env) past(id, importID string, note *saved) {
	e.Helper()
	e.stop()
	st, err := store.Open(context.Background(), filepath.Join(e.dir, "gapura.db"))
	if err != nil {
		e.Fatal(err)
	}
	if _, err := st.W.Exec("UPDATE servers SET world_import = ?, suspended = 1 WHERE id = ?", importID, id); err != nil {
		e.Fatal(err)
	}
	st.Close()
	dir := filepath.Join(e.dir, "worlds", e.admin.UserID)
	os.RemoveAll(dir)
	if note != nil {
		os.MkdirAll(dir, 0o700)
		b, _ := json.Marshal(note)
		os.WriteFile(filepath.Join(dir, jsonName), b, 0o600)
	}
	e.boot()
}

func (e *env) invite(id string) (i api.Invite) {
	e.Helper()
	e.must(200, "GET", "/api/servers/"+id+"/invite", nil, &i)
	return i
}

func (e *env) detail(id string) (d api.ServerDetail) {
	e.Helper()
	e.must(200, "GET", "/api/servers/"+id, nil, &d)
	return d
}

func (e *env) note(id, importID string, age time.Duration) *saved {
	return &saved{World: api.World{State: "running", Step: "copying"}, Import: importID, Began: time.Now().Add(-age), ServerID: id, Actor: e.admin}
}

// The panel dies after the last step was saved and before it wrote that down,
// and an admin suspended the server since.
func TestCompleteServerSurvives(t *testing.T) {
	e := start(t)
	id, importID := e.complete(true)
	e.must(200, "PATCH", "/api/servers/"+id, map[string]any{"suspended": true}, nil)
	e.past(id, "", e.note(id, importID, time.Minute))
	e.eventually("done", func() bool { w := e.world(); return w.State == "done" && w.ServerID == id })
	if d := e.detail(id); !d.Suspended || d.State == "installing" || d.WorldWait != "" {
		t.Errorf("%+v", d.Server)
	}
}

// A backup of the panel was made during an import, and is restored when people
// have long been playing.
func TestRestoredPanelKeepsServers(t *testing.T) {
	for name, c := range map[string]struct {
		started, files bool
		age            time.Duration
	}{
		"database, played on": {true, false, 0}, "database, never started": {false, false, 0},
		"all files, played on": {true, true, time.Minute}, "all files, never started": {false, true, time.Minute}, "all files, old": {true, true, 1000 * time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			e := start(t)
			id, importID := e.complete(c.started)
			var n *saved
			if c.files {
				n = e.note(id, importID, c.age)
			}
			e.past(id, importID, n)
			e.eventually("released", func() bool { d := e.detail(id); return d.WorldWait == "" && !d.Suspended })
			e.eventually("the node has heard of it", func() bool { // right after the database
				e.node.mu.Lock()
				defer e.node.mu.Unlock()
				return !e.node.specs[id].Suspended && e.node.worlds[id] != nil
			})
		})
	}
}

// The node cannot tell either: it moved there since, or the node is new. Then
// nothing is deleted, and an admin decides.
func TestInDoubtTheServerStays(t *testing.T) {
	for _, files := range []bool{false, true} {
		for _, old := range []bool{false, true} {
			e := start(t)
			id, importID := e.complete(true)
			e.node.mu.Lock()
			e.node.started, e.node.placed = nil, map[string]string{}
			if !old {
				e.node.heard = map[string]time.Time{} // it hears of it with the next sync
			}
			e.node.mu.Unlock()
			var n *saved
			if files {
				n = e.note(id, importID, map[bool]time.Duration{false: time.Minute, true: 25 * time.Hour}[old])
			} else if old {
				continue // without a note the age means nothing
			}
			e.past(id, importID, n)
			e.eventually("locked for an admin", func() bool { return e.detail(id).WorldWait == "lost" })
			if i := e.invite(id); i.Wait != "world_lost" || i.Address != "" {
				t.Errorf("friends are invited: %+v", i)
			}
			if files {
				if w := e.world(); w.State != "ready" || !strings.Contains(w.Error, "was kept") {
					t.Errorf("%+v", w)
				}
			}
			for _, r := range []struct {
				method, path string
				body         any
			}{{"POST", "/power", api.PowerRequest{Action: "start"}}, {"POST", "/reinstall", api.ReinstallRequest{}}} {
				if got := e.must(409, r.method, "/api/servers/"+id+r.path, r.body, nil); !strings.Contains(got.Message, "release it") || strings.Contains(got.Message, "delete") {
					t.Errorf("%s: %+v", r.path, got)
				}
			}
			if _, err := e.st.UpdateUser(t.Context(), e.friend.UserID, func(u *store.User) error { u.Quota.Servers = 1; return nil }); err != nil {
				t.Fatal(err)
			}
			if _, err := e.st.W.Exec("UPDATE servers SET owner_id = ? WHERE id = ?", e.friend.UserID, id); err != nil {
				t.Fatal(err)
			}
			if status, got := e.do("friend", "PATCH", "/api/servers/"+id, map[string]any{"name": "x"}, nil); status != 409 {
				t.Errorf("its owner changes it: %d %+v", status, got)
			}
			e.must(200, "PATCH", "/api/servers/"+id, map[string]any{"suspended": false}, nil)
			if d := e.detail(id); d.WorldWait != "" || d.Suspended {
				t.Errorf("%+v", d.Server)
			}
			e.must(202, "POST", "/api/servers/"+id+"/power", api.PowerRequest{Action: "start"}, nil)
		}
	}
}

// The world is there and the server never ran. Whether it is released by itself
// depends on the same rights, with a note of the import and without one.
func TestReleaseNeedsTheSameRights(t *testing.T) {
	for _, files := range []bool{false, true} {
		for what, c := range map[string]struct {
			change  func(*store.User)
			release bool
		}{
			"may create":     {func(u *store.User) { u.Quota = api.Quota{Servers: 1} }, true},
			"may not create": {func(u *store.User) { u.Quota = api.Quota{} }, false},
			"suspended":      {func(u *store.User) { u.Quota, u.Suspended = api.Quota{Servers: 1}, true }, false},
		} {
			t.Run(fmt.Sprintf("%s, note %v", what, files), func(t *testing.T) {
				e := start(t)
				id, importID := e.complete(false)
				if _, err := e.st.UpdateUser(t.Context(), e.friend.UserID, func(u *store.User) error { c.change(u); return nil }); err != nil {
					t.Fatal(err)
				}
				if _, err := e.st.W.Exec("UPDATE servers SET owner_id = ? WHERE id = ?", e.friend.UserID, id); err != nil {
					t.Fatal(err)
				}
				var n *saved
				if files {
					n = e.note(id, importID, time.Minute)
					n.Actor = e.friend
				}
				e.past(id, importID, n)
				for e.s.settle(t.Context()) {
					time.Sleep(5 * time.Millisecond)
				}
				if d := e.detail(id); (d.WorldWait == "") != c.release || d.Suspended == c.release {
					t.Errorf("%+v", d.Server)
				}
			})
		}
	}
}

// Suspending a locked server is a decision of its own, which outlives the lock.
func TestAdminSuspendsALostServer(t *testing.T) {
	e := start(t)
	id, importID := e.complete(false)
	e.node.mu.Lock()
	e.node.placed = map[string]string{}
	e.node.mu.Unlock()
	e.past(id, importID, nil)
	e.eventually("locked for an admin", func() bool { return e.detail(id).WorldWait == "lost" })
	e.must(200, "PATCH", "/api/servers/"+id, map[string]any{"suspended": true}, nil)
	if !slices.Contains(e.events.list, "root server.suspend") {
		t.Errorf("recorded: %v", e.events.list)
	}
	e.node.mu.Lock()
	e.node.placed[id] = importID // even if the node knew by now
	e.node.mu.Unlock()
	e.s.settle(t.Context())
	if d := e.detail(id); !d.Suspended || d.WorldWait != "" {
		t.Errorf("%+v", d.Server)
	}
	e.must(200, "PATCH", "/api/servers/"+id, map[string]any{"suspended": false}, nil)
	if d := e.detail(id); d.Suspended {
		t.Errorf("%+v", d.Server)
	}
}

// Nobody has to wait for a node that is away: without the server the upload is free.
func TestDeletingTheServerFreesTheUpload(t *testing.T) {
	e := start(t)
	id, importID := e.complete(false)
	e.offline = true
	e.past(id, importID, e.note(id, importID, time.Minute))
	e.eventually("waiting for the node", func() bool { w := e.world(); return w.Step == "settling" && w.ServerID == id })
	for method, body := range map[string]any{"PUT": zipped(t, oldWorld()), "DELETE": nil} {
		if got := e.must(409, method, "/api/world", body, nil); !strings.Contains(got.Message, "delete it, and you can upload again") {
			t.Errorf("%s: %+v", method, got)
		}
	}
	e.must(204, "DELETE", "/api/servers/"+id, nil, nil)
	e.eventually("free", func() bool { w := e.world(); return w.State == "ready" && w.ServerID == "" })
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
}

// While an import is at work nobody gets around the lock, whichever part of the
// panel they ask.
func TestLockedEverywhere(t *testing.T) {
	e := start(t)
	e.node.hold = "installing"
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
	e.must(202, "POST", "/api/world/server", e.wish(vanilla), nil)
	id := <-e.node.held
	for _, perm := range []string{api.PermConsoleWrite, api.PermPower, api.PermFilesWrite, api.PermBackupsWrite, api.PermSchedulesWrite, api.PermDatabasesWrite, api.PermSettingsWrite} {
		for _, a := range []core.Actor{e.admin, {Name: "schedule: Nightly"}} {
			if _, err := e.srvs.Authorize(t.Context(), a, id, perm); err == nil || !strings.Contains(err.Error(), "still getting its world") {
				t.Errorf("%s for %s: %v", perm, a.Name, err)
			}
		}
	}
	if i := e.invite(id); i.Wait != "world" || i.Address != "" {
		t.Errorf("friends are invited: %+v", i)
	}
	if _, err := e.srvs.Authorize(t.Context(), e.admin, id, api.PermFilesRead); err != nil {
		t.Errorf("reading: %v", err)
	}
	if _, err := e.st.UpdateServer(t.Context(), id, nil, store.Place{Admin: true}, func(s *store.Server) error { s.Suspended = false; return nil }); err != store.ErrAwaitsWorld {
		t.Errorf("released without its world: %v", err)
	}
	e.must(204, "DELETE", "/api/servers/"+id, nil, nil)
}

// Rights count when the work begins and when the server is released, not only
// when somebody asked.
func TestRightsAreAskedAgain(t *testing.T) {
	quota := func(e *env, q api.Quota) {
		if _, err := e.st.UpdateUser(e.Context(), e.friend.UserID, func(u *store.User) error { u.Quota = q; return nil }); err != nil {
			e.Fatal(err)
		}
	}
	for _, step := range []string{"waiting", "copying"} {
		t.Run(step, func(t *testing.T) {
			e := start(t)
			quota(e, api.Quota{Servers: 1})
			var w api.World
			e.do("friend", "PUT", "/api/world", zipped(t, oldWorld()), &w)
			r := e.wish(vanilla)
			r.Revision = w.Revision
			if step == "waiting" {
				e.s.turn <- struct{}{}
			} else {
				e.node.pause = make(chan struct{})
			}
			if status, got := e.do("friend", "POST", "/api/world/server", r, nil); status != 202 {
				t.Fatalf("%d %+v", status, got)
			}
			if step == "copying" {
				<-e.node.held
			}
			quota(e, api.Quota{})
			if step == "waiting" {
				<-e.s.turn
			} else {
				close(e.node.pause)
			}
			e.eventually("refused", func() bool { e.do("friend", "GET", "/api/world", nil, &w); return w.State == "ready" && w.Error != "" })
			if !strings.Contains(w.Error, "may not create servers any more") || e.servers() != 0 {
				t.Errorf("%+v, %d servers", w, e.servers())
			}
		})
	}
}

func TestOldNodeIsToldFirst(t *testing.T) {
	e := &env{T: t, dir: t.TempDir(), node: newNode()}
	e.node.old = true
	e.boot()
	t.Cleanup(func() { e.stop() })
	e.people()
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
	if got := e.must(409, "POST", "/api/world/server", e.wish(vanilla), nil); !strings.Contains(got.Message, "too old") || e.servers() != 0 {
		t.Errorf("%+v", got)
	}
}

func TestDeletedByHandMeanwhile(t *testing.T) {
	for _, step := range []string{"installing", "copying"} {
		t.Run(step, func(t *testing.T) { deletedByHand(t, step) })
	}
}

func deletedByHand(t *testing.T, step string) {
	e := start(t)
	e.node.hold = step
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
	e.must(202, "POST", "/api/world/server", e.wish(vanilla), nil)
	e.must(204, "DELETE", "/api/servers/"+<-e.node.held, nil, nil)
	e.eventually("it ends", func() bool {
		w := e.world()
		return w.State == "ready" && strings.Contains(w.Error, "deleted meanwhile")
	})
}

// Two tabs: what was agreed to in one is not what the other uploaded.
func TestConsentIsForOneUpload(t *testing.T) {
	e := start(t)
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
	seen := e.wish(vanilla)
	seen.AcceptDataPacks = true
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld(), files("Home/datapacks/evil.zip")), nil)
	none := seen
	none.Revision = ""
	for _, r := range []api.BringWorldRequest{seen, none} {
		if got := e.must(409, "POST", "/api/world/server", r, nil); !strings.Contains(got.Message, "not the world you looked at") {
			t.Errorf("%+v", got)
		}
	}
	if w := e.world(); w.State != "ready" || w.Revision == seen.Revision || e.servers() != 0 {
		t.Errorf("%+v", w)
	}
}

func TestUploadsShareTheDisk(t *testing.T) {
	e := start(t)
	if _, err := e.st.UpdateUser(t.Context(), e.friend.UserID, func(u *store.User) error { u.Quota = api.Quota{Servers: 2}; return nil }); err != nil {
		t.Fatal(err)
	}
	e.s.keepFree = 100 << 20
	e.s.free = func(string) (int64, error) { return 300 << 20, nil } // so 100 MB for uploads
	if w := e.world(); w.MaxBytes != 100<<20 {
		t.Errorf("room for %d MB", w.MaxBytes>>20)
	}
	// Either fits alone.
	first, one := e.slow("root", 60<<20)
	e.eventually("the first arrives", func() bool { return len(e.onDisk()) == 1 })
	body := struct{ io.Reader }{io.LimitReader(neverEnding{}, 60<<20)}
	req, _ := http.NewRequest("PUT", e.http.URL+"/api/world", body)
	req.ContentLength = 60 << 20
	req.Header.Set("As", "friend")
	req.Header.Set("Expect", "100-continue") // the answer comes before the body
	c := http.Client{Transport: &http.Transport{ExpectContinueTimeout: time.Minute}}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 409 || !strings.Contains(string(b), "has 60 MB, and the panel has room for 40 MB") {
		t.Errorf("%d %s", res.StatusCode, b)
	}
	var w api.World
	if e.do("friend", "GET", "/api/world", nil, &w); w.MaxBytes>>20 != 40 {
		t.Errorf("a friend has room for %d MB", w.MaxBytes>>20)
	}
	first.CloseWithError(io.ErrUnexpectedEOF)
	<-one
	e.eventually("the room is free again", func() bool { return e.world().MaxBytes == 100<<20 })

	// The quota for servers counts for uploads as well.
	if _, err := e.st.UpdateUser(t.Context(), e.friend.UserID, func(u *store.User) error { u.Quota = api.Quota{Servers: 2, DiskMB: 30}; return nil }); err != nil {
		t.Fatal(err)
	}
	if e.do("friend", "GET", "/api/world", nil, &w); w.MaxBytes != 30<<20 {
		t.Errorf("with a quota of 30 MB there is room for %d MB", w.MaxBytes>>20)
	}

	// The unpacked world needs its room beside the zip: here it is on the same disk.
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
	if got := e.must(409, "POST", "/api/world/server", e.wish(vanilla), nil); !strings.Contains(got.Message, "there is room for 200 MB") {
		t.Errorf("%+v", got)
	}
	e.s.free = func(string) (int64, error) { return 5 << 30, nil }
	e.must(202, "POST", "/api/world/server", e.wish(vanilla), nil)
	e.eventually("done", func() bool { return e.world().State == "done" })
	e.s.mu.Lock()
	defer e.s.mu.Unlock()
	if e.s.unpacking != 0 {
		t.Errorf("%d bytes stay reserved", e.s.unpacking)
	}
}

// Somebody uploads while a world is unpacked. Each fits alone, both do not.
func TestUploadAndUnpackingAtOnce(t *testing.T) {
	const mb = 1 << 20
	s := &Service{maxZip: maxZip, keepFree: 100 * mb, slots: map[string]*slot{}}
	s.free = func(string) (int64, error) { return (100 + 1000) * mb, nil }
	for _, user := range []string{"a", "b", "c", "d"} {
		s.slots[user] = &slot{dir: filepath.Join(t.TempDir(), user)}
	}
	check := func(what string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		sum := s.unpacking
		for _, sl := range s.slots {
			sum += sl.held.Load()
		}
		if sum > 1000*mb {
			t.Errorf("after %s %d MB are promised of 1000", what, sum/mb)
		}
	}
	var uploads, worlds atomic.Int64
	var wg sync.WaitGroup
	for _, sl := range s.slots {
		wg.Go(func() {
			for range 5000 {
				if s.reserve(sl, 400*mb) == nil {
					uploads.Add(1)
					check("an upload")
					s.clear(sl)
				}
			}
		})
	}
	for range 2 {
		wg.Go(func() {
			for range 5000 {
				p := &promise{s: s, size: 300 * mb, need: serverRoom(300 * mb)} // 812 MB
				if p.take() == nil {
					worlds.Add(1)
					check("unpacking")
				}
				p.release()
			}
		})
	}
	wg.Wait()
	if uploads.Load() == 0 || worlds.Load() == 0 {
		t.Errorf("%d uploads and %d worlds had room", uploads.Load(), worlds.Load())
	}
	for _, sl := range s.slots {
		if s.unpacking != 0 || sl.held.Load() != 0 || sl.written.Load() != 0 {
			t.Errorf("%d, %d and %d bytes stay reserved", s.unpacking, sl.held.Load(), sl.written.Load())
		}
	}
}

// What one person gives back is never counted twice while another asks.
func TestRoomWhileAZipIsDeleted(t *testing.T) {
	const mb = 1 << 20
	s := &Service{maxZip: maxZip, slots: map[string]*slot{"a": {}, "b": {}}}
	var used atomic.Int64 // of a disk of 1000 MB
	s.free = func(string) (int64, error) { return 1000*mb - used.Load(), nil }
	a, b := s.slots["a"], s.slots["b"]
	for range 2000 {
		a.held.Store(400 * mb)
		var wg sync.WaitGroup
		wg.Go(func() {
			for range 4 {
				used.Add(100 * mb)
				a.written.Add(100 * mb)
			}
			s.giveBack(a, 0, func() error { used.Add(-400 * mb); return nil })
		})
		wg.Go(func() {
			for range 8 {
				s.mu.Lock()
				room, _ := s.room(b)
				fits := s.fits(1001 * mb)
				s.mu.Unlock()
				if room > 500*mb || fits == nil {
					t.Errorf("room for %d MB on a disk of 1000, %v", room/mb, fits)
				}
			}
		})
		wg.Wait()
	}
}

func TestPromiseIsGivenBackSlowly(t *testing.T) {
	const mb = 1 << 20
	s := &Service{free: func(string) (int64, error) { return 10000 * mb, nil }}
	p := &promise{s: s, size: 1000 * mb, need: serverRoom(1000 * mb)}
	p.progress(5) // on another disk nothing is reserved
	p.sent = 0
	if err := p.take(); err != nil || s.unpacking != 1512*mb {
		t.Fatal(err, s.unpacking/mb)
	}
	for _, c := range []struct{ sent, left int64 }{{50, 1512}, {50, 1476}, {900, 576}, {500, 576}} {
		if p.progress(c.sent * mb); s.unpacking != c.left*mb {
			t.Errorf("%d MB are reserved, want %d", s.unpacking/mb, c.left)
		}
	}
	p.release()
	p.release()
	if s.unpacking != 0 {
		t.Errorf("%d bytes stay", s.unpacking)
	}
}

// However an import ends, it gives back what it had reserved, and its turn.
func TestReservationsEnd(t *testing.T) {
	for how, c := range map[string]func(e *env){
		"installation failed": func(e *env) { e.node.refuse = "no" },
		"cancelled":           func(e *env) { e.node.hold = "copying" },
		"deleted by hand":     func(e *env) { e.node.hold = "copying" },
		"no room any more": func(e *env) {
			// Enough when asked, and not when it begins.
			e.s.free = func(string) (int64, error) { return int64(5-5*min(1, e.servers())) << 30, nil }
		},
		"done": func(*env) {},
	} {
		t.Run(how, func(t *testing.T) {
			e := start(t)
			e.s.free = func(string) (int64, error) { return 5 << 30, nil }
			e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
			c(e)
			e.must(202, "POST", "/api/world/server", e.wish(vanilla), nil)
			if e.node.hold != "" {
				id := <-e.node.held
				e.s.mu.Lock()
				if e.s.unpacking < serverMB<<20 {
					t.Errorf("only %d bytes are reserved", e.s.unpacking)
				}
				e.s.mu.Unlock()
				if how == "cancelled" {
					e.must(204, "DELETE", "/api/world?revision="+e.world().Revision, nil, nil)
				} else {
					e.must(204, "DELETE", "/api/servers/"+id, nil, nil)
				}
			}
			var w api.World
			e.eventually("it ends", func() bool { w = e.world(); return w.State == "done" || w.State == "ready" })
			if (w.State == "done") != (how == "done") {
				t.Errorf("%+v", w)
			}
			e.s.mu.Lock()
			defer e.s.mu.Unlock()
			sl := e.s.slots[e.admin.UserID]
			size := sl.written.Load()
			if e.s.unpacking != 0 || len(e.s.turn) != 0 || sl.held.Load() != size || (size == 0) != (how == "done") {
				t.Errorf("unpacking %d, turns %d, held %d, written %d", e.s.unpacking, len(e.s.turn), sl.held.Load(), size)
			}
		})
	}
}

// An old page may not delete what it has never shown.
func TestDeletingNamesTheUpload(t *testing.T) {
	e := start(t)
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
	old := e.world().Revision
	e.must(200, "PUT", "/api/world", zipped(t, newWorld()), nil)
	now := e.world().Revision
	for _, seen := range []string{old, ""} {
		if got := e.must(409, "DELETE", "/api/world?revision="+seen, nil, nil); !strings.Contains(got.Message, "nothing was deleted") {
			t.Errorf("%+v", got)
		}
	}
	if w := e.world(); w.Revision != now {
		t.Fatalf("%+v", w)
	}
	w, done := e.slow("root", 1000)
	e.eventually("another arrives", func() bool { return e.world().State == "none" })
	e.must(409, "DELETE", "/api/world?revision="+now, nil, nil)
	e.must(204, "DELETE", "/api/world", nil, nil) // whose page knows that one arrives
	w.Close()
	<-done
	e.must(204, "DELETE", "/api/world?revision="+now, nil, nil) // gone already
}

type neverEnding struct{}

func (neverEnding) Read(p []byte) (int, error) { return len(p), nil }

func TestOneWorldAtATime(t *testing.T) {
	e := start(t)
	if _, err := e.st.UpdateUser(t.Context(), e.friend.UserID, func(u *store.User) error { u.Quota = api.Quota{Servers: 2}; return nil }); err != nil {
		t.Fatal(err)
	}
	e.node.hold = "copying"
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
	e.must(202, "POST", "/api/world/server", e.wish(vanilla), nil)
	<-e.node.held
	var w api.World
	e.do("friend", "PUT", "/api/world", zipped(t, newWorld()), &w)
	second := e.wish(vanilla)
	second.Revision = w.Revision
	if status, got := e.do("friend", "POST", "/api/world/server", second, nil); status != 202 {
		t.Fatalf("%d %+v", status, got)
	}
	time.Sleep(50 * time.Millisecond)
	if e.do("friend", "GET", "/api/world", nil, &w); w.Step != "waiting" || e.servers() != 1 {
		t.Errorf("%+v, %d servers", w, e.servers())
	}
	e.node.mu.Lock()
	e.node.hold = ""
	e.node.mu.Unlock()
	e.must(204, "DELETE", "/api/world?revision="+e.world().Revision, nil, nil)
	e.eventually("the second is done", func() bool { e.do("friend", "GET", "/api/world", nil, &w); return w.State == "done" })
}

func TestFailedInstallation(t *testing.T) {
	e := start(t)
	e.node.refuse = "Mojang offers no server for Minecraft 1.21.11."
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
	e.must(202, "POST", "/api/world/server", e.wish(vanilla), nil)
	e.eventually("failed", func() bool { return e.world().Error != "" })
	if w := e.world(); !strings.Contains(w.Error, "Mojang offers no server") || e.servers() != 0 {
		t.Errorf("%+v", w)
	}
}

func TestWhoMayUpload(t *testing.T) {
	e := start(t)
	if status, got := e.do("friend", "PUT", "/api/world", zipped(t, oldWorld()), nil); status != 403 {
		t.Errorf("%d %+v", status, got)
	}
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil)
	var w api.World
	if e.do("friend", "GET", "/api/world", nil, &w); w.State != "none" {
		t.Errorf("a friend sees the world of somebody else: %+v", w)
	}
	// Quotas count as always.
	if _, err := e.st.UpdateUser(t.Context(), e.friend.UserID, func(u *store.User) error { u.Quota = api.Quota{Servers: 1, MemoryMB: 512}; return nil }); err != nil {
		t.Fatal(err)
	}
	if status, got := e.do("friend", "PUT", "/api/world", zipped(t, oldWorld()), nil); status != 200 {
		t.Fatalf("%d %+v", status, got)
	}
	e.do("friend", "GET", "/api/world", nil, &w)
	mine := e.wish(vanilla)
	mine.Revision = w.Revision
	if status, got := e.do("friend", "POST", "/api/world/server", mine, nil); status != 202 {
		t.Fatalf("%d %+v", status, got)
	}
	e.eventually("refused", func() bool { e.do("friend", "GET", "/api/world", nil, &w); return w.Error != "" })
	if !strings.Contains(w.Error, "quota") || e.servers() != 0 {
		t.Errorf("%+v", w)
	}
	other := mine
	other.Server.OwnerID = e.admin.UserID
	if status, _ := e.do("friend", "POST", "/api/world/server", other, nil); status != 403 {
		t.Errorf("a friend makes servers for others: %d", status)
	}
}

// slow begins an upload of that size and sends only a few bytes of it.
func (e *env) slow(as string, size int64) (w *io.PipeWriter, done chan int) {
	r, w := io.Pipe()
	done = make(chan int, 1)
	req, _ := http.NewRequest("PUT", e.http.URL+"/api/world", r)
	req.ContentLength = size
	req.Header.Set("As", as)
	go func() {
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			done <- 0
			return
		}
		res.Body.Close()
		done <- res.StatusCode
	}()
	w.Write([]byte("PK\x03\x04 the line is slow"))
	return w, done
}

func TestUploadsGiveWayAndExpire(t *testing.T) {
	e := start(t)
	w, first := e.slow("root", 1000)
	e.eventually("the first arrives", func() bool { return len(e.onDisk()) == 1 })
	e.must(200, "PUT", "/api/world", zipped(t, oldWorld()), nil) // from the next try
	w.Close()
	<-first
	if got := e.world(); got.State != "ready" {
		t.Errorf("%+v", got)
	}
	sl := e.s.slot(e.admin.UserID)
	sl.mu.Lock()
	past := time.Now().Add(-time.Minute)
	sl.saved.World.ExpiresAt = &past
	sl.mu.Unlock()
	e.s.settle(t.Context())
	if got := e.world(); got.State != "none" || len(e.onDisk()) != 0 {
		t.Errorf("%+v %v", got, e.onDisk())
	}
}
