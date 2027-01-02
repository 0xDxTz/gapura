package imports

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/auth"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/imports/importtest"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/servers"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/panel/templates"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	os.Exit(m.Run())
}

var flavours = []string{importtest.Pterodactyl1, importtest.Pterodactyl2, importtest.Pelican}

// node is just enough of a node to receive servers. The run of the real binary
// in cmd/gapura covers the real one.
type node struct {
	*http.ServeMux
	dir      string
	mu       sync.Mutex
	specs    map[string]nodeapi.ServerSpec
	scripts  map[string]string // the install script at the last installation
	events   chan nodeapi.Event
	fail     string // install error
	script   string // the same, but only when there is a script to run
	hold     bool   // installations do not end
	unpacked int
}

func newNode(dir string) *node {
	n := &node{ServeMux: http.NewServeMux(), dir: dir, specs: map[string]nodeapi.ServerSpec{}, scripts: map[string]string{}, events: make(chan nodeapi.Event, 100)}
	write := func(w http.ResponseWriter, status int, v any) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(v)
	}
	n.HandleFunc("GET /v1/info", func(w http.ResponseWriter, r *http.Request) {
		write(w, 200, nodeapi.Info{Info: api.NodeInfo{Version: "dev", MemoryMB: 16384, Isolation: "none"}})
	})
	n.HandleFunc("POST /v1/sync", func(w http.ResponseWriter, r *http.Request) {
		var res nodeapi.SyncResponse
		n.mu.Lock()
		for id := range n.specs {
			if n.hold {
				res.Servers = append(res.Servers, nodeapi.ServerStatus{ID: id, State: "installing"})
			}
		}
		n.mu.Unlock()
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
		n.specs[s.ID] = s
		n.mu.Unlock()
		os.MkdirAll(filepath.Join(dir, s.ID), 0o755)
		write(w, 200, nodeapi.ServerStatus{ID: s.ID, State: "offline"})
	})
	n.HandleFunc("POST /v1/servers/{id}/install", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		n.mu.Lock()
		script := n.specs[id].Template.Install.Script
		n.scripts[id] = script
		st := nodeapi.ServerStatus{ID: id, State: "offline"}
		if n.fail != "" {
			st.State, st.InstallError = "install_failed", n.fail
		} else if n.script != "" && script != "" {
			st.State, st.InstallError = "install_failed", n.script
		} else if n.hold {
			st.State = "installing"
		}
		n.mu.Unlock()
		if script != "" { // an empty one makes nothing
			os.WriteFile(filepath.Join(dir, id, "server.jar"), []byte("fresh from the installer"), 0o644)
		}
		w.WriteHeader(202)
		n.events <- nodeapi.Event{Type: "state", ServerID: id, Status: &st}
	})
	n.HandleFunc("POST /v1/servers/{id}/files/unpack", func(w http.ResponseWriter, r *http.Request) {
		if err := untar(filepath.Join(dir, r.PathValue("id")), r.Body); err != nil {
			write(w, 400, api.Error{Code: "invalid", Message: "The archive is damaged: " + err.Error() + "."})
			return
		}
		n.mu.Lock()
		n.unpacked++
		n.mu.Unlock()
		write(w, 200, nodeapi.UnpackResult{DroppedLinks: []string{}})
	})
	n.HandleFunc("GET /v1/servers/{id}/files/content", func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Join(dir, r.PathValue("id"), r.URL.Query().Get("path"))
		b, err := os.ReadFile(path)
		if info, serr := os.Stat(path); serr == nil && info.IsDir() {
			w.Write([]byte("\x1f\x8b an archive of the folder"))
			return
		}
		if err != nil {
			write(w, 404, api.Error{Code: "not_found", Message: "It does not exist."})
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
	})
	n.HandleFunc("POST /v1/servers/{id}/files/ops", func(w http.ResponseWriter, r *http.Request) {
		var op api.FileOp
		json.NewDecoder(r.Body).Decode(&op)
		if op.Op != "delete" {
			write(w, 404, api.Error{Code: "not_found", Message: "It does not exist."})
			return
		}
		for _, p := range op.Paths {
			if _, err := os.Lstat(filepath.Join(dir, r.PathValue("id"), p)); err != nil {
				write(w, 404, api.Error{Code: "not_found", Message: "It does not exist."})
				return
			}
			os.RemoveAll(filepath.Join(dir, r.PathValue("id"), p))
		}
		w.WriteHeader(204)
	})
	n.HandleFunc("PUT /v1/servers/{id}/files/content", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		os.WriteFile(filepath.Join(dir, r.PathValue("id"), r.URL.Query().Get("path")), b, 0o644)
		write(w, 200, api.FileEntry{})
	})
	return n
}

func untar(dir string, r io.Reader) error {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			_, err = io.Copy(io.Discard, zr)
			return err
		}
		if err != nil {
			return err
		}
		path := filepath.Join(dir, h.Name)
		if h.Typeflag == tar.TypeDir {
			os.MkdirAll(path, 0o755)
			continue
		}
		if h.Typeflag == tar.TypeSymlink {
			if filepath.IsLocal(h.Linkname) { // else it is dropped
				os.Symlink(h.Linkname, path)
			}
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.RemoveAll(path) // a folder or a link of an earlier try
		os.WriteFile(path, b, 0o644)
	}
}

type recorder struct {
	mu     sync.Mutex
	events []string
	data   []map[string]any
}

func (r *recorder) Record(_ context.Context, a core.Actor, event string, _ *core.ServerRef, data map[string]any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events, r.data = append(r.events, event), append(r.data, data)
}

func (r *recorder) text() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, _ := json.Marshal(r.data)
	return string(b)
}

type router struct{ *http.ServeMux }

type env struct {
	*testing.T
	old   *importtest.Panel
	st    *store.Store
	rec   *recorder
	node  *node
	admin core.Actor
	dir   string
	s     *Service
	mux   *http.ServeMux
	stop  func()
}

func start(t *testing.T, flavour string) *env {
	t.Helper()
	e := &env{T: t, old: importtest.New(t, flavour), rec: &recorder{}, dir: t.TempDir()}
	e.node = newNode(filepath.Join(e.dir, "node"))
	e.boot()
	t.Cleanup(func() { e.stop() })
	u, err := auth.CreateUser(t.Context(), e.st, api.CreateUserRequest{Username: "root", Email: "root@example.com", Password: "only for this test", Role: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	e.admin = core.Actor{UserID: u.ID, Name: u.Username, Admin: true}
	return e
}

// boot starts the parts of the panel that an import needs, again after stop.
func (e *env) boot() {
	e.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	st, err := store.Open(ctx, filepath.Join(e.dir, "gapura.db"))
	if err != nil {
		e.Fatal(err)
	}
	sealer, err := auth.LoadSealer(filepath.Join(e.dir, "instance.key"))
	if err != nil {
		e.Fatal(err)
	}
	e.st = st
	ns := nodes.New(ctx, st, nil, e.rec, "")
	tmpl := templates.New(st, e.rec)
	srvs := servers.New(ctx, servers.Options{Store: st, Nodes: ns, Recorder: e.rec, Templates: tmpl})
	n, err := ns.EnsureLocal(ctx, "192.0.2.1", "")
	if err != nil {
		e.Fatal(err)
	}
	if _, err := st.UpdateNode(ctx, n.ID, func(n *store.Node) error { n.PortStart, n.PortEnd = 22600, 22699; return nil }); err != nil {
		e.Fatal(err)
	}
	e.s = New(ctx, Options{Store: st, Sealer: sealer, Recorder: e.rec, Templates: tmpl, Servers: srvs})
	e.s.pace = time.Millisecond
	e.mux = http.NewServeMux()
	e.s.Routes(router{e.mux})
	var wg sync.WaitGroup
	wg.Go(func() { ns.RunLocal(ctx, n.ID, e.node) })
	wg.Go(func() { e.s.Run(ctx) })
	e.stop = sync.OnceFunc(func() {
		cancel()
		wg.Wait()
		st.Close()
	})
	e.eventually("the node is online", func() bool { return ns.Online(n.ID) })
}

func (e *env) eventually(what string, ok func() bool) {
	e.Helper()
	for range 1000 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.Fatalf("timed out waiting: %s", what)
}

func (e *env) do(method, path string, body, out any) (int, string) {
	e.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	r = r.WithContext(core.WithActor(r.Context(), e.admin))
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	if out != nil && w.Code < 300 {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			e.Fatal(err)
		}
	}
	return w.Code, w.Body.String()
}

func (e *env) keys() api.CreateImportRequest {
	return api.CreateImportRequest{URL: e.old.URL + "/admin/", ApplicationKey: " " + e.old.ApplicationKey + "\n", ClientKey: e.old.ClientKey}
}

func (e *env) plan() (imp api.Import) {
	e.Helper()
	if code, body := e.do("POST", "/api/imports", e.keys(), &imp); code != 201 {
		e.Fatalf("plan = %d %s", code, body)
	}
	return imp
}

func (e *env) get(id string) (imp api.Import) {
	e.Helper()
	if code, body := e.do("GET", "/api/imports/"+id, nil, &imp); code != 200 {
		e.Fatalf("get = %d %s", code, body)
	}
	return imp
}

func (e *env) run(id string, req api.RunImportRequest) {
	e.Helper()
	if req.Users == nil {
		req.Users = []string{}
	}
	if code, body := e.do("POST", "/api/imports/"+id+"/run", req, nil); code != 202 {
		e.Fatalf("run = %d %s", code, body)
	}
}

func (e *env) ended(id string) (imp api.Import) {
	e.Helper()
	e.eventually("the import ends", func() bool { imp = e.get(id); return imp.State != "running" })
	return imp
}

func srv(imp api.Import, name string) api.ImportServer {
	i := slices.IndexFunc(imp.Servers, func(s api.ImportServer) bool { return s.Name == name })
	if i < 0 {
		return api.ImportServer{}
	}
	return imp.Servers[i]
}

func (e *env) server(id string) store.Server {
	e.Helper()
	s, err := e.st.GetServer(e.Context(), id, "")
	if err != nil {
		e.Fatal(err)
	}
	return s
}

func (e *env) file(id, name string) string {
	b, _ := os.ReadFile(filepath.Join(e.node.dir, id, name))
	return string(b)
}

func has(list []string, part string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, part) })
}

func archives(names []string) []string {
	return slices.DeleteFunc(names, func(n string) bool { return !strings.HasSuffix(n, ".tar.gz") })
}

func withFiles(ids ...string) []api.ImportServerChoice {
	var out []api.ImportServerChoice
	for _, id := range ids {
		out = append(out, api.ImportServerChoice{SourceID: id, Files: true})
	}
	return out
}

func TestPlan(t *testing.T) {
	for _, flavour := range flavours {
		t.Run(flavour, func(t *testing.T) {
			e := start(t, flavour)
			e.old.AddUsers(120)
			code, body := e.do("POST", "/api/imports", e.keys(), nil)
			var imp api.Import
			if err := json.Unmarshal([]byte(body), &imp); code != 201 || err != nil {
				t.Fatal(code, body)
			}
			if want := strings.Split(flavour, " "); imp.Panel != want[0] || imp.Version != want[1] || imp.State != "planned" || !imp.CanFiles || imp.URL != e.old.URL {
				t.Errorf("%s %s %s %s", imp.Panel, imp.Version, imp.State, imp.URL)
			}
			if len(imp.Users) != 124 || !imp.Users[0].Admin || imp.Users[0].State != "new" || imp.Users[123].Username != "player119" {
				t.Errorf("%d users, %+v", len(imp.Users), imp.Users[0])
			}
			if changes := e.old.Changes(); len(changes) > 0 {
				t.Errorf("the plan changed the old panel: %v", changes)
			}
			for _, secret := range []string{"tok-very-secret", e.old.ApplicationKey, e.old.ClientKey} {
				if strings.Contains(body, secret) || strings.Contains(e.rec.text(), secret) {
					t.Errorf("%s leaked", secret[:5])
				}
			}
			row, err := e.st.GetImport(t.Context(), imp.ID)
			if err != nil || row.SealedJob == "" || strings.Contains(row.SealedJob, "ptla_") {
				t.Error("the keys are not sealed", err)
			}

			s := srv(imp, "Survival")
			if s.TemplateID != "minecraft-paper" || s.Converted || !s.Running || s.Databases != 1 || s.Owner != "owner" || s.Node != "node-alpha" || s.Egg != "Paper" {
				t.Errorf("%+v", s)
			}
			for _, w := range []string{"database", "2 other people have access", "1 schedule is not", "It is running", "25590"} {
				if !has(s.Warnings, w) {
					t.Errorf("no warning about %q: %q", w, s.Warnings)
				}
			}
			if has(s.Warnings, "EULA") {
				t.Errorf("the EULA was accepted there: %q", s.Warnings)
			}
			f := srv(imp, "Fork")
			if f.TemplateID != "paper-fork" || !f.Converted || f.Running || !has(f.Warnings, "suspended") || !has(f.Warnings, "no memory limit") {
				t.Errorf("%+v", f)
			}
			if flavour == importtest.Pelican && !has(f.Warnings, "Nobody accepted the Minecraft EULA") {
				t.Errorf("no word about the EULA: %q", f.Warnings) // only Pelican tells that an egg asks for it
			}
			b := srv(imp, "Broken")
			if b.TemplateID != "" || !has(b.Warnings, "cannot be converted") || !has(b.Warnings, "not complete") {
				t.Errorf("%+v", b)
			}
			if echo := srv(imp, "Echo"); echo.TemplateID != "echo-bot" || !echo.Converted || len(echo.Warnings) > 3 {
				t.Errorf("%+v", echo)
			}
			if !has(imp.Warnings, "only read") || !has(imp.Warnings, "Passwords") || !has(imp.Warnings, "without encryption") || has(imp.Warnings, "no time") {
				t.Errorf("%q", imp.Warnings)
			}
			if list, _ := e.st.ListServers(t.Context(), "", true); len(list) > 0 {
				t.Error("the plan made a server")
			}
			if users, _ := e.st.ListUsers(t.Context()); len(users) != 1 {
				t.Error("the plan made a user")
			}
			if rows, _ := e.st.ListTemplates(t.Context()); len(rows) > 0 {
				t.Error("the plan saved a template")
			}
		})
	}
}

func TestRun(t *testing.T) {
	for _, flavour := range flavours {
		t.Run(flavour, func(t *testing.T) {
			e := start(t, flavour)
			known, err := auth.CreateUser(t.Context(), e.st, api.CreateUserRequest{Username: "somebody", Email: "OWNER@example.test", Password: "only for this test", Role: "user"})
			if err != nil {
				t.Fatal(err)
			}
			// Port 25565 is taken here, and somebody else's archive lies there.
			e.old.Write(e.old.Fork, "archive-2025-01-02T030405+0000.tar.gz", "mine")
			imp := e.plan()
			if imp.Users[1].State != "exists" || imp.Users[1].UserID != known.ID {
				t.Errorf("%+v", imp.Users[1])
			}
			if flavour != importtest.Pelican { // somebody read the warning
				e.old.Suspended[e.old.Fork] = false
			}
			e.run(imp.ID, api.RunImportRequest{Users: []string{"1", "2", "3", "4"}, Servers: withFiles("1", "2", "4")})
			if code, _ := e.do("POST", "/api/imports/"+imp.ID+"/run", api.RunImportRequest{Users: []string{}, Servers: withFiles("1")}, nil); code != 409 && e.get(imp.ID).State == "running" {
				t.Error("it runs twice")
			}
			imp = e.ended(imp.ID)
			if imp.State != "done" || imp.Error != "" {
				t.Fatalf("%s %s %+v", imp.State, imp.Error, imp.Servers)
			}

			for i, want := range []string{"admin", "somebody", "friend-with-spaces-and-a-very-lon", "root-2"} {
				u, err := e.st.GetUser(t.Context(), imp.Users[i].UserID)
				if err != nil || !strings.HasPrefix(want, u.Username) || u.Role != "user" || u.Quota != (api.Quota{}) {
					t.Errorf("user %d: %+v %v", i, u, err)
				}
			}

			s := e.server(srv(imp, "Survival").ServerID)
			if s.TemplateID != "minecraft-paper" || s.OwnerID != known.ID || s.Suspended || s.Description != "Main survival world" ||
				s.Limits.MemoryMB != 2048 || s.Limits.DiskMB != 10240 || s.Limits.CPUPercent != 200 || s.Ports[0].Port != 25565 {
				t.Errorf("%+v", s)
			}
			for k, want := range map[string]string{"EULA": "true", "VERSION": "1.21.4", "JAVA_VERSION": "21", "MOTD": "§aCafé =)",
				"WHITELIST": "true", "MAX_PLAYERS": "77", "DIFFICULTY": "hard", "ONLINE_MODE": "true"} {
				if s.Variables[k] != want {
					t.Errorf("%s = %q, want %q", k, s.Variables[k], want)
				}
			}
			if e.file(s.ID, "server.jar") != "the jar of the old panel" || !strings.HasPrefix(e.file(s.ID, "world/level.dat"), "world ") {
				t.Error("the files did not come along")
			}
			if w := srv(imp, "Survival").Warnings; !has(w, "port 25565, which is outside the range of the node, 22600 to 22699") {
				t.Errorf("no word about the port: %q", w)
			}
			if e.node.scripts[s.ID] != "" {
				t.Error("a newer game was fetched although the one with the files is complete")
			}

			f := e.server(srv(imp, "Fork").ServerID)
			if f.TemplateID != "paper-fork" || !f.Suspended || f.Ports[0].Port != 25567 || f.Variables["SERVER_JARFILE"] != "fork.jar" || f.Variables["JAVA_VERSION"] != "17" || f.Variables["EULA"] == "true" {
				t.Errorf("%+v", f)
			}
			if !strings.Contains(f.Start, "-Xms512M") || !strings.Contains(f.Start, "nogui") {
				t.Errorf("start = %q", f.Start)
			}
			tpl, _ := f.Template()
			if len(tpl.Files) == 0 || !strings.Contains(tpl.Install.Script, "installer") && !strings.Contains(tpl.Install.Script, "curl") || tpl.Env["SERVER_PORT"] != "{{PORT}}" {
				t.Errorf("what the egg inherits is missing: %+v", tpl)
			}
			if tpl.Query == nil {
				t.Error("nobody will be counted on a converted Minecraft server")
			}
			if e.node.scripts[f.ID] != "" {
				t.Error("the egg's install script ran although the files are there")
			}
			e.node.mu.Lock()
			if spec := e.node.specs[f.ID]; spec.Template.Install.Script == "" || !spec.Suspended {
				t.Error("the node did not get the real settings in the end")
			}
			e.node.mu.Unlock()

			b := e.server(srv(imp, "Echo").ServerID)
			if b.Variables["BOT_NAME"] != "it's Echo" || b.Variables["API_TOKEN"] != "tok-very-secret" || len(b.Ports) != 2 || b.Ports[0].Port != 22690 || b.Ports[1].Port != 22691 || b.Limits.CPUPercent != 5 {
				t.Errorf("%+v", b)
			}

			if left := archives(e.old.Names(e.old.Fork)); !slices.Equal(left, []string{"archive-2025-01-02T030405+0000.tar.gz"}) {
				t.Errorf("on the old panel: %v", left)
			}
			for _, uuid := range []string{e.old.Survival, e.old.Echo} {
				if left := archives(e.old.Names(uuid)); len(left) > 0 {
					t.Errorf("left on the old panel: %v", left)
				}
			}
			for _, c := range e.old.Changes() {
				if !strings.Contains(c, "/files/compress ") && !(strings.Contains(c, "/files/delete ") && strings.Contains(c, ".tar.gz")) {
					t.Errorf("the old panel was changed: %s", c)
				}
			}
			row, _ := e.st.GetImport(t.Context(), imp.ID)
			if row.SealedJob != "" {
				t.Error("the keys are still there")
			}
			if code, _ := e.do("POST", "/api/imports/"+imp.ID+"/run", api.RunImportRequest{Users: []string{}, Servers: withFiles("3")}, nil); code != 409 {
				t.Errorf("running a finished import = %d", code)
			}
			for _, want := range []string{"import.create", "import.run", "import.done", "user.create", "server.create", "template.import"} {
				if !slices.Contains(e.rec.events, want) {
					t.Errorf("no %s in %v", want, e.rec.events)
				}
			}
			if strings.Contains(e.rec.text(), "tok-very-secret") {
				t.Error("a setting is in the activity log")
			}

			// Another plan knows what is here.
			again := e.plan()
			if s := srv(again, "Survival"); s.State != "done" || s.ServerID == "" || again.Users[2].State != "exists" {
				t.Errorf("%+v", s)
			}
			if code, _ := e.do("DELETE", "/api/imports/"+imp.ID, nil, nil); code != 204 {
				t.Error("cannot remove it", code)
			}
			if code, _ := e.do("GET", "/api/imports/"+imp.ID, nil, nil); code != 404 {
				t.Error("it is still there", code)
			}
		})
	}
}

func TestWithoutFiles(t *testing.T) {
	e := start(t, importtest.Pterodactyl2)
	req := e.keys()
	req.ClientKey = ""
	var imp api.Import
	if code, body := e.do("POST", "/api/imports", req, &imp); code != 201 || imp.CanFiles || !has(imp.Warnings, "Without a client key") {
		t.Fatal(code, body)
	}
	if code, body := e.do("POST", "/api/imports/"+imp.ID+"/run", api.RunImportRequest{Users: []string{}, Servers: withFiles("4")}, nil); code != 400 || !strings.Contains(body, "client key") {
		t.Error(code, body)
	}
	if code, body := e.do("POST", "/api/imports/"+imp.ID+"/run", api.RunImportRequest{Users: []string{}, Servers: []api.ImportServerChoice{{SourceID: "3"}}}, nil); code != 400 || !strings.Contains(body, "Choose a template for Broken") {
		t.Error(code, body)
	}
	e.run(imp.ID, api.RunImportRequest{Servers: []api.ImportServerChoice{{SourceID: "1"}, {SourceID: "3", TemplateID: "generic"}, {SourceID: "4"}}})
	if imp = e.ended(imp.ID); imp.State != "done" {
		t.Fatalf("%+v", imp)
	}
	// Nobody could see whether the EULA was accepted, so it is not.
	s := e.server(srv(imp, "Survival").ServerID)
	if s.Variables["EULA"] != "false" || !has(srv(imp, "Survival").Warnings, "EULA") {
		t.Errorf("%+v", s.Variables)
	}
	if s.OwnerID != e.admin.UserID || !has(srv(imp, "Survival").Warnings, "belongs to root") {
		t.Errorf("owner %s, %q", s.OwnerID, srv(imp, "Survival").Warnings)
	}
	if e.node.scripts[srv(imp, "Echo").ServerID] == "" {
		t.Error("without files the egg must be installed")
	}
	if len(e.old.Changes()) > 0 {
		t.Error(e.old.Changes())
	}
}

func TestRateLimit(t *testing.T) {
	e := start(t, importtest.Pterodactyl1)
	n := 0
	var mu sync.Mutex
	e.old.Fault = func(w http.ResponseWriter, r *http.Request) bool {
		mu.Lock()
		defer mu.Unlock()
		if n++; n%7 == 3 {
			importtest.TooMany(w, 1)
			return true
		}
		return false
	}
	begin := time.Now()
	imp := e.plan()
	if srv(imp, "Survival").TemplateID == "" || has(imp.Warnings, "no time") {
		t.Errorf("%+v", imp)
	}
	if time.Since(begin) < time.Second {
		t.Error("it did not wait as told")
	}
	e.old.Fault = func(w http.ResponseWriter, r *http.Request) bool { importtest.TooMany(w, 0); return true }
	if code, body := e.do("POST", "/api/imports", e.keys(), nil); code != 400 || !strings.Contains(body, "slow down") {
		t.Error(code, body)
	}
}

func TestBrokenDownloads(t *testing.T) {
	e := start(t, importtest.Pterodactyl1)
	var mu sync.Mutex
	tries := map[string]int{}
	always := true
	e.old.Download = func(w http.ResponseWriter, r *http.Request, file string) bool {
		mu.Lock()
		defer mu.Unlock()
		uuid := filepath.Base(filepath.Dir(file))
		tries[uuid]++
		b, _ := os.ReadFile(file)
		switch {
		case uuid == e.old.Survival && tries[uuid] == 1: // expired
			http.Error(w, `{"error":"The requested resource was not found on this server."}`, 404)
		case uuid == e.old.Survival && tries[uuid] == 2: // breaks off
			w.Header().Set("Content-Length", "100000")
			w.Write(b[:len(b)/2])
		case uuid == e.old.Echo && always: // looks complete and is not
			w.Write(b[:len(b)/2])
		default:
			return false
		}
		return true
	}
	imp := e.plan()
	e.run(imp.ID, api.RunImportRequest{Users: []string{"2"}, Servers: withFiles("1", "4")})
	imp = e.ended(imp.ID)
	if s := srv(imp, "Survival"); s.State != "done" || e.file(s.ServerID, "plugins/Example.jar") != "plugin" {
		t.Errorf("%+v", s)
	}
	echo := srv(imp, "Echo")
	if imp.State != "failed" || !strings.Contains(imp.Error, "1 server could not") || echo.State != "failed" || !strings.Contains(echo.Error, "damaged") || !strings.Contains(echo.Error, "stays suspended") {
		t.Errorf("%s %q %+v", imp.State, imp.Error, echo)
	}
	if !e.server(echo.ServerID).Suspended || len(archives(e.old.Names(e.old.Echo))) > 0 {
		t.Error("the failed server can be started, or its archive is still there")
	}
	if strings.Contains(echo.Error, "token=") {
		t.Error("the link is in the error")
	}

	mu.Lock()
	always = false
	mu.Unlock()
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1", "4")})
	again := e.ended(imp.ID)
	if s := srv(again, "Echo"); again.State != "done" || s.ServerID != echo.ServerID || e.server(s.ServerID).Suspended || e.file(s.ServerID, "memory.txt") == "" {
		t.Errorf("%s %+v", again.State, s)
	}
	if n := len(e.node.scripts); n != 2 {
		t.Errorf("%d servers instead of 2", n)
	}
}

// A proxy that gives up does not stop Wings from packing.
func TestSlowPacking(t *testing.T) {
	for _, flavour := range []string{importtest.Pterodactyl2, importtest.Pelican} {
		e := start(t, flavour)
		e.old.Write(e.old.Echo, "archive-2025-01-02T030405+0000.tar.gz", "mine")
		var once sync.Once
		e.old.Fault = func(w http.ResponseWriter, r *http.Request) (answered bool) {
			if strings.HasSuffix(r.URL.Path, "/files/compress") {
				once.Do(func() {
					go func() { // the node finishes later
						time.Sleep(20 * time.Millisecond)
						req, _ := http.NewRequest("POST", e.old.URL+r.URL.Path, r.Body)
						req.Header = r.Header
						if res, err := http.DefaultClient.Do(req); err == nil {
							res.Body.Close()
						}
					}()
					w.WriteHeader(http.StatusGatewayTimeout)
					io.WriteString(w, "<html>504 Gateway Time-out</html>")
					answered = true
				})
			}
			return answered
		}
		imp := e.plan()
		e.run(imp.ID, api.RunImportRequest{Servers: withFiles("4")})
		imp = e.ended(imp.ID)
		if s := srv(imp, "Echo"); s.State != "done" || e.file(s.ServerID, "memory.txt") == "" {
			t.Errorf("%s: %+v", flavour, s)
		}
		if left := archives(e.old.Names(e.old.Echo)); len(left) != 1 {
			t.Errorf("%s: %v", flavour, left)
		}
	}
}

func TestCancel(t *testing.T) {
	e := start(t, importtest.Pterodactyl1)
	reached := make(chan struct{}, 1)
	e.old.Download = func(w http.ResponseWriter, r *http.Request, file string) bool {
		w.Header().Set("Content-Length", "100000")
		w.Write([]byte("\x1f\x8b\x08\x00"))
		w.(http.Flusher).Flush()
		reached <- struct{}{}
		<-r.Context().Done()
		return true
	}
	imp := e.plan()
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("4")})
	<-reached
	if got := e.get(imp.ID); got.State != "running" || srv(got, "Echo").State != "copying" {
		t.Errorf("%+v", got)
	}
	if code, body := e.do("DELETE", "/api/imports/"+imp.ID, nil, nil); code != 204 {
		t.Fatal(code, body)
	}
	imp = e.get(imp.ID)
	if s := srv(imp, "Echo"); imp.State != "cancelled" || s.State != "failed" || !strings.Contains(s.Error, "cancelled") {
		t.Errorf("%s %+v", imp.State, s)
	}
	if left := archives(e.old.Names(e.old.Echo)); len(left) > 0 {
		t.Errorf("left: %v", left)
	}
	if row, _ := e.st.GetImport(t.Context(), imp.ID); row.SealedJob != "" {
		t.Error("the keys are still there")
	}
	if s := srv(e.plan(), "Echo"); s.State != "new" || !slices.ContainsFunc(s.Warnings, func(w string) bool { return strings.Contains(w, "there will be two") }) {
		t.Errorf("a new plan does not mention what the cancelled one left: %+v", s)
	}
}

// The panel stops in the middle and says so at the next start.
func TestRestart(t *testing.T) {
	e := start(t, importtest.Pterodactyl2)
	reached := make(chan struct{}, 1)
	e.old.Download = func(w http.ResponseWriter, r *http.Request, file string) bool {
		select {
		case reached <- struct{}{}:
			<-r.Context().Done()
			return true
		default:
			return false
		}
	}
	imp := e.plan()
	e.old.Suspended[e.old.Fork] = false
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("4", "2", "1")})
	<-reached
	e.stop()
	e.boot()
	imp = e.ended(imp.ID)
	if imp.State != "failed" || !strings.Contains(imp.Error, "restarted") {
		t.Errorf("%s %s", imp.State, imp.Error)
	}
	for _, s := range imp.Servers {
		if busy(s.State) {
			t.Errorf("%+v", s)
		}
	}
	e.eventually("the archives are gone", func() bool {
		return len(archives(e.old.Names(e.old.Echo)))+len(archives(e.old.Names(e.old.Fork)))+len(archives(e.old.Names(e.old.Survival))) == 0
	})
	e.old.Download = nil
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("4", "2", "1")})
	if imp = e.ended(imp.ID); imp.State != "done" {
		t.Errorf("%s %+v", imp.State, imp.Servers)
	}
	if list, _ := e.st.ListServers(t.Context(), "", true); len(list) != 3 {
		t.Errorf("%d servers", len(list))
	}
}

func TestInstallFails(t *testing.T) {
	e := start(t, importtest.Pterodactyl2)
	imp := e.plan()
	e.node.fail = "The disk is on fire."
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
	imp = e.ended(imp.ID)
	if s := srv(imp, "Survival"); s.State != "failed" || !strings.Contains(s.Error, "on fire") {
		t.Errorf("%+v", s)
	}
	if len(e.old.Changes()) > 0 {
		t.Error("an archive was made for nothing")
	}
}

// A server that was set to "latest" long ago runs an older version than that
// by now, with an older Java. Paper's install script refuses such a pair.
func TestInstalledLongAgo(t *testing.T) {
	e := start(t, importtest.Pterodactyl2)
	imp := e.plan()
	e.node.script = "Minecraft 26.3 needs Java 25 or newer. Change the Java version and reinstall."
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
	imp = e.ended(imp.ID)
	s := srv(imp, "Survival")
	if s.State != "done" || s.TemplateID != "minecraft-paper" || e.file(s.ServerID, "server.jar") != "the jar of the old panel" {
		t.Errorf("%+v", s)
	}
	e.node.mu.Lock()
	defer e.node.mu.Unlock()
	if e.node.specs[s.ServerID].Template.Install.Script == "" {
		t.Error("it can never be reinstalled")
	}
}

// Without the program among the files it has to come from the template.
func TestNoProgramThere(t *testing.T) {
	e := start(t, importtest.Pterodactyl2)
	e.old.Remove(e.old.Survival, "server.jar")
	imp := e.plan()
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
	imp = e.ended(imp.ID)
	s := srv(imp, "Survival")
	if s.State != "done" || e.node.scripts[s.ServerID] == "" || e.file(s.ServerID, "server.jar") != "fresh from the installer" {
		t.Errorf("%+v", s)
	}
}

// With "latest" nobody knows which one its world needs then.
func TestNoProgramAndNoVersion(t *testing.T) {
	e := start(t, importtest.Pterodactyl2)
	e.old.Remove(e.old.Survival, "server.jar")
	e.old.Set(e.old.Survival, "MINECRAFT_VERSION", "latest")
	imp := e.plan()
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
	imp = e.ended(imp.ID)
	if s := srv(imp, "Survival"); s.State != "failed" || s.ServerID != "" || !strings.Contains(s.Error, "which version its world needs") {
		t.Errorf("%+v", s)
	}
}

// Its name and size in the list of the old panel do not bring a file along.
func TestProgramDoesNotArrive(t *testing.T) {
	for name, spoil := range map[string]func(*env){
		"kept out of archives": func(e *env) { e.old.Denied = map[string]bool{"server.jar": true} },
		"a link that leads out": func(e *env) {
			e.old.Remove(e.old.Survival, "server.jar")
			e.old.Link(e.old.Survival, "server.jar", "/srv/shared/paper.jar")
		},
		"a link to nothing": func(e *env) {
			e.old.Remove(e.old.Survival, "server.jar")
			e.old.Link(e.old.Survival, "server.jar", "paper.jar")
		},
		"a folder": func(e *env) {
			e.old.Remove(e.old.Survival, "server.jar")
			e.old.Write(e.old.Survival, "server.jar/inside.txt", "x")
		},
		"emptied meanwhile": func(e *env) {
			e.old.Fault = func(_ http.ResponseWriter, r *http.Request) bool {
				if strings.HasSuffix(r.URL.Path, "/files/compress") {
					e.old.Write(e.old.Survival, "server.jar", "")
				}
				return false
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := start(t, importtest.Pelican)
			e.old.Set(e.old.Survival, "MINECRAFT_VERSION", "latest")
			spoil(e)
			imp := e.plan()
			e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
			imp = e.ended(imp.ID)
			s := srv(imp, "Survival")
			if s.State != "failed" || !strings.Contains(s.Error, "server.jar did not come along") {
				t.Fatalf("%s %q", s.State, s.Error)
			}
			have := e.server(s.ServerID)
			if !have.Suspended || have.UnknownVersion != "VERSION" {
				t.Errorf("suspended %v, version unknown %q", have.Suspended, have.UnknownVersion)
			}
			if e.node.scripts[s.ServerID] != "" {
				t.Error("a new one was fetched")
			}

			// Without the files it would be an ordinary installation, next to what is there already.
			e.run(imp.ID, api.RunImportRequest{Servers: []api.ImportServerChoice{{SourceID: "1"}}})
			imp = e.ended(imp.ID)
			if again := srv(imp, "Survival"); again.State != "failed" || !strings.Contains(again.Error, "Run it again with its files") {
				t.Errorf("%s %q", again.State, again.Error)
			}
			if have := e.server(s.ServerID); !have.Suspended || have.UnknownVersion != "VERSION" || e.node.scripts[s.ServerID] != "" {
				t.Errorf("suspended %v, version unknown %q, installed with %q", have.Suspended, have.UnknownVersion, e.node.scripts[s.ServerID])
			}

			e.old.Denied, e.old.Fault = nil, nil
			e.old.Clear(e.old.Survival, "server.jar")
			e.old.Write(e.old.Survival, "server.jar", importtest.Jar("version.json", `{"id": "1.20.4"}`))
			e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
			imp = e.ended(imp.ID)
			if again := srv(imp, "Survival"); again.State != "done" || again.ServerID != s.ServerID || e.server(s.ServerID).Variables["VERSION"] != "1.20.4" {
				t.Errorf("%+v", again)
			}
		})
	}
}

// An egg of its own names the JAR that it starts.
func TestOwnProgramDoesNotArrive(t *testing.T) {
	e := start(t, importtest.Pterodactyl2)
	e.old.Start(e.old.Survival, "java -Xms512M -Down=yes -jar {{SERVER_JARFILE}}")
	e.old.Denied = map[string]bool{"server.jar": true}
	imp := e.plan()
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
	imp = e.ended(imp.ID)
	s := srv(imp, "Survival")
	if s.State != "failed" || !strings.Contains(s.Error, "server.jar did not come along") || !e.server(s.ServerID).Suspended {
		t.Fatalf("%s %q", s.State, s.Error)
	}

	// Newer versions of Forge start without the JAR that the setting names.
	e = start(t, importtest.Pterodactyl2)
	e.old.Start(e.old.Survival, "java -Xms512M -Down=yes @unix_args.txt")
	e.old.Remove(e.old.Survival, "server.jar")
	imp = e.plan()
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
	imp = e.ended(imp.ID)
	if s := srv(imp, "Survival"); s.State != "done" || e.server(s.ServerID).UnknownVersion != "MINECRAFT_VERSION" || !has(s.Warnings, "Nobody can tell") {
		t.Errorf("%+v", s)
	}
}

// A first try without files does not know of a world yet, the second does.
func TestFilesOnlyLater(t *testing.T) {
	e := start(t, importtest.Pelican)
	e.old.Set(e.old.Survival, "MINECRAFT_VERSION", "latest")
	e.node.fail = "no space left"
	imp := e.plan()
	e.run(imp.ID, api.RunImportRequest{Servers: []api.ImportServerChoice{{SourceID: "1"}}})
	imp = e.ended(imp.ID)
	id := srv(imp, "Survival").ServerID
	if id == "" || e.server(id).UnknownVersion != "" {
		t.Fatalf("%+v", srv(imp, "Survival"))
	}
	e.node.mu.Lock()
	e.node.fail = ""
	e.node.mu.Unlock()
	e.old.Denied = map[string]bool{"server.jar": true}
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
	imp = e.ended(imp.ID)
	if s := srv(imp, "Survival"); s.State != "failed" || s.ServerID != id || e.server(id).UnknownVersion != "VERSION" {
		t.Errorf("version unknown %q, %+v", e.server(id).UnknownVersion, s)
	}
}

// What an earlier try installed says nothing about the files that come later.
func TestLeftProgram(t *testing.T) {
	e := start(t, importtest.Pterodactyl2)
	e.old.Start(e.old.Survival, "java -Xms512M -Down=yes @unix_args.txt")
	e.old.Set(e.old.Survival, "MINECRAFT_VERSION", "latest")
	e.old.Remove(e.old.Survival, "server.jar")
	e.node.fail = "no space left"
	imp := e.plan()
	e.run(imp.ID, api.RunImportRequest{Servers: []api.ImportServerChoice{{SourceID: "1"}}})
	imp = e.ended(imp.ID)
	id := srv(imp, "Survival").ServerID
	if err := os.WriteFile(filepath.Join(e.node.dir, id, "server.jar"), []byte(importtest.Jar("version.json", `{"id": "26.3"}`)), 0o644); err != nil {
		t.Fatal(err)
	}
	e.node.mu.Lock()
	e.node.fail = ""
	e.node.mu.Unlock()
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
	imp = e.ended(imp.ID)
	if s := e.server(id); srv(imp, "Survival").State != "done" || s.UnknownVersion != "MINECRAFT_VERSION" || s.Variables["MINECRAFT_VERSION"] != "latest" {
		t.Errorf("version unknown %q, set to %q, %+v", s.UnknownVersion, s.Variables["MINECRAFT_VERSION"], srv(imp, "Survival"))
	}
}

// The installation of an earlier try may still run when the files come along.
func TestFilesWhileInstalling(t *testing.T) {
	e := start(t, importtest.Pelican)
	e.old.Set(e.old.Survival, "MINECRAFT_VERSION", "latest")
	e.node.hold = true
	imp := e.plan()
	e.run(imp.ID, api.RunImportRequest{Servers: []api.ImportServerChoice{{SourceID: "1"}}})
	var id string
	state := func() api.ServerState {
		s, _, err := e.s.Servers.MoveInState(t.Context(), id)
		if err != nil {
			t.Error(err)
		}
		return s
	}
	e.eventually("it is being installed", func() bool {
		id = srv(e.get(imp.ID), "Survival").ServerID
		return id != "" && state() == api.ServerState("installing")
	})
	e.stop()
	e.boot()
	imp = e.ended(imp.ID)
	e.eventually("it is still being installed", func() bool { return state() == "installing" })
	e.old.Denied = map[string]bool{"server.jar": true}
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
	e.eventually("somebody has to say the version", func() bool { return e.server(id).UnknownVersion == "VERSION" })
	e.node.mu.Lock()
	e.node.hold = false // the import may look only after the end, and then installs again
	e.node.mu.Unlock()
	e.eventually("the installation ends", func() bool {
		// More than once: the connection from before the restart may still take one.
		e.node.events <- nodeapi.Event{Type: "state", ServerID: id, Status: &nodeapi.ServerStatus{ID: id, State: "offline"}}
		return state() == "offline"
	})
	imp = e.ended(imp.ID)
	if s := srv(imp, "Survival"); s.State != "failed" || s.ServerID != id || e.server(id).UnknownVersion != "VERSION" {
		t.Errorf("version unknown %q, %+v", e.server(id).UnknownVersion, s)
	}
}

// The server stays with the version that its files have.
func TestVersionOfTheFiles(t *testing.T) {
	for _, c := range []struct {
		name, was, file, content string
		want                     string // "" = nobody knows
	}{
		{"installed as latest", "latest", "version.json", `{"id": "1.21.11", "name": "1.21.11", "world_version": 4671}`, "1.21.11"},
		{"set to another one later", "1.21.4", "version.json", `{"id": "1.20.4"}`, "1.20.4"},
		{"an old one", "latest", "patch.properties", "#Default Paperclip launch values.\n#Sat Dec 18 08:25:37 UTC 2021\npatch=paperMC.patch\nversion=1.16.5\n", "1.16.5"},
		{"somebody's own", "latest", "other.json", `{"id": "1.21.11"}`, ""},
		{"a snapshot", "latest", "version.json", `{"id": "26.4-snapshot-3"}`, ""},
		{"not even sure of a fixed one", "1.21.4", "other.json", "", ""},
	} {
		for _, key := range []string{"VERSION", "MINECRAFT_VERSION"} {
			t.Run(c.name+", "+key, func(t *testing.T) {
				e := start(t, importtest.Pterodactyl2)
				if key == "MINECRAFT_VERSION" { // then it keeps its own egg
					e.old.Start(e.old.Survival, "java -Xms512M -Down=yes -jar {{SERVER_JARFILE}}")
				}
				e.old.Set(e.old.Survival, "MINECRAFT_VERSION", c.was)
				e.old.Write(e.old.Survival, "server.jar", importtest.Jar(c.file, c.content))
				imp := e.plan()
				e.run(imp.ID, api.RunImportRequest{Servers: withFiles("1")})
				imp = e.ended(imp.ID)
				if imp.State != "done" {
					t.Fatalf("%s %+v", imp.State, imp.Servers)
				}
				o := srv(imp, "Survival")
				s := e.server(o.ServerID)
				noted := e.file(s.ID, ".game-version")
				if c.want == "" {
					if s.UnknownVersion != key || s.Variables[key] != c.was || noted != "" || !has(o.Warnings, "Nobody can tell") {
						t.Errorf("unknown %q, set to %q, noted %q, %q", s.UnknownVersion, s.Variables[key], noted, o.Warnings)
					}
					return
				}
				if s.UnknownVersion != "" || s.Variables[key] != c.want || !has(o.Warnings, "It has Minecraft "+c.want) {
					t.Errorf("unknown %q, set to %q, %q", s.UnknownVersion, s.Variables[key], o.Warnings)
				}
				if key == "VERSION" && noted != c.want+"\n" {
					t.Errorf(".game-version says %q", noted)
				}
			})
		}
	}
}

// Pterodactyl hands out nothing of a suspended server, which its real API was
// seen to do. Nothing may be made here then.
func TestSuspended(t *testing.T) {
	e := start(t, importtest.Pterodactyl1)
	imp := e.plan()
	if s := srv(imp, "Fork"); !has(s.Warnings, "lift the suspension there") {
		t.Errorf("%q", s.Warnings)
	}
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("2")})
	imp = e.ended(imp.ID)
	if s := srv(imp, "Fork"); s.State != "failed" || s.ServerID != "" || !strings.Contains(s.Error, "Lift the suspension there") {
		t.Errorf("%+v", s)
	}
	// Another server succeeds meanwhile. That must not end the import, or this one could not be tried again.
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("4")})
	if imp = e.ended(imp.ID); imp.State != "failed" || srv(imp, "Echo").State != "done" || !strings.Contains(imp.Error, "1 server could not") {
		t.Errorf("%s %q", imp.State, imp.Error)
	}
	e.old.Suspended[e.old.Fork] = false
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("2")})
	imp = e.ended(imp.ID)
	if s := srv(imp, "Fork"); s.State != "done" || !e.server(s.ServerID).Suspended {
		t.Errorf("%+v", s)
	}
}

func TestKeyProblems(t *testing.T) {
	e := start(t, importtest.Pterodactyl2)
	try := func(name string, change func(*api.CreateImportRequest), field, part string) {
		t.Helper()
		req := e.keys()
		change(&req)
		code, body := e.do("POST", "/api/imports", req, nil)
		var res api.Error
		json.Unmarshal([]byte(body), &res)
		if code != 400 || !strings.Contains(res.Fields[field], part) {
			t.Errorf("%s: %d %s", name, code, body)
		}
		if strings.Contains(body, req.ApplicationKey) && len(req.ApplicationKey) > 5 {
			t.Errorf("%s: the key is in the answer", name)
		}
	}
	try("no address", func(r *api.CreateImportRequest) { r.URL = "ftp://x" }, "url", "address")
	try("wrong key", func(r *api.CreateImportRequest) { r.ApplicationKey = "ptla_wrong" }, "application_key", "does not accept the application key")
	try("wrong client key", func(r *api.CreateImportRequest) { r.ClientKey = "ptlc_wrong" }, "client_key", "does not accept the client key")
	try("swapped keys", func(r *api.CreateImportRequest) { r.ApplicationKey, r.ClientKey = r.ClientKey, r.ApplicationKey }, "client_key", "application key")
	e.old.ClientIsAdmin = false
	try("not an admin", func(*api.CreateImportRequest) {}, "client_key", "not an administrator")
	e.old.ClientIsAdmin = true
	e.old.Unreadable["servers"] = true
	try("no permission", func(*api.CreateImportRequest) {}, "application_key", "may not read servers")
	delete(e.old.Unreadable, "servers")
	e.old.Unreadable["allocations"] = true
	try("no ports", func(*api.CreateImportRequest) {}, "application_key", "allocations")
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }))
	defer other.Close()
	try("no panel", func(r *api.CreateImportRequest) { r.URL = other.URL }, "url", "There is no Pterodactyl or Pelican panel")
	moved := httptest.NewServer(http.RedirectHandler("https://elsewhere.example/x", 301))
	defer moved.Close()
	try("redirect", func(r *api.CreateImportRequest) { r.URL = moved.URL }, "url", "leads on to https://elsewhere.example")
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "<html>") }))
	defer page.Close()
	try("a web page", func(r *api.CreateImportRequest) { r.URL = page.URL }, "url", "cannot read")
	page.Close()
	try("nobody there", func(r *api.CreateImportRequest) { r.URL = page.URL }, "url", "nothing listens there")

	e.admin.Admin = false
	if code, _ := e.do("GET", "/api/imports", nil, nil); code != 403 {
		t.Errorf("an ordinary user sees imports: %d", code)
	}
}
