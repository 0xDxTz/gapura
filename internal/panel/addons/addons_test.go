package addons

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/template"
)

// ---------- a source that looks like Modrinth, and one like Hangar ----------

type sources struct {
	*http.ServeMux
	mu       sync.Mutex
	projects map[string]modrinthProject
	versions []modrinthVersion
	status   int // answered to everything when set
	calls    []string
}

func (s *sources) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, r.Method+" "+r.URL.Path)
	if s.status != 0 {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(s.status)
		return
	}
	s.ServeMux.ServeHTTP(w, r)
}

func content(versionID string) []byte { return []byte("content of " + versionID) }

func sum(b []byte) string {
	h := sha512.Sum512(b)
	return hex.EncodeToString(h[:])
}

var day = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// release adds a version; its age orders versions.
func (s *sources) release(project, id, file, channel string, age int, game string, loaders []string, needs ...string) {
	v := modrinthVersion{ID: id, ProjectID: project, VersionNumber: id, VersionType: channel, Published: day.AddDate(0, 0, -10*age),
		GameVersions: []string{game}, Loaders: loaders}
	js := fmt.Sprintf(`{"files":[{"url":"https://cdn.modrinth.com/%s","filename":%q,"primary":true,"size":%d,"hashes":{"sha512":%q}}]}`,
		id, file, len(content(id)), sum(content(id)))
	if err := json.Unmarshal([]byte(js), &v); err != nil {
		panic(err)
	}
	for _, n := range needs {
		var d struct {
			Dependencies json.RawMessage `json:"dependencies"`
		}
		d.Dependencies = json.RawMessage(fmt.Sprintf(`[{"project_id":%q,"dependency_type":"required"}]`, n))
		b, _ := json.Marshal(d)
		old := v.Dependencies
		v.Dependencies = nil
		if err := json.Unmarshal(b, &v); err != nil {
			panic(err)
		}
		v.Dependencies = append(old, v.Dependencies...)
	}
	s.versions = append(s.versions, v)
	if _, ok := s.projects[project]; !ok {
		s.projects[project] = modrinthProject{ID: project, Slug: strings.ToLower(project), Title: project, IconURL: "https://cdn.modrinth.com/" + project + ".png"}
	}
}

func newSources() *sources {
	s := &sources{ServeMux: http.NewServeMux(), projects: map[string]modrinthProject{}}
	write := func(w http.ResponseWriter, v any) { json.NewEncoder(w).Encode(v) } //nolint:errcheck
	list := func(r *http.Request, key string) (out []string) {
		json.Unmarshal([]byte(r.URL.Query().Get(key)), &out) //nolint:errcheck
		return out
	}
	s.HandleFunc("GET /project/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.projects[r.PathValue("id")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		write(w, p)
	})
	s.HandleFunc("GET /project/{id}/members", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `[{"role":"Owner","user":{"username":"ana"}}]`) //nolint:errcheck
	})
	s.HandleFunc("GET /project/{id}/version", func(w http.ResponseWriter, r *http.Request) {
		out := []modrinthVersion{}
		loaders, games := list(r, "loaders"), list(r, "game_versions")
		for _, v := range s.versions {
			if v.ProjectID == r.PathValue("id") && slices.ContainsFunc(v.Loaders, func(l string) bool { return slices.Contains(loaders, l) }) &&
				(games == nil || slices.Contains(games, v.GameVersions[0])) {
				out = append(out, v)
			}
		}
		write(w, out)
	})
	s.HandleFunc("GET /version/{id}", func(w http.ResponseWriter, r *http.Request) {
		for _, v := range s.versions {
			if v.ID == r.PathValue("id") {
				write(w, v)
				return
			}
		}
		http.NotFound(w, r)
	})
	bySum := func(v modrinthVersion) string { return v.Files[0].Hashes.SHA512 }
	s.HandleFunc("POST /version_files", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Hashes []string }
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		out := map[string]modrinthVersion{}
		for _, v := range s.versions {
			if slices.Contains(in.Hashes, bySum(v)) {
				out[bySum(v)] = v
			}
		}
		write(w, out)
	})
	s.HandleFunc("POST /version_files/update", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Hashes, Loaders []string
			GameVersions    []string `json:"game_versions"`
			VersionTypes    []string `json:"version_types"`
		}
		json.NewDecoder(r.Body).Decode(&in) //nolint:errcheck
		out := map[string]modrinthVersion{}
		for _, h := range in.Hashes {
			for _, have := range s.versions {
				for _, v := range s.versions {
					if bySum(have) == h && v.ProjectID == have.ProjectID && slices.Contains(in.VersionTypes, v.VersionType) &&
						slices.Contains(in.GameVersions, v.GameVersions[0]) && v.Published.After(out[h].Published) {
						out[h] = v
					}
				}
			}
		}
		write(w, out)
	})
	s.HandleFunc("GET /projects", func(w http.ResponseWriter, r *http.Request) {
		out := []modrinthProject{}
		for _, id := range list(r, "ids") {
			out = append(out, s.projects[id])
		}
		write(w, out)
	})
	return s
}

// ---------- a node that keeps files in memory ----------

type fakeNode struct {
	files map[string][]byte
	fail  string // fetching this version fails
}

func (n *fakeNode) Read(_ context.Context, p string, _ int64) ([]byte, error) {
	u, _ := url.Parse(p)
	if b, ok := n.files[u.Query().Get("path")]; ok {
		return b, nil
	}
	return nil, httpx.NotFound("File")
}

func (n *fakeNode) Do(_ context.Context, _, p string, in, out any) error {
	switch req := in.(type) {
	case nil:
		list := out.(*api.FileList)
		u, _ := url.Parse(p)
		for name, b := range n.files {
			if path.Dir(name) == u.Query().Get("path") {
				list.Entries = append(list.Entries, api.FileEntry{Name: path.Base(name), Path: name, Type: "file", Size: int64(len(b))})
			}
		}
	case nodeapi.FetchRequest:
		id := strings.TrimPrefix(req.URL, "https://cdn.modrinth.com/")
		if id == n.fail {
			return httpx.Conflict("The download failed.")
		}
		if _, there := n.files[req.Path]; there && req.Replace != req.Path {
			return httpx.Conflict("%s already exists.", req.Path)
		}
		if req.SHA512 != sum(content(id)) {
			return httpx.Conflict("wrong sum")
		}
		delete(n.files, req.Replace)
		n.files[req.Path] = content(id)
		out.(*api.FileEntry).Size = int64(len(content(id)))
	case nodeapi.HashRequest:
		res := out.(*nodeapi.HashResponse)
		res.SHA512 = map[string]string{}
		for _, p := range req.Paths {
			res.SHA512[p] = sum(n.files[p])
		}
	case api.FileOp:
		if req.Op == "rename" {
			n.files[req.To] = n.files[req.Path]
			delete(n.files, req.Path)
		} else {
			delete(n.files, req.Paths[0])
		}
	default:
		panic(fmt.Sprintf("%T", in))
	}
	return nil
}

func (n *fakeNode) names() string {
	var list []string
	for name := range n.files {
		if strings.HasPrefix(name, "/plugins/") {
			list = append(list, strings.TrimPrefix(name, "/plugins/"))
		}
	}
	slices.Sort(list)
	return strings.Join(list, " ")
}

// ---------- the fixture ----------

type fakeServers struct {
	core.Servers
	state string
	perms []string
}

func (f *fakeServers) Authorize(_ context.Context, _ core.Actor, id, perm string) (core.ServerRef, error) {
	if !slices.Contains(f.perms, perm) {
		return core.ServerRef{}, httpx.Forbidden("No %s.", perm)
	}
	return core.ServerRef{ID: id, State: api.ServerState(f.state)}, nil
}

type noTemplates struct{ t template.Template }

func (n noTemplates) Get(context.Context, string) (template.Template, error) { return n.t, nil }

type fixture struct {
	*testing.T
	svc     *Service
	src     *sources
	node    *fakeNode
	servers *fakeServers
	handler http.Handler
	server  string
	events  []string
	frames  int
	started time.Time
}

func (f *fixture) Record(_ context.Context, _ core.Actor, event string, _ *core.ServerRef, data map[string]any) {
	b, _ := json.Marshal(data)
	f.events = append(f.events, event+" "+string(b))
}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := t.Context()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := st.W.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users (id, username, email, password_hash, role, created_at) VALUES ('u', 'ana', 'a@example.com', '', 'admin', 0)`)
	exec(`INSERT INTO nodes (id, name, public_host, token_hash, port_start, port_end, created_at) VALUES ('n', 'n', '', 'x', 1, 2, 0)`)
	exec(`INSERT INTO servers (id, name, emblem, owner_id, node_id, template_id, template, variables, memory_mb, cpu_percent, disk_mb, created_at)
		VALUES ('s', 's', '', 'u', 'n', 't', '{}', '{"VERSION":"latest"}', 1, 0, 0, 0)`)

	f := &fixture{T: t, src: newSources(), node: &fakeNode{files: map[string][]byte{"/.game-version": []byte("26.3\n")}},
		servers: &fakeServers{state: "offline", perms: []string{api.PermFilesRead, api.PermFilesWrite}}, server: "s"}
	// The server is older than add-ons: its own template does not mention them.
	tpl := template.Template{Addons: &template.Addons{Kind: "plugin", Dir: "plugins", Loaders: []string{"paper", "bukkit"}, Hangar: "PAPER", VersionFile: ".game-version"}}
	f.svc = New(Options{Store: st, Servers: f.servers, Recorder: f, Templates: noTemplates{tpl},
		Node: func(string, string) (Node, error) { return f.node, nil }, Publish: func(api.Frame) { f.frames++ },
		Started: func(string) time.Time { return f.started }})
	ts := httptest.NewServer(f.src)
	t.Cleanup(ts.Close)
	f.svc.modrinth.base, f.svc.modrinth.http = ts.URL, ts.Client()
	f.svc.hangar.base, f.svc.hangar.http = ts.URL+"/hangar", ts.Client()
	mux := http.NewServeMux()
	f.svc.Routes(mux)
	f.handler = mux
	return f
}

// call sends a request and decodes the answer, or the error message, into out.
func (f *fixture) call(method, p string, in any, want int, out any) string {
	f.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		f.Fatal(err)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, "/api/servers/s/addons"+p, bytes.NewReader(body))
	f.handler.ServeHTTP(w, r.WithContext(core.WithActor(r.Context(), core.Actor{UserID: "u", Name: "ana"})))
	if w.Code != want {
		f.Fatalf("%s %s: %d %s, want %d", method, p, w.Code, w.Body, want)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			f.Fatal(err)
		}
	}
	var e api.Error
	if want >= 400 {
		json.Unmarshal(w.Body.Bytes(), &e) //nolint:errcheck
	}
	return e.Message
}

func (f *fixture) install(project string, want int) (c api.AddonChange, msg string) {
	f.Helper()
	msg = f.call("POST", "", api.InstallAddonRequest{Source: "modrinth", ProjectID: project}, want, &c)
	return c, msg
}

func (f *fixture) list(query string) map[string]api.Addon {
	f.Helper()
	var l api.AddonList
	f.call("GET", query, nil, 200, &l)
	out := map[string]api.Addon{}
	for _, a := range l.Items {
		out[a.Name] = a
	}
	return out
}

var paper = []string{"paper"}

// ---------- tests ----------

func TestInstallBringsDependencies(t *testing.T) {
	f := setup(t)
	f.servers.state = "running"
	// A circle, and a dependency that two others share.
	f.src.release("Shop", "shop2", "Shop.jar", "beta", 0, "26.3", paper)
	f.src.release("Shop", "shop1", "Shop.jar", "release", 1, "26.3", paper, "Vault", "Econ")
	f.src.release("Shop", "shop0", "Shop-old.jar", "release", 2, "1.8", paper)
	f.src.release("Econ", "econ1", "Econ-1.jar", "release", 1, "26.3", paper, "Vault", "Shop")
	f.src.release("Vault", "vault1", "Vault.jar", "release", 5, "26.3", []string{"bukkit"})

	c, _ := f.install("Shop", 200)
	if got := f.node.names(); got != "Econ-1.jar Shop.jar Vault.jar" {
		t.Fatalf("files: %s", got)
	}
	if len(c.Items) != 3 || c.Items[0].Name != "Shop" || c.Items[0].Version != "shop1" || c.Items[0].Dependency || !c.Items[1].Dependency {
		t.Errorf("items: %+v", c.Items)
	}
	if len(c.Warnings) != 1 || !strings.Contains(c.Warnings[0], "Restart") {
		t.Errorf("warnings: %q", c.Warnings)
	}
	if len(f.events) != 1 || !strings.Contains(f.events[0], `addon.install {"dependencies":["Econ econ1","Vault vault1"]`) || f.frames == 0 {
		t.Errorf("events: %q, frames %d", f.events, f.frames)
	}
	if _, msg := f.install("Shop", 409); !strings.Contains(msg, "already installed") {
		t.Error(msg)
	}
	have := f.list("")
	for name, want := range map[string][]string{"Vault": {"Econ", "Shop"}, "Shop": {"Econ"}, "Econ": {"Shop"}} {
		if !slices.Equal(have[name].NeededBy, want) {
			t.Errorf("%s is needed by %v, want %v", name, have[name].NeededBy, want)
		}
	}
	f.call("DELETE", "/"+have["Econ"].ID, nil, 204, nil)
	if have = f.list(""); !slices.Equal(have["Vault"].NeededBy, []string{"Shop"}) || have["Shop"].NeededBy == nil || len(have["Shop"].NeededBy) != 0 {
		t.Errorf("after removing Econ: %+v", have)
	}
	// Once somebody chooses a dependency it is no longer just one.
	if v := f.list("")["Vault"]; !v.Dependency || !v.Enabled || v.Missing || !strings.HasPrefix(v.Icon, "/api/addon-icons/") {
		t.Errorf("%+v", v)
	}
}

func TestNothingChangesWhenThePlanFails(t *testing.T) {
	f := setup(t)
	f.src.release("A", "a1", "A.jar", "release", 1, "26.3", paper, "B")
	f.src.release("B", "b1", "B.jar", "release", 1, "1.8", paper)
	if _, msg := f.install("A", 409); !strings.Contains(msg, "A needs B") || !strings.Contains(msg, "26.3") {
		t.Error(msg)
	}
	f.src.release("Same", "s1", "mine.jar", "release", 1, "26.3", paper)
	f.node.files["/plugins/mine.jar"] = []byte("by hand")
	if _, msg := f.install("Same", 409); !strings.Contains(msg, "mine.jar is already in the plugins folder") {
		t.Error(msg)
	}
	f.src.release("Zip", "z1", "pack.zip", "release", 1, "26.3", paper)
	if _, msg := f.install("Zip", 409); !strings.Contains(msg, "no .jar file") {
		t.Error(msg)
	}
	f.install("Nope", 404)
	f.call("POST", "", api.InstallAddonRequest{Source: "modrinth", ProjectID: "../x"}, 400, nil)
	f.call("POST", "", api.InstallAddonRequest{Source: "curse", ProjectID: "x"}, 400, nil)
	if got := f.node.names(); got != "mine.jar" || len(f.list("")) != 0 {
		t.Errorf("files: %s", got)
	}

	// An endless chain of dependencies.
	for i := range 30 {
		f.src.release(fmt.Sprint("C", i), fmt.Sprint("c", i), fmt.Sprint("c", i, ".jar"), "release", 1, "26.3", paper, fmt.Sprint("C", i+1))
	}
	if _, msg := f.install("C0", 409); !strings.Contains(msg, "more other add-ons") {
		t.Error(msg)
	}
}

func TestDownloadThatFailsHalfway(t *testing.T) {
	f := setup(t)
	f.src.release("A", "a1", "A.jar", "release", 1, "26.3", paper, "B")
	f.src.release("B", "b1", "B.jar", "release", 1, "26.3", paper)
	f.node.fail = "a1"
	if _, msg := f.install("A", 409); !strings.Contains(msg, "A could not be installed. The download failed. What it needs is already in place") {
		t.Error(msg)
	}
	f.node.fail = ""
	if c, _ := f.install("A", 200); len(c.Items) != 1 || f.node.names() != "A.jar B.jar" {
		t.Errorf("%+v", c)
	}
}

func TestUpdate(t *testing.T) {
	f := setup(t)
	f.src.release("A", "a1", "A-1.jar", "release", 5, "26.3", paper)
	c, _ := f.install("A", 200)
	id := c.Items[0].ID
	if u := f.list("?updates=1")["A"].Update; u != nil {
		t.Errorf("update to %+v", u)
	}
	f.src.release("A", "a2", "A-2.jar", "release", 3, "26.3", paper, "B")
	f.src.release("A", "a3", "A-3.jar", "beta", 1, "26.3", paper)
	f.src.release("A", "a4", "A-4.jar", "release", 0, "26.4", paper)
	f.src.release("B", "b1", "B.jar", "release", 3, "26.3", paper)
	f.svc.modrinth.cache = nil
	if u := f.list("?updates=1")["A"].Update; u == nil || u.VersionID != "a2" {
		t.Fatalf("update: %+v", u)
	}

	// Turned off, updated, and still off.
	off, newest := false, ""
	f.call("PATCH", "/"+id, api.UpdateAddonRequest{Enabled: &off}, 200, nil)
	if got := f.node.names(); got != "A-1.jar.disabled" {
		t.Fatal(got)
	}
	f.call("PATCH", "/"+id, api.UpdateAddonRequest{VersionID: &newest}, 200, &c)
	if got := f.node.names(); got != "A-2.jar.disabled B.jar" || c.Items[0].Version != "a2" || c.Items[0].Enabled || len(c.Items) != 2 {
		t.Fatalf("%s %+v", got, c)
	}
	on := true
	f.call("PATCH", "/"+id, api.UpdateAddonRequest{Enabled: &on}, 200, nil)
	f.call("PATCH", "/"+id, api.UpdateAddonRequest{VersionID: &newest}, 200, &c)
	if len(c.Warnings) != 1 || !strings.Contains(c.Warnings[0], "up to date") || f.node.names() != "A-2.jar B.jar" {
		t.Errorf("%s %+v", f.node.names(), c)
	}
	// Back to an old one on purpose.
	old := "a1"
	f.call("PATCH", "/"+id, api.UpdateAddonRequest{VersionID: &old}, 200, &c)
	if c.Items[0].Version != "a1" || f.node.names() != "A-1.jar B.jar" {
		t.Errorf("%s %+v", f.node.names(), c)
	}

	f.call("DELETE", "/"+id, nil, 204, nil)
	f.call("DELETE", "/"+id, nil, 404, nil)
	if got := f.node.names(); got != "B.jar" {
		t.Error(got)
	}
	want := []string{"addon.install", "addon.disable", "addon.update", "addon.enable", "addon.update", "addon.remove"}
	for i, e := range f.events {
		if i >= len(want) || !strings.HasPrefix(e, want[i]+" ") {
			t.Fatalf("events: %q", f.events)
		}
	}
}

func TestRestartNeeded(t *testing.T) {
	f := setup(t)
	f.src.release("A", "a1", "A.jar", "release", 1, "26.3", paper)
	f.src.release("Gone", "g1", "Gone.jar", "release", 1, "26.3", paper)
	want := func(when string, want bool) {
		t.Helper()
		var l api.AddonList
		if f.call("GET", "", nil, 200, &l); l.RestartNeeded != want {
			t.Errorf("%s: %v", when, l.RestartNeeded)
		}
	}
	restart := func() { time.Sleep(time.Millisecond); f.started = time.Now(); time.Sleep(time.Millisecond) }
	on := func(on bool) {
		t.Helper()
		f.call("PATCH", "/"+f.list("")["A"].ID, api.UpdateAddonRequest{Enabled: &on}, 200, nil)
	}
	f.install("A", 200)
	want("not running", false)
	restart()
	want("installed before the start", false)
	f.install("Gone", 200)
	want("installed", true)
	restart()
	want("restarted", false)
	on(false)
	want("switched off", true)
	restart()
	f.call("DELETE", "/"+f.list("")["A"].ID, nil, 204, nil)
	want("removed what the game did not load", false)
	f.call("DELETE", "/"+f.list("")["Gone"].ID, nil, 204, nil)
	want("removed", true)

	// The panel started anew and only has its log.
	clear(f.svc.last)
	want("nothing in the log", false)
	entry := func(event string, at time.Time) {
		t.Helper()
		if err := f.svc.Store.InsertActivities(t.Context(), []api.Activity{{Event: event, ServerID: "s", ActorName: "ana", At: at}}); err != nil {
			t.Fatal(err)
		}
	}
	entry("addon.remove", f.started.Add(time.Second))
	entry("server.power", f.started.Add(2*time.Second))
	clear(f.svc.last)
	want("in the log", true)
	f.started = f.started.Add(time.Minute)
	want("restarted after the log", false)
}

func TestFilesChangedByHand(t *testing.T) {
	f := setup(t)
	f.src.release("A", "a1", "A.jar", "release", 5, "26.3", paper)
	f.src.release("A", "a2", "A-2.jar", "release", 3, "26.3", paper)
	f.src.release("B", "b1", "B.jar", "release", 3, "26.3", paper, "A")
	old := "a1"
	var c api.AddonChange
	f.call("POST", "", api.InstallAddonRequest{Source: "modrinth", ProjectID: "A", VersionID: old}, 200, &c)
	id := c.Items[0].ID

	f.node.files["/plugins/A.jar"] = []byte("something else entirely")
	f.node.files["/plugins/notes.txt"] = []byte("x")
	var l api.AddonList
	f.call("GET", "", nil, 200, &l)
	if !l.Items[0].Missing || !slices.Equal(l.Unmanaged, []string{"A.jar"}) || l.GameVersion != "26.3" || !slices.Equal(l.Sources, []string{"modrinth", "hangar"}) {
		t.Errorf("%+v", l)
	}
	// Removing it leaves the other file alone.
	f.call("DELETE", "/"+id, nil, 204, nil)
	if f.node.names() != "A.jar notes.txt" {
		t.Error(f.node.names())
	}

	// Somebody uploads the real thing: it is recognised, also as a dependency.
	delete(f.node.files, "/plugins/A.jar")
	f.node.files["/plugins/renamed.jar"] = content("a1")
	if c, _ := f.install("B", 200); len(c.Items) != 1 {
		t.Errorf("installed A twice: %+v", c)
	}
	if a := f.list("")["A"]; !slices.Equal(a.NeededBy, []string{"B"}) {
		t.Errorf("a recognised file is needed by %v", a.NeededBy)
	}
	if a := f.list("?updates=1")["A"]; a.File != "plugins/renamed.jar" || a.Version != "a1" || a.Update == nil || a.Missing {
		t.Errorf("%+v", a)
	}
	// A newer one takes its place by hand.
	delete(f.node.files, "/plugins/renamed.jar")
	f.node.files["/plugins/A-2.jar"] = content("a2")
	if a := f.list("")["A"]; !a.Missing {
		t.Errorf("%+v", a)
	}
	if a := f.list("?updates=1")["A"]; a.Missing || a.Version != "a2" || a.Update != nil {
		t.Errorf("%+v", a)
	}
}

func TestUnknownGameVersion(t *testing.T) {
	f := setup(t)
	delete(f.node.files, "/.game-version")
	f.src.release("A", "a1", "A.jar", "release", 1, "26.3", paper)
	if _, msg := f.install("A", 409); !strings.Contains(msg, "does not know which version of the game") || !strings.Contains(msg, "settings") || strings.Contains(strings.ToLower(msg), "reinstall") {
		t.Error(msg)
	}
	f.call("POST", "", api.InstallAddonRequest{Source: "modrinth", ProjectID: "A", VersionID: "a1"}, 200, nil)
	f.node.files["/.game-version"] = []byte("$(rm -rf /)")
	var l api.AddonList
	if f.call("GET", "?updates=1", nil, 200, &l); l.GameVersion != "" {
		t.Error(l.GameVersion)
	}
}

// After an import the setting may name another version than the files have.
func TestVersionNobodyKnows(t *testing.T) {
	f := setup(t)
	if _, err := f.svc.Store.W.ExecContext(t.Context(), `UPDATE servers SET variables = '{"VERSION":"26.3"}', unknown_version = 'VERSION'`); err != nil {
		t.Fatal(err)
	}
	f.src.release("A", "a1", "A.jar", "release", 1, "26.3", paper)
	if _, msg := f.install("A", 409); !strings.Contains(msg, "enter the version it really has") {
		t.Error(msg)
	}
	var l api.AddonList
	if f.call("GET", "?updates=1", nil, 200, &l); l.GameVersion != "" {
		t.Error(l.GameVersion)
	}
}

func TestSourceTrouble(t *testing.T) {
	f := setup(t)
	f.src.release("A", "a1", "A.jar", "release", 1, "26.3", paper)
	f.src.status = 503
	if _, msg := f.install("A", 502); !strings.Contains(msg, "Modrinth has a problem right now") {
		t.Error(msg)
	}
	f.src.status = 429
	if _, msg := f.install("A", 502); !strings.Contains(msg, "30 seconds") {
		t.Error(msg)
	}
	f.src.status, f.src.calls = 0, nil
	f.install("A", 502)
	if len(f.src.calls) != 0 {
		t.Errorf("asked although told to wait: %v", f.src.calls)
	}
	f.call("GET", "", nil, 200, nil) // what is installed needs no source
}

func TestPermissionsAndState(t *testing.T) {
	f := setup(t)
	f.src.release("A", "a1", "A.jar", "release", 1, "26.3", paper)
	f.servers.perms = []string{api.PermFilesRead}
	f.call("GET", "", nil, 200, nil)
	f.install("A", 403)
	f.call("DELETE", "/x", nil, 403, nil)
	f.servers.perms = nil
	f.call("GET", "", nil, 403, nil)
	f.call("GET", "/search?q=x", nil, 403, nil)
	f.call("GET", "/projects/modrinth/A", nil, 403, nil)
	f.servers.perms, f.servers.state = []string{api.PermFilesWrite}, "installing"
	f.install("A", 409)

	f.servers.perms = []string{api.PermFilesRead}
	f.svc.Templates = noTemplates{}
	var l api.AddonList
	f.call("GET", "", nil, 200, &l)
	if l.Supported || l.Items == nil || l.Unmanaged == nil || l.Sources == nil {
		t.Errorf("%+v", l)
	}
}

func TestHangar(t *testing.T) {
	f := setup(t)
	project := func(id int, name string) string {
		return fmt.Sprintf(`{"id":%d,"name":%q,"namespace":{"owner":"Via","slug":%q},"category":"admin_tools","avatarUrl":"https://hangarcdn.papermc.io/a.webp"}`, id, name, name)
	}
	version := func(id, projectID int, channel, needs, external string) string {
		return fmt.Sprintf(`{"id":%d,"projectId":%d,"name":"v%d","createdAt":"2026-12-01T00:00:00Z","channel":{"name":%q},
			"downloads":{"PAPER":{"fileInfo":{"name":"P%d.jar","sizeBytes":3,"sha256Hash":"%064d"},"externalUrl":%s,"downloadUrl":"https://hangarcdn.papermc.io/%d"}},
			"pluginDependencies":{"PAPER":[%s]},"platformDependencies":{"PAPER":["26.3"]}}`, id, projectID, id, channel, projectID, id, external, id, needs)
	}
	text := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) } //nolint:errcheck
	}
	f.src.HandleFunc("GET /hangar/projects/12", text(project(12, "ViaBackwards")))
	f.src.HandleFunc("GET /hangar/projects/12/versions", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("channel") == "Release" {
			fmt.Fprintf(w, `{"result":[%s]}`, version(2, 12, "Release", `{"name":"ViaVersion","projectId":31,"required":true},{"name":"Paid","projectId":null,"required":true,"externalUrl":"https://example.com/paid"},{"name":"No","projectId":9,"required":false}`, "null"))
			return
		}
		fmt.Fprintf(w, `{"result":[%s]}`, version(1, 12, "Snapshot", "", "null"))
	})
	f.src.HandleFunc("GET /hangar/projects/31", text(project(31, "ViaVersion")))
	f.src.HandleFunc("GET /hangar/projects/31/versions", text(`{"result":[`+version(3, 31, "Release", "", `"https://github.com/x"`)+`]}`))

	install := func(want int) (c api.AddonChange, msg string) {
		msg = f.call("POST", "", api.InstallAddonRequest{Source: "hangar", ProjectID: "12"}, want, &c)
		return c, msg
	}
	if _, msg := install(409); !strings.Contains(msg, "ViaVersion v3 is not kept on Hangar") || !strings.Contains(msg, "https://github.com/x") {
		t.Error(msg)
	}
	// The dependency is there already, from the other source.
	f.src.release("ViaVersion", "via1", "ViaVersion.jar", "release", 1, "26.3", paper)
	f.install("ViaVersion", 200)
	var plan struct{ url, sum string }
	f.svc.Node = func(string, string) (Node, error) { return fetchSpy{f.node, &plan}, nil }
	c, _ := install(200)
	if len(c.Items) != 1 || c.Items[0].Version != "v2" || c.Items[0].URL != "https://hangar.papermc.io/Via/ViaBackwards" || !strings.Contains(strings.Join(c.Warnings, " "), "also needs Paid") {
		t.Errorf("%+v", c)
	}
	if a := f.list("")["ViaVersion"]; a.Source != "modrinth" || !slices.Equal(a.NeededBy, []string{"ViaBackwards"}) {
		t.Errorf("across sources: %+v", a)
	}
	if plan.url != "https://hangarcdn.papermc.io/2" || len(plan.sum) != 64 {
		t.Errorf("%+v", plan)
	}
}

// fetchSpy accepts files whose content the test does not have.
type fetchSpy struct {
	*fakeNode
	got *struct{ url, sum string }
}

func (n fetchSpy) Do(ctx context.Context, method, p string, in, out any) error {
	if req, ok := in.(nodeapi.FetchRequest); ok {
		n.got.url, n.got.sum = req.URL, req.SHA256
		n.files[req.Path] = []byte("abc")
		out.(*api.FileEntry).Size = 3
		return nil
	}
	return n.fakeNode.Do(ctx, method, p, in, out)
}

func TestNewestPrefersReleasesAndTheBestLoader(t *testing.T) {
	f := fit{Addons: template.Addons{Loaders: []string{"paper", "bukkit"}}}
	v := func(id, channel, loader string, hours int) version {
		return version{ID: id, Channel: channel, Loaders: []string{loader}, Compatible: true, Published: day.Add(-time.Duration(hours) * time.Hour)}
	}
	list := []version{v("beta", "beta", "paper", 0), v("bukkit", "release", "bukkit", 1), v("paper", "release", "paper", 2), v("old", "release", "paper", 100)}
	if got, _ := newest(f, list, channels("release")); got.ID != "paper" {
		t.Error(got.ID)
	}
	if got, _ := newest(f, list, channels("beta")); got.ID != "beta" {
		t.Error(got.ID)
	}
	if got, _ := newest(f, []version{list[1], list[3]}, channels("release")); got.ID != "bukkit" {
		t.Error("an old version for a better loader won:", got.ID)
	}
}

func TestJarName(t *testing.T) {
	for in, want := range map[string]string{
		"ViaVersion-5.13.2.jar": "ViaVersion-5.13.2.jar", "a b+1 [x](y).JAR": "a b+1 [x](y).jar", "../../etc/x.jar": "x.jar", `..\x.jar`: "x.jar",
		"$(reboot);'.jar": "_(reboot)_.jar", ".jar": "", "x.jar.exe": "", "日本.jar": "", "a\x00b.jar": "a_b.jar", "..jar": "", "-rf.jar": "rf.jar",
	} {
		if got := jarName(in); got != want {
			t.Errorf("jarName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIcons(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...)
	served := 0
	cdn := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served++
		switch r.URL.Path {
		case "/a.png":
			w.Write(png) //nolint:errcheck
		case "/a.svg":
			w.Header().Set("Content-Type", "image/png")
			io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg"><script>1</script></svg>`) //nolint:errcheck
		case "/big.png":
			w.Write(append(png, make([]byte, maxIcon)...)) //nolint:errcheck
		}
	}))
	defer cdn.Close()
	i := newIcons()
	u, _ := url.Parse(cdn.URL)
	i.http, i.hosts = cdn.Client(), []string{u.Host}
	mux := http.NewServeMux()
	mux.Handle("GET /api/addon-icons/{key}", httpx.Handle(i.serve))
	get := func(p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		return w
	}
	link := i.link(cdn.URL + "/a.png")
	for range 2 {
		if w := get(link); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), png) {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
	}
	if served != 1 {
		t.Errorf("fetched %d times", served)
	}
	for _, bad := range []string{"/a.svg", "/big.png", "/none"} {
		if w := get(i.link(cdn.URL + bad)); w.Code != 404 {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	if w := get(link[:len(link)-4] + "AAAA"); w.Code != 404 {
		t.Error("a changed key was accepted")
	}
	for _, bad := range []string{"https://example.com/a.png", "http://" + u.Host + "/a.png", "", "https://x@" + u.Host + "/a.png"} {
		if l := i.link(bad); l != "" {
			t.Errorf("%q got a link", bad)
		}
	}
}

// Answers about popular projects take a megabyte each, and anybody with a
// server can ask for hundreds of them.
func TestTheCacheIsLimitedInSize(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%q", strings.Repeat("a", 1<<20))
	}))
	defer ts.Close()
	c := client{base: ts.URL, http: ts.Client()}
	for i := range 40 {
		var out string
		if err := c.call(t.Context(), fmt.Sprint("/", i%30), nil, &out, time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	size := 0
	for _, v := range c.cache {
		size += len(v.body)
	}
	if size > maxCachedBytes || size != c.size || len(c.cache) < 10 {
		t.Errorf("%d answers of %d bytes are kept, counted as %d", len(c.cache), size, c.size)
	}
}
