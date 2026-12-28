package panel

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
)

// Files are served from the panel's own origin. Whatever a node answers, they
// must arrive with the headers that keep them from running as a page.
func TestNodesCannotRemoveThePanelsHeaders(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	path := "/api/servers/" + d.ID + "/files/content?path="

	res := e.admin.send("GET", path+"/early", nil)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || string(body) != "<script>" {
		t.Errorf("%d %q", res.StatusCode, body)
	}
	for name, want := range map[string]string{"Content-Security-Policy": "sandbox", "X-Content-Type-Options": "nosniff",
		"X-Frame-Options": "DENY", "Cache-Control": "no-store"} {
		if got := res.Header.Get(name); !strings.Contains(got, want) {
			t.Errorf("%s is %q after an informational answer", name, got)
		}
	}
	e.admin.must(502, "GET", path+"/switch", nil, nil) // nobody asked for another protocol
}

func TestNodesSpeakOnlyForTheirOwnServers(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	home, other := e.node, newFakeNode()
	other.claims = []nodeapi.ServerStatus{{ID: d.ID, State: "crashed"}, {ID: "invented", State: "running"}}
	e.node = other
	e.join("other")
	e.node = home
	if got := e.state(d.ID); got != "offline" {
		t.Errorf("another node made the server %q", got)
	}
	other.emit(nodeapi.Event{Type: "state", ServerID: d.ID, Status: &nodeapi.ServerStatus{State: "crashed"}})
	home.set(d.ID, "running")
	e.eventually("its own node is heard", func() bool { return e.state(d.ID) == "running" })
}

// deadlines records what is set on the connection.
type deadlines struct {
	*httptest.ResponseRecorder
	last time.Time
}

func (d *deadlines) SetReadDeadline(t time.Time) error { d.last = t; return nil }

type firstRead func()

func (f firstRead) Read([]byte) (int, error) { f(); return 0, io.EOF }

// Nobody may hold a connection by announcing a body and not sending it. Only
// uploads take as long as they take, once the caller is known to be allowed.
func TestBodiesHaveADeadline(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	base, err := url.Parse(e.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	put := func(path string, signedIn bool) (atFirstRead *time.Time, atEnd time.Time) {
		w := &deadlines{ResponseRecorder: httptest.NewRecorder()}
		r := httptest.NewRequest(http.MethodPut, path, firstRead(func() {
			if atFirstRead == nil {
				atFirstRead = new(w.last)
			}
		}))
		r.ContentLength = 5
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		if signedIn {
			for _, c := range e.admin.http.Jar.Cookies(base) {
				r.AddCookie(c)
			}
		}
		e.p.Handler().ServeHTTP(w, r)
		return atFirstRead, w.last
	}
	upload := "/api/servers/" + d.ID + "/files/content?path=/a"
	if _, at := put(upload, false); at.IsZero() {
		t.Error("a stranger may keep the connection open")
	}
	if at, _ := put("/api/servers/"+d.ID+"/schedules/x", true); at == nil || at.IsZero() {
		t.Error("a small body has no deadline")
	}
	if at, _ := put(upload, true); at == nil || !at.IsZero() {
		t.Errorf("an upload has a deadline: %v", at)
	}
}

// Backups, schedules, members, sessions and keys belong to somebody. Their id
// alone must not be enough to reach them by way of something else.
func TestPartsAreFoundOnlyThroughTheirOwner(t *testing.T) {
	e := start(t, true)
	victim := e.server(e.admin, "victim")
	ayu, _ := e.user("ayu", api.Quota{Servers: 1})
	own := "/api/servers/" + e.server(ayu, "own").ID

	backup := e.backup(victim.ID, "", 0)
	var schedule api.Schedule
	save := api.SaveScheduleRequest{Name: "n", Cron: "0 4 * * *", Steps: []api.ScheduleStep{{Action: "power", Payload: "stop"}}}
	e.admin.must(201, "POST", "/api/servers/"+victim.ID+"/schedules", save, &schedule)
	_, budi := e.user("budi", api.Quota{})
	e.admin.must(201, "POST", "/api/servers/"+victim.ID+"/members", api.SaveMemberRequest{Login: "budi"}, nil)
	var sessions []api.Session
	e.admin.must(200, "GET", "/api/account/sessions", nil, &sessions)
	var key api.CreatedAPIKey
	e.admin.must(201, "POST", "/api/account/keys", api.CreateAPIKeyRequest{Name: "k"}, &key)

	for _, r := range []struct {
		method, path string
		body         any
	}{
		{"PATCH", own + "/backups/" + backup, api.UpdateBackupRequest{}},
		{"DELETE", own + "/backups/" + backup, nil},
		{"GET", own + "/backups/" + backup + "/download", nil},
		{"POST", own + "/backups/" + backup + "/restore", api.RestoreBackupRequest{}},
		{"PUT", own + "/schedules/" + schedule.ID, save},
		{"DELETE", own + "/schedules/" + schedule.ID, nil},
		{"POST", own + "/schedules/" + schedule.ID + "/run", nil},
		{"PATCH", own + "/members/" + budi.ID, api.SaveMemberRequest{}},
		{"DELETE", own + "/members/" + budi.ID, nil},
		{"DELETE", "/api/account/sessions/" + sessions[0].ID, nil},
		{"DELETE", "/api/account/keys/" + key.ID, nil},
	} {
		ayu.must(404, r.method, r.path, r.body, nil)
	}
	e.admin.must(200, "GET", "/api/account", nil, nil)
}

// The admin table of docs/architecture.md.
func TestAdminRoutes(t *testing.T) {
	e := start(t, true)
	ayu, _ := e.user("ayu", api.Quota{Servers: 1})
	for _, route := range []string{
		"GET /api/users", "POST /api/users", "GET /api/users/x", "PATCH /api/users/x", "DELETE /api/users/x",
		"GET /api/nodes", "POST /api/nodes", "GET /api/nodes/x", "PATCH /api/nodes/x", "DELETE /api/nodes/x", "POST /api/nodes/x/token",
		"GET /api/activity", "GET /api/webhooks", "POST /api/webhooks", "PATCH /api/webhooks/x", "DELETE /api/webhooks/x", "POST /api/webhooks/x/test",
		"POST /api/templates/import", "DELETE /api/templates/x",
	} {
		method, path, _ := strings.Cut(route, " ")
		ayu.must(403, method, path, nil, nil)
		e.client().must(401, method, path, nil, nil)
	}
	for _, path := range []string{"/api/account", "/api/overview", "/api/events", "/api/templates", "/api/templates/generic", "/api/placements", "/api/servers"} {
		e.client().must(401, "GET", path, nil, nil)
	}
}
