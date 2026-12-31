package status

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/store"
)

type servers struct {
	state      string
	closedPort int
	lookups    atomic.Int32
}

func (s *servers) Describe(srv store.Server) (api.Server, error) {
	s.lookups.Add(1)
	return api.Server{ID: srv.ID, Name: srv.Name, Description: "secret plans", OwnerName: "owner", NodeName: "attic", Game: "Minecraft", Color: "#123456",
		Emblem: "kawung", State: s.state, ClosedPort: s.closedPort, Address: "play.example.com:25565", Ports: []api.ServerPort{{Name: "rcon", Port: 25575}},
		Stats: &api.ServerStats{MemoryMB: 4242, Players: &api.Players{Online: 2, Max: 20, Names: []string{"Notch", "jeb_"}}}}, nil
}

type fixture struct {
	*Service
	t       *testing.T
	handler http.Handler
	servers *servers
	clock   time.Time
}

// setup has the pages "open" (with names), "quiet" (without) and "closed" (suspended).
func setup(t *testing.T) *fixture {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for _, q := range []string{
		"INSERT INTO users (id, username, email, password_hash, role, created_at) VALUES ('u','u','u','','user',0)",
		"INSERT INTO nodes (id, name, token_hash, public_host, port_start, port_end, created_at) VALUES ('n','n','','',1,2,0)",
		`INSERT INTO servers (id, name, owner_id, node_id, template_id, template, memory_mb, cpu_percent, disk_mb, created_at, status_slug, status_players, suspended, emblem) VALUES
			('idopen','Survival <&>','u','n','t','{}',1,1,1,0,'open',1,0,'e'), ('idquiet','Quiet','u','n','t','{}',1,1,1,0,'quiet',0,0,'e'),
			('idclosed','Closed','u','n','t','{}',1,1,1,0,'closed',1,1,'e'), ('idnone','None','u','n','t','{}',1,1,1,0,NULL,1,0,'e')`,
	} {
		if _, err := st.W.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	f := &fixture{t: t, servers: &servers{state: "running"}, clock: time.Now()}
	f.Service = New(st, f.servers)
	f.now = func() time.Time { return f.clock }
	mux := http.NewServeMux()
	f.PublicRoutes(mux)
	f.handler = httpx.Proxies{netip.MustParsePrefix("192.0.2.0/24")}.Resolve(mux)
	return f
}

func (f *fixture) get(path, ip string, want int) *httptest.ResponseRecorder {
	f.t.Helper()
	r := httptest.NewRequest("GET", "/api/public/status/"+path, nil) // from 192.0.2.1
	r.Header.Set("X-Forwarded-For", ip)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	if w.Code != want {
		f.t.Fatalf("%s = %d %s, want %d", path, w.Code, w.Body, want)
	}
	if h := w.Header(); h.Get("Access-Control-Allow-Origin") != "*" || h.Get("Access-Control-Allow-Credentials") != "" || h.Get("Set-Cookie") != "" {
		f.t.Fatalf("headers of %s: %v", path, h)
	}
	return w
}

func TestOnlyWhatAStrangerMaySee(t *testing.T) {
	f := setup(t)
	w := f.get("open", "1.1.1.1", 200)
	var fields map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"name", "game", "color", "emblem", "state", "address", "players", "updated_at"} {
		if fields[k] == nil {
			t.Errorf("%s is missing", k)
		}
		delete(fields, k)
	}
	if len(fields) > 0 {
		t.Errorf("more than agreed: %v", fields)
	}
	if !strings.Contains(w.Body.String(), "Notch") || w.Header().Get("Cache-Control") != "public, max-age=10" {
		t.Errorf("%s %v", w.Body, w.Header())
	}
	if body := f.get("quiet", "1.1.1.1", 200).Body.String(); strings.Contains(body, "Notch") || !strings.Contains(body, `"online":2`) {
		t.Errorf("names shown against the owner's wish: %s", body)
	}
	if body := f.get("quiet/badge.svg", "1.1.1.1", 200).Body.String(); strings.Contains(body, "Notch") {
		t.Errorf("badge %s", body)
	}
	unknown := f.get("nothere", "1.1.1.1", 404)
	for _, slug := range []string{"closed", "idnone", "closed/badge.svg", "idopen", "%27%20OR%201"} {
		if got := f.get(slug, "1.1.1.1", 404); got.Body.String() != unknown.Body.String() || got.Header().Get("Cache-Control") != unknown.Header().Get("Cache-Control") {
			t.Errorf("%s differs from an unknown page: %s", slug, got.Body)
		}
	}
}

func TestStates(t *testing.T) {
	f := setup(t)
	for state, want := range map[string]string{
		"running": "online", "starting": "starting", "installing": "starting", "sleeping": "sleeping", "offline": "offline",
		"stopping": "offline", "crashed": "offline", "install_failed": "offline", "unknown": "offline", "": "offline",
	} {
		f.servers.state = state
		f.clock = f.clock.Add(cacheFor)
		var p api.PublicStatus
		if err := json.Unmarshal(f.get("open", "1.1.1.1", 200).Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		if p.State != want || (p.Players != nil) != (want == "online") {
			t.Errorf("%s is shown as %s with players %v", state, p.State, p.Players)
		}
		if stateColor[p.State] == "" {
			t.Errorf("%s has no colour", p.State)
		}
	}
	f.servers.state, f.servers.closedPort = "running", 19132
	f.clock = f.clock.Add(cacheFor)
	if body := f.get("open", "1.1.1.1", 200).Body.String(); !strings.Contains(body, `"state":"offline"`) || strings.Contains(body, "19132") {
		t.Errorf("nobody can join, and it says %s", body)
	}
}

func TestCache(t *testing.T) {
	f := setup(t)
	for range 5 {
		f.get("open", "1.1.1.1", 200)
		f.get("open/badge.svg", "1.1.1.1", 200)
		f.clock = f.clock.Add(time.Second)
	}
	if n := f.servers.lookups.Load(); n != 1 {
		t.Fatalf("%d lookups", n)
	}
	if _, err := f.st.W.Exec("UPDATE servers SET suspended = 1"); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(cacheFor)
	f.get("open", "1.1.1.1", 404)
	for range 50 {
		f.get("made-up", "1.1.1.1", 404)
	}
	if len(f.cache) != 0 {
		t.Fatalf("kept %v", f.cache)
	}
}

func TestRateLimit(t *testing.T) {
	f := setup(t)
	for range perWindow {
		f.get("open", "2001:db8::1", 200)
	}
	if w := f.get("open", "2001:db8::2", 429); w.Header().Get("Retry-After") != "60" {
		t.Fatalf("headers %v", w.Header())
	}
	f.get("open/badge.svg", "2001:db8::3", 429)
	f.get("open", "2001:db8:0:1::1", 200) // another network
	f.get("open", "1.1.1.1", 200)
	f.clock = f.clock.Add(window)
	f.get("open", "2001:db8::1", 200)
}

func TestBadge(t *testing.T) {
	f := setup(t)
	w := f.get("open/badge.svg", "1.1.1.1", 200)
	if w.Header().Get("Content-Type") != "image/svg+xml; charset=utf-8" || w.Header().Get("Cross-Origin-Resource-Policy") != "cross-origin" {
		t.Fatalf("headers %v", w.Header())
	}
	if !strings.Contains(w.Body.String(), "Survival &lt;&amp;&gt;") || !strings.Contains(w.Body.String(), "online 2/20") {
		t.Fatalf("%s", w.Body)
	}
	for _, name := range []string{`"/><script>alert(1)</script>`, "a\x00b\x1b", "bad\xffutf8", strings.Repeat("寺", 64), "", "]]>", "' onload='x"} {
		svg := badge(api.PublicStatus{Name: name, State: "offline"})
		d := xml.NewDecoder(strings.NewReader(string(svg)))
		for {
			token, err := d.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("%q: %v\n%s", name, err, svg)
			}
			if e, ok := token.(xml.StartElement); ok {
				if e.Name.Local == "script" {
					t.Fatalf("%q became an element", name)
				}
				for _, a := range e.Attr {
					if strings.HasPrefix(a.Name.Local, "on") || a.Name.Local == "style" {
						t.Fatalf("%q became the attribute %s", name, a.Name.Local)
					}
				}
			}
		}
		if len(svg) > 2048 {
			t.Errorf("%d bytes", len(svg))
		}
	}
}
