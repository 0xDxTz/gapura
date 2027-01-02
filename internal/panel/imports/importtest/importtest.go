// Package importtest imitates the API of an old panel for tests: Pterodactyl
// 1.x, 2.0 or Pelican 1.0, with one node (Wings) and real files. It was written
// after the sources of these programs and is not one of them.
package importtest

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var tokens atomic.Int64 // the clock of Windows is too coarse to tell two links apart

//go:embed testdata/*.json
var testdata embed.FS

const (
	Pterodactyl1 = "pterodactyl 1"
	Pterodactyl2 = "pterodactyl 2"
	Pelican      = "pelican 1"
)

type object = map[string]any

// Panel is an old panel with four servers: "Survival" (Paper), "Fork" (an egg
// that inherits from Paper, suspended), "Broken" (an egg without a start
// command) and "Echo" (a shell script that repeats what it is told).
type Panel struct {
	URL, NodeURL       string
	ApplicationKey     string
	ClientKey          string
	Survival, Fork     string // uuids
	Broken, Echo       string
	Running            map[string]bool
	Suspended          map[string]bool // Pterodactyl then answers nothing about it, Pelican only its files
	ClientIsAdmin      bool
	Unreadable         map[string]bool // resources the application key may not read
	flavour            string
	t                  testing.TB
	dir                string
	users, nodes, srvs []object
	eggs               []object
	mu                 sync.Mutex
	changes            []string
	requests           int
	links              map[string]string                                 // token -> path
	Fault              func(w http.ResponseWriter, r *http.Request) bool // true = it has answered
	Denied             map[string]bool                                   // files that its eggs keep out of archives; the list still has them
	Download           func(w http.ResponseWriter, r *http.Request, file string) bool
}

func New(t testing.TB, flavour string) *Panel {
	p := &Panel{t: t, flavour: flavour, dir: t.TempDir(), ClientIsAdmin: true, Running: map[string]bool{}, Suspended: map[string]bool{}, Unreadable: map[string]bool{}, links: map[string]string{},
		ApplicationKey: "ptla_" + strings.Repeat("a", 43), ClientKey: "ptlc_" + strings.Repeat("c", 43)}
	if flavour == Pelican {
		p.ApplicationKey, p.ClientKey = "papp_"+strings.Repeat("a", 43), "pacc_"+strings.Repeat("c", 43)
	}
	for name, v := range map[string]*[]object{"users": &p.users, "nodes": &p.nodes, "servers": &p.srvs, "eggs": &p.eggs} {
		b, err := testdata.ReadFile("testdata/" + name + ".json")
		if err == nil {
			err = json.Unmarshal(b, v)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	panel, node := httptest.NewServer(http.HandlerFunc(p.serve)), httptest.NewServer(http.HandlerFunc(p.wings))
	t.Cleanup(panel.Close)
	t.Cleanup(node.Close)
	p.URL, p.NodeURL = panel.URL, node.URL
	u, _ := url.Parse(node.URL)
	p.nodes[0]["fqdn"] = u.Hostname()
	uuid := func(i int) string { return p.srvs[i]["uuid"].(string) }
	p.Survival, p.Fork, p.Broken, p.Echo = uuid(0), uuid(1), uuid(2), uuid(3)
	p.Running[p.Survival], p.Suspended[p.Fork] = true, true

	p.Write(p.Survival, "server.jar", "the jar of the old panel")
	p.Write(p.Survival, "eula.txt", "#By changing the setting below to TRUE you are indicating your agreement to our EULA\n#Tue Jan 06 12:00:00 UTC 2026\neula=true\n")
	p.Write(p.Survival, "server.properties", "#Minecraft server properties\nmotd=\\u00A7aCaf\\u00E9 \\=)\nwhite-list=true\nmax-players=77\ndifficulty=hard\ngamemode=survival\nonline-mode=true\nserver-port=25565\nview-distance=12\n")
	p.Write(p.Survival, "world/level.dat", strings.Repeat("world ", 1000))
	p.Write(p.Survival, "plugins/Example.jar", "plugin")
	p.Write(p.Fork, "fork.jar", "fork")
	p.Write(p.Fork, "eula.txt", "eula=false\n")
	p.Write(p.Echo, "bot.json", "{\n  \"listen\": { \"port\": 1 },\n  \"greeting\": \"hello\"\n}\n")
	p.Write(p.Echo, "bot.sh", "cat bot.json memory.txt\necho \"Listening on $SERVER_PORT and $2 as $1\"\nwhile read -r line; do\n  [ \"$line\" != stop ] || exit 0\n  echo \"echo: $line\"\ndone\n")
	p.Write(p.Echo, "memory.txt", "it remembers\n")
	return p
}

// Write puts a file into the directory of a server.
func (p *Panel) Write(uuid, name, content string) {
	path := filepath.Join(p.dir, uuid, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

// Remove deletes a file there.
func (p *Panel) Remove(uuid, name string) {
	if err := os.Remove(filepath.Join(p.dir, uuid, name)); err != nil {
		p.t.Fatal(err)
	}
}

// Clear deletes a file or folder there, if it is there.
func (p *Panel) Clear(uuid, name string) {
	if err := os.RemoveAll(filepath.Join(p.dir, uuid, name)); err != nil {
		p.t.Fatal(err)
	}
}

// Set gives a server another value for a setting.
func (p *Panel) Set(uuid, key, value string) {
	for _, s := range p.srvs {
		if s["uuid"] == uuid {
			s["container"].(object)["environment"].(object)[key] = value
		}
	}
}

// Start gives a server a start command of its own.
func (p *Panel) Start(uuid, command string) {
	for _, s := range p.srvs {
		if s["uuid"] == uuid {
			s["container"].(object)["startup_command"] = command
		}
	}
}

// Jar is as much of a server jar as it takes to tell its version.
func Jar(name, content string) string {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range [][2]string{{"META-INF/MANIFEST.MF", "Manifest-Version: 1.0\n"}, {name, content}, {"net/minecraft/server/Main.class", "\xca\xfe\xba\xbe"}} {
		w, err := zw.Create(f[0])
		if err == nil {
			_, err = io.WriteString(w, f[1])
		}
		if err != nil {
			panic(err)
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return b.String()
}

// Link makes a symbolic link there.
func (p *Panel) Link(uuid, name, target string) {
	if err := os.Symlink(target, filepath.Join(p.dir, uuid, name)); err != nil {
		p.t.Fatal(err)
	}
}

// Names lists the root directory of a server.
func (p *Panel) Names(uuid string) []string {
	names := []string{}
	entries, _ := os.ReadDir(filepath.Join(p.dir, uuid))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// AddUsers makes the list longer than a page.
func (p *Panel) AddUsers(n int) {
	for i := range n {
		u := maps.Clone(p.users[1])
		u["id"], u["username"], u["email"] = 1000+i, fmt.Sprintf("player%03d", i), fmt.Sprintf("player%03d@example.test", i)
		p.users = append(p.users, u)
	}
}

// Changes are all requests that change something over there, as "METHOD path body".
func (p *Panel) Changes() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.changes)
}

func (p *Panel) Requests() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.requests
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

// Fail answers like the exception handlers of these panels.
func Fail(w http.ResponseWriter, status int, code, detail string) {
	reply(w, status, object{"errors": []object{{"code": code, "status": strconv.Itoa(status), "detail": detail}}})
}

// TooMany is what Laravel's rate limiter answers.
func TooMany(w http.ResponseWriter, retryAfter int) {
	w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	w.Header().Set("X-RateLimit-Limit", "256")
	w.Header().Set("X-RateLimit-Remaining", "0")
	Fail(w, http.StatusTooManyRequests, "TooManyRequestsHttpException", "Too Many Attempts.")
}

func (p *Panel) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(strings.NewReader(string(body)))
	p.mu.Lock()
	p.requests++
	if r.Method != http.MethodGet {
		p.changes = append(p.changes, r.Method+" "+r.URL.Path+" "+string(body))
	}
	p.mu.Unlock()
	if p.Fault != nil && p.Fault(w, r) {
		return
	}
	kind, path, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/"), "/")
	key := map[string]string{"application": p.ApplicationKey, "client": p.ClientKey}[kind]
	switch {
	case !ok || key == "":
		http.Error(w, "<!DOCTYPE html><title>Not Found</title>", http.StatusNotFound)
	case !p.routed(kind, path): // Laravel looks for the route before it looks at the key
		Fail(w, 404, "NotFoundHttpException", "The route could not be found.")
	case r.Header.Get("Authorization") != "Bearer "+key:
		Fail(w, 401, "AuthenticationException", "Unauthenticated.")
	case kind == "application":
		p.application(w, r, strings.Split(path, "/"))
	default:
		p.client(w, r, body, strings.Split(path, "/"))
	}
}

func (p *Panel) routed(kind, path string) bool {
	first, _, _ := strings.Cut(path, "/")
	switch first {
	case "nests":
		return p.flavour == Pterodactyl1
	case "eggs":
		return p.flavour != Pterodactyl1
	case "roles":
		return p.flavour == Pelican
	case "users", "nodes":
		return kind == "application"
	case "account":
		return kind == "client"
	}
	return first == "servers"
}

// ---------- application API ----------

func (p *Panel) application(w http.ResponseWriter, r *http.Request, path []string) {
	if p.Unreadable[path[0]] || (len(path) > 2 && p.Unreadable[path[2]]) {
		Fail(w, 403, "AccessDeniedHttpException", "This action is unauthorized.")
		return
	}
	include := strings.Split(r.URL.Query().Get("include"), ",")
	switch {
	case path[0] == "users":
		p.list(w, r, "user", p.users, func(o object) object {
			if p.flavour == Pelican {
				delete(o, "first_name")
				delete(o, "last_name")
				delete(o, "avatar")
				o["is_managed_externally"], o["2fa_enabled"] = false, o["2fa"]
			}
			return p.related(o, nil)
		})
	case path[0] == "nodes":
		p.list(w, r, "node", p.nodes, func(o object) object { return p.related(o, nil) })
	case path[0] == "roles":
		p.list(w, r, "role", nil, nil)
	case path[0] == "servers":
		p.list(w, r, "server", p.srvs, func(o object) object { return p.server(o, include) })
	case path[0] == "nests" && len(path) == 1:
		p.list(w, r, "nest", []object{{"id": 1, "name": "Minecraft"}}, func(o object) object { return o })
	case len(path) == 4 && path[0] == "nests" && path[1] == "1" && path[2] == "eggs", len(path) == 2 && path[0] == "eggs":
		for _, e := range p.eggs {
			if fmt.Sprint(e["id"]) == path[len(path)-1] {
				reply(w, 200, object{"object": "egg", "attributes": p.egg(maps.Clone(e), include)})
				return
			}
		}
		Fail(w, 404, "NotFoundHttpException", "The requested resource could not be found on the server.")
	default:
		Fail(w, 404, "NotFoundHttpException", "The route could not be found.")
	}
}

func (p *Panel) list(w http.ResponseWriter, r *http.Request, kind string, all []object, shape func(object) object) {
	per, page := 50, 1
	if n, err := strconv.Atoi(r.URL.Query().Get("per_page")); err == nil {
		per = n
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil {
		page = n
	}
	if p.flavour == Pterodactyl2 && per > 100 {
		Fail(w, 422, "ValidationException", "The per page field must not be greater than 100.")
		return
	}
	last := max(1, (len(all)+per-1)/per)
	data := []object{}
	for i := (page - 1) * per; i < min(page*per, len(all)); i++ {
		data = append(data, object{"object": kind, "attributes": shape(maps.Clone(all[i]))})
	}
	links := object{}
	if page < last {
		links["next"] = fmt.Sprintf("%s%s?page=%d", p.URL, r.URL.Path, page+1)
	}
	reply(w, 200, object{"object": "list", "data": data, "meta": object{"pagination": object{
		"total": len(all), "count": len(data), "per_page": per, "current_page": page, "total_pages": last, "links": links}}})
}

// related adds relationships as each panel does when there are none.
func (p *Panel) related(o, rel object) object {
	switch {
	case len(rel) > 0:
		o["relationships"] = rel
	case p.flavour == Pterodactyl2:
		o["relationships"] = []any{}
	default:
		delete(o, "relationships")
	}
	return o
}

var null = object{"object": "null_resource", "attributes": nil}

func (p *Panel) server(o object, include []string) object {
	have, rel := o["relationships"].(object), object{}
	for _, name := range []string{"allocations", "subusers", "databases"} {
		if slices.Contains(include, name) {
			rel[name] = have[name]
			if p.Unreadable[name] {
				rel[name] = null
			}
		}
	}
	switch p.flavour {
	case Pterodactyl1:
		o["nest"] = 1
	case Pelican:
		c := maps.Clone(o["container"].(object))
		delete(c, "skip_scripts")
		o["container"] = c
		l := maps.Clone(o["limits"].(object))
		l["oom_killer"] = false
		o["limits"] = l
	}
	return p.related(o, rel)
}

func (p *Panel) egg(o object, include []string) object {
	config, script := o["config"].(object), o["script"].(object)
	variables := []object{}
	for _, v := range o["variables"].([]any) {
		v := maps.Clone(v.(object))
		switch p.flavour {
		case Pterodactyl1:
			delete(v, "sort_order")
		case Pelican:
			delete(v, "sort_order")
			v["sort"], v["rules"] = v["id"], strings.Split(v["rules"].(string), "|")
		}
		variables = append(variables, object{"object": "egg_variable", "attributes": v})
	}
	delete(o, "variables")
	parent, inherits := config["extends"].(float64)
	var from object
	if inherits {
		from = p.eggs[int(parent)-1]
	}
	rel := object{}
	if slices.Contains(include, "variables") {
		rel["variables"] = object{"object": "list", "data": variables}
	}
	if p.flavour == Pelican { // fills in what is inherited
		if inherits {
			config, script = maps.Clone(from["config"].(object)), maps.Clone(from["script"].(object))
			config["extends"], script["extends"] = parent, parent
		}
		o["config"], o["script"] = config, script
		o["icon"], o["features"], o["tags"] = nil, []string{}, []string{}
		if strings.Contains(o["name"].(string), "Paper") {
			o["features"] = []string{"eula", "java_version", "pid_limit"}
		}
		o["startup_commands"] = object{"Default": o["startup"]}
		return p.related(o, rel)
	}
	for name, own := range map[string]object{"config": config, "script": script} {
		if !slices.Contains(include, name) {
			continue
		}
		rel[name] = null
		if inherits {
			attributes := maps.Clone(from[name].(object))
			delete(attributes, "extends")
			delete(attributes, "file_denylist")
			rel[name] = object{"object": nil, "attributes": attributes}
		}
		_ = own
	}
	if p.flavour == Pterodactyl1 {
		o["nest"] = 1
	}
	return p.related(o, rel)
}

// ---------- client API ----------

func (p *Panel) client(w http.ResponseWriter, r *http.Request, body []byte, path []string) {
	if path[0] == "account" {
		attributes := object{"id": 1, "admin": p.ClientIsAdmin, "username": "admin", "email": "admin@example.test", "language": "en"}
		if p.flavour == Pelican {
			attributes["root_admin"] = p.ClientIsAdmin
		}
		reply(w, 200, object{"object": "user", "attributes": attributes})
		return
	}
	if len(path) < 3 || !slices.ContainsFunc(p.srvs, func(s object) bool { return s["uuid"] == path[1] }) {
		Fail(w, 404, "NotFoundHttpException", "The requested resource could not be found on the server.")
		return
	}
	uuid := path[1]
	if uuid == p.Broken && path[2] != "schedules" { // its installation is not complete
		Fail(w, 409, "ServerStateConflictException", "This server has not yet completed its installation process, please try again later.")
		return
	}
	if p.Suspended[uuid] && (p.flavour != Pelican || !strings.HasPrefix(path[2], "files")) {
		Fail(w, 409, "ServerStateConflictException", "This server is currently suspended and the functionality requested is unavailable.")
		return
	}
	root := filepath.Join(p.dir, uuid)
	switch r.Method + " " + strings.Join(path[2:], "/") {
	case "GET resources":
		state := "offline"
		if p.Running[uuid] {
			state = "running"
		}
		reply(w, 200, object{"object": "stats", "attributes": object{"current_state": state, "is_suspended": false,
			"resources": object{"memory_bytes": 1 << 30, "cpu_absolute": 12.5, "disk_bytes": 1 << 20, "network_rx_bytes": 1, "network_tx_bytes": 2, "uptime": 3600000}}})
	case "GET schedules":
		data := []object{}
		if uuid == p.Survival {
			data = append(data, object{"object": "server_schedule", "attributes": object{"id": 1, "name": "Nightly restart", "is_active": true}})
		}
		reply(w, 200, object{"object": "list", "data": data})
	case "GET files/contents":
		b, err := os.ReadFile(filepath.Join(root, filepath.Clean("/"+r.URL.Query().Get("file"))))
		if err != nil {
			Fail(w, 404, "DaemonConnectionException", "An error occurred on the remote host: The requested resources was not found on the system.. (request id: <nil>)")
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Write(b) //nolint:errcheck
	case "GET files/list":
		entries, _ := os.ReadDir(root)
		data := []object{}
		for _, e := range entries {
			data = append(data, p.file(e))
		}
		reply(w, 200, object{"object": "list", "data": data})
	case "POST files/compress":
		var req struct {
			Root            string
			Files           []string
			Name, Extension string
		}
		if err := json.Unmarshal(body, &req); err != nil || len(req.Files) == 0 {
			Fail(w, 422, "DaemonConnectionException", "An error occurred on the remote host: No files were passed through to be compressed.. (request id: <nil>)")
			return
		}
		name := "archive-" + strings.ReplaceAll(time.Now().Format(time.RFC3339), ":", "")
		if p.flavour == Pelican && req.Name != "" {
			name = req.Name
		}
		if err := pack(root, name+".tar.gz", req.Files, p.flavour == Pelican, p.Denied); err != nil {
			p.t.Error(err)
		}
		info, err := os.Stat(filepath.Join(root, name+".tar.gz"))
		if err != nil {
			p.t.Error(err)
			return
		}
		reply(w, 200, p.file(fs.FileInfoToDirEntry(info)))
	case "GET files/download":
		token := fmt.Sprintf("eyJ0eXAiOiJKV1QifQ.%d.signature", tokens.Add(1))
		p.mu.Lock()
		p.links[token] = filepath.Join(root, filepath.Clean("/"+r.URL.Query().Get("file")))
		p.mu.Unlock()
		reply(w, 200, object{"object": "signed_url", "attributes": object{"url": p.NodeURL + "/download/file?token=" + token}})
	case "POST files/delete":
		var req struct {
			Root  string
			Files []string
		}
		json.Unmarshal(body, &req) //nolint:errcheck
		for _, f := range req.Files {
			if err := os.Remove(filepath.Join(root, filepath.Clean("/"+f))); err != nil {
				p.t.Error(err)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		Fail(w, 404, "NotFoundHttpException", "The route could not be found.")
	}
}

func (p *Panel) file(e fs.DirEntry) object {
	info, err := e.Info()
	if err != nil {
		return object{}
	}
	size := info.Size()
	if e.IsDir() { // as Linux says, where Wings runs; Windows says 0
		size = 4096
	}
	mime := "text/plain; charset=utf-8"
	if e.IsDir() {
		mime = "inode/directory"
	}
	at := info.ModTime().UTC().Format(time.RFC3339)
	return object{"object": "file_object", "attributes": object{"name": info.Name(), "mode": info.Mode().String(), "mode_bits": fmt.Sprintf("%o", info.Mode().Perm()),
		"size": size, "is_file": !e.IsDir(), "is_symlink": info.Mode()&fs.ModeSymlink != 0, "mimetype": mime, "created_at": at, "modified_at": at}}
}

// pack writes the archive as Wings does. That of Pterodactyl leaves out
// folders, so empty ones get lost.
func pack(root, name string, files []string, folders bool, denied map[string]bool) error {
	out, err := os.OpenFile(filepath.Join(root, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	zw := gzip.NewWriter(out)
	tw := tar.NewWriter(zw)
	for _, f := range files {
		err := filepath.WalkDir(filepath.Join(root, f), func(path string, d fs.DirEntry, err error) error {
			if err != nil || (d.IsDir() && !folders) || denied[d.Name()] {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			target := ""
			if info.Mode()&fs.ModeSymlink != 0 {
				if target, err = os.Readlink(path); err != nil {
					return err
				}
			}
			h, err := tar.FileInfoHeader(info, target)
			if err != nil {
				return err
			}
			if h.Name, err = filepath.Rel(root, path); err != nil {
				return err
			}
			if err := tw.WriteHeader(h); err != nil || !info.Mode().IsRegular() {
				return err
			}
			b, err := os.ReadFile(path)
			if err == nil {
				_, err = tw.Write(b)
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return zw.Close()
}

// wings is the old node: it only hands out what a signed link names, once per
// link, except on Pelican.
func (p *Panel) wings(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	p.mu.Lock()
	file, ok := p.links[token]
	if p.flavour != Pelican {
		delete(p.links, token)
	}
	p.mu.Unlock()
	if r.Header.Get("Authorization") != "" {
		p.t.Error("a key of the panel was sent to a node")
	}
	if r.URL.Path != "/download/file" || !ok {
		reply(w, 404, object{"error": "The requested resource was not found on this server."})
		return
	}
	if p.Download != nil && p.Download(w, r, file) {
		return
	}
	info, err := os.Stat(file)
	if err != nil {
		reply(w, 404, object{"error": "The requested resource was not found on this server."})
		return
	}
	f, err := os.Open(file)
	if err != nil {
		p.t.Error(err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Content-Type", "application/octet-stream")
	io.Copy(w, f) //nolint:errcheck
}
