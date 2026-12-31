package panel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/servers"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/platform/platformtest"
	"github.com/0xDxTz/gapura/internal/template"
	"github.com/0xDxTz/gapura/internal/tunnel"
)

const password = "correct horse"

var system = core.Actor{Name: "system"}

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	os.Exit(m.Run())
}

type env struct {
	*testing.T
	p     *Panel
	srv   *httptest.Server
	node  *fakeNode
	admin *client
}

// start runs a panel behind a real HTTP server, with an admin called root.
func start(t *testing.T, local bool) *env {
	t.Helper()
	e := &env{T: t, node: newFakeNode()}
	o := Options{DataDir: t.TempDir(), DetectedHost: "192.0.2.1", SFTPListen: "127.0.0.1:0", MetricsToken: "scrape",
		TrustedProxies: httpx.Proxies{netip.MustParsePrefix("127.0.0.0/8")}}
	if local {
		o.LocalNode = e.node
	}
	p, err := New(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	e.p, e.srv = p, httptest.NewServer(p.Handler())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- p.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		e.srv.CloseClientConnections()
		e.srv.Close()
		if err := p.Close(); err != nil {
			t.Error(err)
		}
	})
	e.admin = e.client()
	e.admin.must(201, "POST", "/api/setup", api.SetupRequest{Token: p.SetupCode(), Username: "root", Email: "root@example.com", Password: password}, nil)
	if local {
		e.eventually("local node online", func() bool {
			var list []api.Node
			e.admin.must(200, "GET", "/api/nodes", nil, &list)
			return len(list) == 1 && list[0].Online
		})
	}
	return e
}

func (e *env) eventually(what string, ok func() bool) {
	e.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	e.Fatalf("timed out waiting: %s", what)
}

type client struct {
	e      *env
	http   http.Client
	header http.Header
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, http: http.Client{Jar: jar}, header: http.Header{"Sec-Fetch-Site": {"same-origin"}}}
}

func (c *client) send(method, path string, body any) *http.Response {
	c.e.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case io.Reader:
		r = b
	default:
		j, err := json.Marshal(b)
		if err != nil {
			c.e.Fatal(err)
		}
		r = bytes.NewReader(j)
	}
	req, err := http.NewRequest(method, c.e.srv.URL+path, r)
	if err != nil {
		c.e.Fatal(err)
	}
	for k, v := range c.header {
		req.Header[k] = v
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.e.Fatal(err)
	}
	return res
}

// do returns the status and, for failures, the error.
func (c *client) do(method, path string, body, out any) (int, api.Error) {
	c.e.Helper()
	res := c.send(method, path, body)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var e api.Error
	if res.StatusCode >= 400 {
		if json.Unmarshal(b, &e) != nil && res.StatusCode != http.StatusUpgradeRequired {
			c.e.Errorf("%s %s: error is not JSON: %d %s", method, path, res.StatusCode, b)
		}
	} else if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			c.e.Fatalf("%s %s: %v in %s", method, path, err, b)
		}
	}
	return res.StatusCode, e
}

func (c *client) must(status int, method, path string, body, out any) api.Error {
	c.e.Helper()
	got, e := c.do(method, path, body, out)
	if got != status {
		c.e.Fatalf("%s %s: got %d %+v, want %d", method, path, got, e, status)
	}
	return e
}

func (e *env) user(name string, q api.Quota) (*client, api.User) {
	e.Helper()
	var u api.User
	e.admin.must(201, "POST", "/api/users", api.CreateUserRequest{Username: name, Email: name + "@example.com", Password: password, Role: "user", Quota: q}, &u)
	c := e.client()
	c.must(200, "POST", "/api/auth/login", api.LoginRequest{Login: name, Password: password}, nil)
	return c, u
}

func generic(name string) api.CreateServerRequest {
	return api.CreateServerRequest{Name: name, TemplateID: "generic", Limits: template.Limits{MemoryMB: 256}}
}

func (e *env) server(c *client, name string) api.ServerDetail {
	e.Helper()
	var d api.ServerDetail
	c.must(201, "POST", "/api/servers", generic(name), &d)
	e.eventually("installed", func() bool { return e.state(d.ID) == "offline" })
	return d
}

func (e *env) state(id string) string {
	var d api.ServerDetail
	e.admin.must(200, "GET", "/api/servers/"+id, nil, &d)
	return d.State
}

// ---------- accounts ----------

func TestSetup(t *testing.T) {
	p, err := New(context.Background(), Options{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	e := &env{T: t, p: p, srv: httptest.NewServer(p.Handler())}
	defer e.srv.Close()
	c := e.client()
	c.must(404, "GET", "/metrics", nil, nil) // off unless asked for
	var b api.Bootstrap
	c.must(200, "GET", "/api/bootstrap", nil, &b)
	if !b.NeedsSetup || b.User != nil || p.SetupCode() == "" {
		t.Fatalf("%+v", b)
	}
	req := api.SetupRequest{Token: "AAAA-AAAA-AAAA", Username: "root", Email: "root@example.com", Password: password}
	c.must(400, "POST", "/api/setup", req, nil)
	req.Token = strings.ToLower(p.SetupCode())
	res := c.send("POST", "/api/setup", req)
	res.Body.Close()
	ck := res.Cookies()
	if res.StatusCode != 201 || len(ck) != 1 || !ck[0].HttpOnly || ck[0].SameSite != http.SameSiteLaxMode || ck[0].Secure {
		t.Fatalf("%d %+v", res.StatusCode, ck)
	}
	c.must(200, "GET", "/api/bootstrap", nil, &b)
	if b.NeedsSetup || b.User == nil || b.User.Role != "admin" || b.User.LastLoginAt == nil {
		t.Fatalf("%+v", b)
	}
	e.client().must(409, "POST", "/api/setup", req, nil)
	if p.SetupCode() != "" {
		t.Error("the code still works")
	}
	if info, err := os.Stat(Dir(p.opts.DataDir) + "/gapura.db"); err != nil || info.Mode().Perm() != platformtest.Mode(0o600) {
		t.Errorf("database mode %v, %v", info.Mode(), err)
	}
}

func TestSessions(t *testing.T) {
	e := start(t, false)
	a, user := e.user("ayu", api.Quota{})
	b := e.client()
	b.must(401, "GET", "/api/account", nil, nil)
	if got := b.must(401, "POST", "/api/auth/login", api.LoginRequest{Login: "ayu", Password: "wrong"}, nil); got.Code != "unauthorized" {
		t.Error(got)
	}
	b.must(200, "POST", "/api/auth/login", api.LoginRequest{Login: "AYU@example.com", Password: password}, nil)

	var list []api.Session
	b.must(200, "GET", "/api/account/sessions", nil, &list)
	if len(list) != 2 {
		t.Fatalf("%d sessions", len(list))
	}
	b.must(400, "POST", "/api/account/password", api.ChangePasswordRequest{Current: "wrong", New: "another password"}, nil)
	b.must(400, "POST", "/api/account/password", api.ChangePasswordRequest{Current: password, New: "short"}, nil)
	b.must(204, "POST", "/api/account/password", api.ChangePasswordRequest{Current: password, New: "another password"}, nil)
	a.must(401, "GET", "/api/account", nil, nil) // other sessions end
	b.must(200, "GET", "/api/account", nil, nil)

	// People cannot promote themselves.
	role := "admin"
	b.must(403, "PATCH", "/api/account", api.UpdateUserRequest{Role: &role}, nil)
	for _, path := range []string{"/api/users", "/api/nodes", "/api/activity", "/api/webhooks"} {
		b.must(403, "GET", path, nil, nil)
	}

	// Suspension works at once, for sessions and keys.
	var key api.CreatedAPIKey
	b.must(201, "POST", "/api/account/keys", api.CreateAPIKeyRequest{Name: "ci"}, &key)
	k := e.client()
	k.header = http.Header{"Authorization": {"Bearer " + key.Key}}
	k.must(200, "GET", "/api/account", nil, nil)
	yes := true
	e.admin.must(200, "PATCH", "/api/users/"+user.ID, api.UpdateUserRequest{Suspended: &yes}, nil)
	b.must(401, "GET", "/api/account", nil, nil)
	k.must(401, "GET", "/api/account", nil, nil)
	b.must(403, "POST", "/api/auth/login", api.LoginRequest{Login: "ayu", Password: "another password"}, nil)
	if _, err := e.p.auth.Login(t.Context(), "ayu", "another password", "192.0.2.9"); err == nil {
		t.Error("suspended user may use SFTP")
	}

	b = e.client()
	b.must(200, "POST", "/api/auth/login", api.LoginRequest{Login: "root", Password: password}, nil)
	b.must(204, "POST", "/api/auth/logout", nil, nil)
	b.must(401, "GET", "/api/account", nil, nil)
}

func TestAPIKeysCannotTakeOverTheAccount(t *testing.T) {
	e := start(t, false)
	var key api.CreatedAPIKey
	e.admin.must(201, "POST", "/api/account/keys", api.CreateAPIKeyRequest{Name: "ci"}, &key)
	k := e.client()
	k.header = http.Header{"Authorization": {"Bearer " + key.Key}}
	var me api.User
	k.must(200, "GET", "/api/account", nil, &me)
	pw, role := "another password", "admin"
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"PATCH", "/api/account", api.UpdateUserRequest{}},
		{"POST", "/api/account/password", api.ChangePasswordRequest{Current: password, New: pw}},
		{"POST", "/api/account/totp", nil},
		{"POST", "/api/account/totp/disable", api.TOTPDisableRequest{Password: password}},
		{"GET", "/api/account/sessions", nil},
		{"POST", "/api/account/keys", api.CreateAPIKeyRequest{Name: "x"}},
		{"DELETE", "/api/account/keys/" + key.ID, nil},
		{"PATCH", "/api/users/" + me.ID, api.UpdateUserRequest{Password: &pw}},
		{"POST", "/api/users", api.CreateUserRequest{Username: "eve", Email: "e@x.y", Password: pw, Role: role}},
	} {
		k.must(403, c.method, c.path, c.body, nil)
	}
	k.must(201, "POST", "/api/users", api.CreateUserRequest{Username: "budi", Email: "b@x.y", Password: pw, Role: "user"}, nil)
	k.header.Set("Authorization", "Bearer "+key.Key+"x")
	k.must(401, "GET", "/api/account", nil, nil)
}

func TestLastAdmin(t *testing.T) {
	e := start(t, false)
	var me api.User
	e.admin.must(200, "GET", "/api/account", nil, &me)
	role, yes := "user", true
	e.admin.must(409, "PATCH", "/api/users/"+me.ID, api.UpdateUserRequest{Role: &role}, nil)
	e.admin.must(409, "PATCH", "/api/users/"+me.ID, api.UpdateUserRequest{Suspended: &yes}, nil)
	e.admin.must(409, "DELETE", "/api/users/"+me.ID, nil, nil)
}

func TestSameOrigin(t *testing.T) {
	e := start(t, true)
	host := strings.TrimPrefix(e.srv.URL, "http://")
	for _, c := range []struct {
		name   string
		header http.Header
		ok     bool
	}{
		{"no hint at all", http.Header{}, false},
		{"other site", http.Header{"Sec-Fetch-Site": {"cross-site"}}, false},
		{"sibling subdomain", http.Header{"Sec-Fetch-Site": {"same-site"}}, false},
		{"other origin", http.Header{"Origin": {"http://evil.example"}}, false},
		{"opaque origin", http.Header{"Origin": {"null"}}, false},
		{"same origin", http.Header{"Origin": {"http://" + host}}, true},
		{"same site header", http.Header{"Sec-Fetch-Site": {"same-origin"}}, true},
	} {
		e.admin.header = c.header
		want := map[bool]int{true: 200, false: 403}[c.ok]
		if got, _ := e.admin.do("PATCH", "/api/account", api.UpdateUserRequest{}, nil); got != want {
			t.Errorf("write, %s: %d", c.name, got)
		}
		if got, _ := e.admin.do("GET", "/api/account", nil, nil); got != 200 {
			t.Errorf("read, %s: %d", c.name, got)
		}
		up := c.header.Clone()
		up.Set("Connection", "Upgrade")
		up.Set("Upgrade", "websocket")
		e.admin.header = up
		// Not found means that the origin was accepted.
		if got, _ := e.admin.do("GET", "/api/servers/nope/ws", nil, nil); got != map[bool]int{true: 404, false: 403}[c.ok] {
			t.Errorf("websocket, %s: %d", c.name, got)
		}
	}
	// Signing a visitor in to someone else's account is an attack too.
	c := e.client()
	c.header = http.Header{"Origin": {"http://evil.example"}}
	c.must(403, "POST", "/api/auth/login", api.LoginRequest{Login: "root", Password: password}, nil)
}

func TestLoginLimits(t *testing.T) {
	e := start(t, false)
	try := func(ip, login, pw string) int {
		c := e.client()
		c.header.Set("X-Forwarded-For", ip)
		got, _ := c.do("POST", "/api/auth/login", api.LoginRequest{Login: login, Password: pw}, nil)
		return got
	}
	// One address, many accounts.
	last := 0
	for i := range 12 {
		last = try("198.51.100.1", fmt.Sprint("user", i), "x")
	}
	if last != 429 {
		t.Errorf("per address: %d", last)
	}
	// A forged hop before the trusted proxy's own entry changes nothing. Checked at once: the limit refills.
	if got := try("9.9.9.9, 198.51.100.1", "x", "x"); got != 429 {
		t.Errorf("forged address: %d", got)
	}
	// Many addresses, one account; known and unknown names behave the same.
	for _, login := range []string{"root", "nobody"} {
		for i := range 12 {
			last = try(fmt.Sprintf("203.0.113.%d", i), login, "x")
		}
		if last != 429 {
			t.Errorf("per account %s: %d", login, last)
		}
	}
	// The owner still gets in from where they are signed in.
	if got := try("127.0.0.1", "root", password); got != 200 {
		t.Errorf("owner locked out: %d", got)
	}
}

// ---------- servers ----------

func TestServerLifecycle(t *testing.T) {
	e := start(t, true)
	user, _ := e.user("ayu", api.Quota{Servers: 1, MemoryMB: 1024})
	plain, _ := e.user("budi", api.Quota{})
	var places []api.Node
	plain.must(200, "GET", "/api/placements", nil, &places)
	if got := plain.must(403, "POST", "/api/servers", generic("x"), nil); got.Code != "quota_exceeded" || len(places) != 0 {
		t.Errorf("%+v %v", got, places)
	}
	user.must(200, "GET", "/api/placements", nil, &places)
	if len(places) != 1 || !places[0].Online || places[0].Info != nil {
		t.Errorf("%+v", places)
	}

	bad := generic("")
	bad.Limits.MemoryMB, bad.Ports, bad.Variables = 1, map[string]int{"nope": 1}, map[string]string{"X": "1"}
	if got := user.must(400, "POST", "/api/servers", bad, nil); len(got.Fields) != 4 {
		t.Errorf("%+v", got)
	}
	out := generic("s")
	out.Ports = map[string]int{"game": 80}
	if got := user.must(400, "POST", "/api/servers", out, nil); got.Fields["ports.game"] == "" {
		t.Errorf("%+v", got)
	}

	out = generic("s")
	out.Emblem = "Not Valid"
	if got := user.must(400, "POST", "/api/servers", out, nil); got.Fields["emblem"] == "" {
		t.Errorf("%+v", got)
	}
	d := e.server(user, "Survival")
	if len(d.Emblem) < 8 || d.Emblem == d.ID { // strangers see it
		t.Errorf("emblem %q of %q", d.Emblem, d.ID)
	}
	if d.Address != "192.0.2.1:27015" || len(d.Permissions) != len(servers.Everything) || d.OwnerName != "ayu" {
		t.Errorf("%+v", d.Server)
	}
	if s := e.node.spec(d.ID); s.Name != "Survival" || s.Ports[0].Port != 27015 || s.Start == "" || !s.AutoStart {
		t.Errorf("node got %+v", s)
	}
	user.must(403, "POST", "/api/servers", generic("second"), nil)
	plain.must(404, "GET", "/api/servers/"+d.ID, nil, nil)

	user.must(202, "POST", "/api/servers/"+d.ID+"/power", api.PowerRequest{Action: "start"}, nil)
	e.eventually("running", func() bool { return e.state(d.ID) == "running" })
	user.must(400, "POST", "/api/servers/"+d.ID+"/power", api.PowerRequest{Action: "explode"}, nil)

	mem := template.Limits{MemoryMB: 2048}
	if got := user.must(403, "PATCH", "/api/servers/"+d.ID, api.UpdateServerRequest{Limits: &mem}, nil); got.Code != "quota_exceeded" {
		t.Errorf("%+v", got)
	}
	yes := true
	user.must(403, "PATCH", "/api/servers/"+d.ID, api.UpdateServerRequest{Suspended: &yes}, nil)
	name, seed, badSeed := "Renamed", "abcd1234", "short"
	if got := user.must(400, "PATCH", "/api/servers/"+d.ID, api.UpdateServerRequest{Emblem: &badSeed}, nil); got.Fields["emblem"] == "" {
		t.Errorf("%+v", got)
	}
	user.must(200, "PATCH", "/api/servers/"+d.ID, api.UpdateServerRequest{Name: &name, Emblem: &seed, Ports: map[string]int{"game": 26000}}, &d)
	if s := e.node.spec(d.ID); d.Name != name || d.Emblem != seed || s.Name != name || s.Ports[0].Port != 26000 {
		t.Errorf("%+v / %+v", d.Server, s)
	}

	// Suspending stops it, and only an admin can bring it back.
	e.admin.must(200, "PATCH", "/api/servers/"+d.ID, api.UpdateServerRequest{Suspended: &yes}, nil)
	e.eventually("stopped", func() bool { return e.state(d.ID) == "offline" })
	user.must(409, "POST", "/api/servers/"+d.ID+"/power", api.PowerRequest{Action: "start"}, nil)

	user.must(204, "DELETE", "/api/servers/"+d.ID, nil, nil)
	if e.node.spec(d.ID).ID != "" {
		t.Error("still on the node")
	}
	user.must(404, "GET", "/api/servers/"+d.ID, nil, nil)

	var page api.Page[api.Activity]
	e.eventually("activity", func() bool {
		e.admin.must(200, "GET", "/api/activity?limit=200", nil, &page)
		return slices.ContainsFunc(page.Items, func(a api.Activity) bool { return a.Event == "server.delete" })
	})
	for _, want := range []string{"server.create", "server.install_done", "server.power", "server.settings", "server.suspend"} {
		if !slices.ContainsFunc(page.Items, func(a api.Activity) bool { return a.Event == want }) {
			t.Errorf("%s was not recorded", want)
		}
	}
}

// People who were given a server, but may not create any, keep its limits.
func TestLimitsOfAssignedServers(t *testing.T) {
	e := start(t, true)
	user, u := e.user("ayu", api.Quota{})
	req := generic("gift")
	req.OwnerID = u.ID
	var d api.ServerDetail
	e.admin.must(201, "POST", "/api/servers", req, &d)
	more := template.Limits{MemoryMB: 4096}
	user.must(403, "PATCH", "/api/servers/"+d.ID, api.UpdateServerRequest{Limits: &more}, nil)
	e.admin.must(200, "PATCH", "/api/servers/"+d.ID, api.UpdateServerRequest{Limits: &more}, nil)
	e.admin.must(409, "DELETE", "/api/users/"+u.ID, nil, nil) // still owns it
}

func TestFailedInstallIsVisibleAndRetryable(t *testing.T) {
	e := start(t, true)
	e.node.refuseInstall.Store(true)
	var d api.ServerDetail
	e.admin.must(201, "POST", "/api/servers", generic("s"), &d)
	if d.State != "install_failed" || !strings.Contains(d.InstallError, "disk is full") {
		t.Fatalf("%s %q", d.State, d.InstallError)
	}
	e.admin.must(409, "POST", "/api/servers/"+d.ID+"/power", api.PowerRequest{Action: "start"}, nil)
	e.node.refuseInstall.Store(false)
	e.admin.must(202, "POST", "/api/servers/"+d.ID+"/reinstall", api.ReinstallRequest{}, nil)
	e.eventually("installed", func() bool { return e.state(d.ID) == "offline" })
}

func TestQuotaRaceOverHTTP(t *testing.T) {
	e := start(t, true)
	user, _ := e.user("ayu", api.Quota{Servers: 3})
	var wg sync.WaitGroup
	var made atomic.Int32
	for range 10 {
		wg.Go(func() {
			res := user.send("POST", "/api/servers", generic("s"))
			res.Body.Close()
			if res.StatusCode == 201 {
				made.Add(1)
			}
		})
	}
	wg.Wait()
	var list []api.Server
	user.must(200, "GET", "/api/servers", nil, &list)
	if made.Load() != 3 || len(list) != 3 {
		t.Fatalf("%d created, %d listed", made.Load(), len(list))
	}
}

// Every route of a server against every single permission.
func TestPermissionMatrix(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	member, u := e.user("ayu", api.Quota{})
	stranger, _ := e.user("budi", api.Quota{})
	anonymous := e.client()
	base := "/api/servers/" + d.ID
	e.admin.must(201, "POST", base+"/members", api.SaveMemberRequest{Login: "ayu"}, nil)

	const nobody = "owner or admin"
	step := api.SaveScheduleRequest{Name: "n", Cron: "0 4 * * *", Timezone: "UTC", Steps: []api.ScheduleStep{}}
	routes := []struct {
		method, path, perm string
		body               any
	}{
		{"GET", "", "", nil},
		{"PATCH", "", api.PermSettingsWrite, api.UpdateServerRequest{}},
		{"POST", "/power", api.PermPower, api.PowerRequest{Action: "stop"}},
		{"POST", "/command", api.PermConsoleWrite, api.CommandRequest{Command: "say hi"}},
		{"POST", "/reinstall", api.PermSettingsWrite, api.ReinstallRequest{}},
		{"GET", "/ws", api.PermConsoleRead, nil},
		{"GET", "/activity", api.PermActivityRead, nil},
		{"GET", "/members", api.PermMembersManage, nil},
		{"POST", "/members", api.PermMembersManage, api.SaveMemberRequest{Login: "nobody"}},
		{"PATCH", "/members/x", api.PermMembersManage, api.SaveMemberRequest{}},
		{"DELETE", "/members/x", api.PermMembersManage, nil},
		{"GET", "/files?path=/", api.PermFilesRead, nil},
		{"GET", "/files/content?path=/a", api.PermFilesRead, nil},
		{"PUT", "/files/content?path=/a", api.PermFilesWrite, strings.NewReader("x")},
		{"POST", "/files/ops", api.PermFilesWrite, api.FileOp{Op: "mkdir", Path: "/x"}},
		{"GET", "/backups", api.PermBackupsRead, nil},
		{"POST", "/backups", api.PermBackupsWrite, api.CreateBackupRequest{}},
		{"PATCH", "/backups/x", api.PermBackupsWrite, api.UpdateBackupRequest{}},
		{"DELETE", "/backups/x", api.PermBackupsWrite, nil},
		{"GET", "/backups/x/download", api.PermBackupsRead, nil},
		{"POST", "/backups/x/restore", api.PermBackupsWrite, api.RestoreBackupRequest{}},
		{"GET", "/schedules", api.PermSchedulesRead, nil},
		{"POST", "/schedules", api.PermSchedulesWrite, step},
		{"PUT", "/schedules/x", api.PermSchedulesWrite, step},
		{"DELETE", "/schedules/x", api.PermSchedulesWrite, nil},
		{"POST", "/schedules/x/run", api.PermSchedulesWrite, nil},
		{"GET", "/databases", api.PermDatabasesRead, nil},
		{"POST", "/databases", api.PermDatabasesWrite, api.CreateDatabaseRequest{Name: "x"}},
		{"DELETE", "/databases/x", api.PermDatabasesWrite, nil},
		{"POST", "/databases/x/password", api.PermDatabasesWrite, nil},
		{"GET", "/addons", api.PermFilesRead, nil},
		{"GET", "/addons/search", api.PermFilesRead, nil},
		{"GET", "/addons/projects/modrinth/x", api.PermFilesRead, nil},
		{"POST", "/addons", api.PermFilesWrite, api.InstallAddonRequest{Source: "modrinth", ProjectID: "x"}},
		{"PATCH", "/addons/x", api.PermFilesWrite, api.UpdateAddonRequest{}},
		{"DELETE", "/addons/x", api.PermFilesWrite, nil},
		{"DELETE", "", nobody, nil}, // last: the admin's turn really deletes it
	}
	check := func(c *client, who string, want func(perm string) int) {
		t.Helper()
		for _, r := range routes {
			body := r.body
			if _, ok := body.(io.Reader); ok {
				body = strings.NewReader("x")
			}
			res := c.send(r.method, base+r.path, body)
			var got api.Error
			if res.StatusCode >= 400 {
				json.NewDecoder(res.Body).Decode(&got)
			}
			res.Body.Close()
			switch status := want(r.perm); {
			case status != 0 && res.StatusCode != status:
				t.Errorf("%s: %s %s: got %d, want %d", who, r.method, r.path, res.StatusCode, status)
			case status == 0 && (res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode >= 500 || got.Message == "Server not found."):
				t.Errorf("%s: %s %s: refused with %d %+v", who, r.method, r.path, res.StatusCode, got)
			}
		}
	}
	check(anonymous, "anonymous", func(string) int { return 401 })
	check(stranger, "stranger", func(string) int { return 404 })
	check(member, "member without permissions", func(perm string) int {
		if perm == "" {
			return 0
		}
		return 403
	})
	for _, have := range servers.Everything {
		e.admin.must(200, "PATCH", base+"/members/"+u.ID, api.SaveMemberRequest{Permissions: []string{have}}, nil)
		check(member, "member with "+have, func(perm string) int {
			if perm == "" || perm == have {
				return 0
			}
			return 403
		})
	}
	e.admin.must(200, "PATCH", base+"/members/"+u.ID, api.SaveMemberRequest{Permissions: servers.Everything}, nil)
	check(member, "member with everything", func(perm string) int {
		if perm == nobody {
			return 403
		}
		return 0
	})
	check(e.admin, "admin", func(string) int { return 0 })
}

func TestMembersCannotGrantMoreThanTheyHave(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	manager, _ := e.user("ayu", api.Quota{})
	_, other := e.user("budi", api.Quota{})
	base := "/api/servers/" + d.ID + "/members"
	e.admin.must(201, "POST", base, api.SaveMemberRequest{Login: "ayu", Permissions: []string{api.PermMembersManage, api.PermPower}}, nil)
	manager.must(403, "POST", base, api.SaveMemberRequest{Login: "budi", Permissions: []string{api.PermFilesWrite}}, nil)
	manager.must(400, "POST", base, api.SaveMemberRequest{Login: "budi", Permissions: []string{"root"}}, nil)
	manager.must(201, "POST", base, api.SaveMemberRequest{Login: "budi", Permissions: []string{api.PermPower}}, nil)
	manager.must(409, "POST", base, api.SaveMemberRequest{Login: "budi"}, nil)
	manager.must(409, "POST", base, api.SaveMemberRequest{Login: "root"}, nil) // the owner
	// What an admin gave may stay, but cannot be spread further.
	e.admin.must(200, "PATCH", base+"/"+other.ID, api.SaveMemberRequest{Permissions: []string{api.PermFilesRead}}, nil)
	manager.must(200, "PATCH", base+"/"+other.ID, api.SaveMemberRequest{Permissions: []string{api.PermFilesRead, api.PermPower}}, nil)
	manager.must(403, "PATCH", base+"/"+other.ID, api.SaveMemberRequest{Permissions: []string{api.PermFilesWrite}}, nil)
	manager.must(204, "DELETE", base+"/"+other.ID, nil, nil)
}

func TestSecretsAreMasked(t *testing.T) {
	e := start(t, true)
	const tmpl = `
id: secretive
name: Secretive
game: Test
category: generic
description: Has a secret.
version: 1
ports: [{ name: game, protocol: tcp, default: 27016 }]
limits: { memory_mb: 128 }
variables:
  - { key: RCON, name: RCON password, type: secret, default: "" }
  - { key: MOTD, name: Message, type: string, default: hello }
  - { key: SLOTS, name: Slots, type: int, default: "8", admin_only: true }
install: { script: "true" }
start: exec sleep 1000
stop: { signal: SIGTERM }
`
	e.admin.must(200, "POST", "/api/templates/import", api.ImportTemplateRequest{Content: tmpl}, nil)
	req := generic("s")
	req.TemplateID, req.Variables = "secretive", map[string]string{"RCON": "hunter2", "SLOTS": "64"}
	var d api.ServerDetail
	e.admin.must(201, "POST", "/api/servers", req, &d)
	member, u := e.user("ayu", api.Quota{})
	path := "/api/servers/" + d.ID
	e.admin.must(201, "POST", path+"/members", api.SaveMemberRequest{Login: "ayu", Permissions: []string{api.PermSettingsRead}}, nil)
	see := func() map[string]string {
		var d api.ServerDetail
		member.must(200, "GET", path, nil, &d)
		return d.Variables
	}
	if v := see(); v["RCON"] != "" || v["MOTD"] != "hello" {
		t.Errorf("settings.read sees %v", v)
	}
	e.admin.must(200, "PATCH", path+"/members/"+u.ID, api.SaveMemberRequest{Permissions: []string{api.PermPower}}, nil)
	if v := see(); len(v) != 0 {
		t.Errorf("without settings.read: %v", v)
	}
	e.admin.must(200, "PATCH", path+"/members/"+u.ID, api.SaveMemberRequest{Permissions: []string{api.PermSettingsWrite}}, nil)
	if v := see(); v["RCON"] != "hunter2" {
		t.Errorf("settings.write sees %v", v)
	}
	// Others' admin-only values stay, and are not theirs to change.
	member.must(200, "PATCH", path, api.UpdateServerRequest{Variables: map[string]string{"MOTD": "hi"}}, nil)
	member.must(400, "PATCH", path, api.UpdateServerRequest{Variables: map[string]string{"SLOTS": "9"}}, nil)
	if v := e.node.spec(d.ID).Variables; v["MOTD"] != "hi" || v["SLOTS"] != "64" || v["RCON"] != "hunter2" {
		t.Errorf("node has %v", v)
	}
}

func TestBackups(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "My server")
	path := "/api/servers/" + d.ID + "/backups"
	var b api.Backup
	e.admin.must(201, "POST", path, api.CreateBackupRequest{Name: "before: update"}, &b)
	find := func() api.Backup {
		var list []api.Backup
		e.admin.must(200, "GET", path, nil, &list)
		i := slices.IndexFunc(list, func(x api.Backup) bool { return x.ID == b.ID })
		if i < 0 {
			return api.Backup{}
		}
		return list[i]
	}
	e.eventually("backup ready", func() bool { b = find(); return b.State == "ready" })
	if b.SizeBytes != 3 || b.SHA256 != "abc" || b.CreatedBy != "root" {
		t.Errorf("%+v", b)
	}
	res := e.admin.send("GET", path+"/"+b.ID+"/download", nil)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "zst" || res.Header.Get("Content-Disposition") != `attachment; filename="My server before- update.tar.zst"` {
		t.Errorf("%q %v", body, res.Header)
	}
	yes, no := true, false
	e.admin.must(200, "PATCH", path+"/"+b.ID, api.UpdateBackupRequest{Locked: &yes}, nil)
	e.admin.must(409, "DELETE", path+"/"+b.ID, nil, nil)
	e.admin.must(200, "PATCH", path+"/"+b.ID, api.UpdateBackupRequest{Locked: &no}, nil)
	e.admin.must(202, "POST", path+"/"+b.ID+"/restore", api.RestoreBackupRequest{}, nil)

	page, _ := e.admin.console("/api/servers/" + d.ID + "/ws")
	gone := func(f api.Frame) bool { return f.Type == "backup_deleted" }
	e.admin.must(204, "DELETE", path+"/"+b.ID, nil, nil)
	if f := until(t, page, gone, nil); f.Backup == nil || f.Backup.ID != b.ID {
		t.Errorf("%+v", f)
	}

	// Rotation keeps the newest of its own schedule and leaves others alone.
	manual := e.backup(d.ID, "", 0)
	first := e.backup(d.ID, "nightly", 2)
	for range 3 {
		e.backup(d.ID, "nightly", 2)
	}
	if f := until(t, page, gone, nil); f.Backup.ID != first {
		t.Errorf("rotation removed %+v before %s", f.Backup, first)
	}
	e.eventually("rotation", func() bool {
		var list []api.Backup
		e.admin.must(200, "GET", path, nil, &list)
		return len(list) == 3 && slices.ContainsFunc(list, func(x api.Backup) bool { return x.ID == manual })
	})
}

// Results the panel missed while the node was away.
func TestBackupsAreSettledOnReconnect(t *testing.T) {
	e := start(t, false)
	var j api.NodeJoin
	e.admin.must(201, "POST", "/api/nodes", api.CreateNodeRequest{Name: "vps", PublicHost: "play.example.com"}, &j)
	stop := e.connect(j)
	d := e.server(e.admin, "s")
	other := e.server(e.admin, "other")
	stop()
	e.eventually("offline", func() bool { return !e.online(j.Node.ID) })
	for id, server := range map[string]string{"done": d.ID, "lost": other.ID} {
		if err := e.p.st.CreateBackup(t.Context(), store.Backup{ServerID: server,
			Backup: api.Backup{ID: id, Name: id, CreatedBy: "root", CreatedAt: time.Now().Add(-time.Hour)}}); err != nil {
			t.Fatal(err)
		}
	}
	e.connect(j)
	e.eventually("both settled", func() bool {
		done, err1 := e.p.st.GetBackup(t.Context(), d.ID, "done")
		lost, err2 := e.p.st.GetBackup(t.Context(), other.ID, "lost")
		return err1 == nil && err2 == nil && done.State == "ready" && done.SizeBytes == 3 && done.SHA256 == "abc" && lost.State == "failed" && lost.Error != ""
	})
	// How a restore ended is news, but the backup stays good.
	ch, _ := e.admin.console("/api/servers/" + d.ID + "/ws")
	restored := func(f api.Frame) bool { return f.Type == "restore" }
	until(t, ch, func(f api.Frame) bool { return f.Type == "hello" }, nil)
	e.node.emit(nodeapi.Event{Type: "restore", ServerID: d.ID, Backup: &nodeapi.BackupResult{BackupID: "done", OK: true}})
	if f := until(t, ch, restored, nil); f.Message != "" || f.Backup == nil || f.Backup.Name != "done" {
		t.Errorf("%+v", f)
	}
	e.node.emit(nodeapi.Event{Type: "restore", ServerID: d.ID, Backup: &nodeapi.BackupResult{BackupID: "done", Error: "disk full"}})
	if f := until(t, ch, restored, nil); f.Message != "disk full" || f.Backup.State != "ready" {
		t.Errorf("%+v", f)
	}
	e.eventually("restore failure recorded", func() bool {
		var page api.Page[api.Activity]
		e.admin.must(200, "GET", "/api/servers/"+d.ID+"/activity", nil, &page)
		return slices.ContainsFunc(page.Items, func(a api.Activity) bool { return a.Event == "backup.restore_failed" })
	})
	if b, _ := e.p.st.GetBackup(t.Context(), d.ID, "done"); b.State != "ready" {
		t.Errorf("backup is %s", b.State)
	}
}

func (e *env) backup(server, schedule string, keep int) string {
	e.Helper()
	b, err := e.p.servers.CreateBackup(e.Context(), system, server, "", schedule, keep)
	if err != nil {
		e.Fatal(err)
	}
	e.eventually("backup ready", func() bool {
		got, err := e.p.st.GetBackup(e.Context(), server, b.ID)
		return err == nil && got.State == "ready"
	})
	time.Sleep(2 * time.Millisecond) // the order is by millisecond
	return b.ID
}

// ---------- files ----------

func TestFilesThroughThePanel(t *testing.T) {
	e := start(t, false)
	conns := e.join("remote")
	d := e.server(e.admin, "s")
	_ = conns
	path := "/api/servers/" + d.ID + "/files"

	res := e.admin.send("GET", path+"?path=/a%20b", nil)
	var list api.FileList
	json.NewDecoder(res.Body).Decode(&list)
	res.Body.Close()
	if list.Path != "/a b" {
		t.Errorf("path arrived as %q", list.Path)
	}
	if len(res.Cookies()) != 0 {
		t.Error("a node set a cookie on the panel's origin")
	}
	if !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers %v", res.Header)
	}
	if h := e.node.seen; h.Get("Cookie") != "" || h.Get("Authorization") != "" {
		t.Error("credentials were sent to the node")
	}

	e.admin.header.Set("If-Unmodified-Since-Ms", "1")
	e.admin.must(409, "PUT", path+"/content?path=/a", strings.NewReader("x"), nil)
	e.admin.header.Del("If-Unmodified-Since-Ms")

	// A download that breaks midway must not look complete.
	res = e.admin.send("GET", path+"/content?path=/breaks&download=1", nil)
	if n, err := io.Copy(io.Discard, res.Body); err == nil {
		t.Errorf("a broken download ended normally after %d bytes", n)
	}
	res.Body.Close()

	const size = 200 << 20
	var peak atomic.Uint64
	stop := make(chan struct{})
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	go func() {
		var m runtime.MemStats
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
				runtime.ReadMemStats(&m)
				peak.Store(max(peak.Load(), m.HeapInuse))
			}
		}
	}()
	e.admin.must(200, "PUT", path+"/content?path=/big", io.LimitReader(zeros{}, size), nil)
	if e.node.stored.Load() != size {
		t.Errorf("node stored %d bytes", e.node.stored.Load())
	}
	res = e.admin.send("GET", path+"/content?path=/big", nil)
	n, err := io.Copy(io.Discard, res.Body)
	res.Body.Close()
	if n != size || err != nil {
		t.Errorf("downloaded %d, %v", n, err)
	}
	close(stop)
	if grown := int64(peak.Load()) - int64(before.HeapInuse); grown > 48<<20 {
		t.Errorf("heap grew by %d MiB while streaming 200 MiB", grown>>20)
	} else {
		t.Logf("heap grew by at most %d MiB", grown>>20)
	}
}

// ---------- nodes ----------

// join creates a remote node and connects the fake one to it over the tunnel.
func (e *env) join(name string) (stop func()) {
	e.Helper()
	var j api.NodeJoin
	e.admin.must(201, "POST", "/api/nodes", api.CreateNodeRequest{Name: name, PublicHost: "play.example.com", PortStart: 30000, PortEnd: 30010}, &j)
	if !strings.HasPrefix(j.Command, "gapura node --panel "+e.srv.URL+" --token gpn_") {
		e.Errorf("command %q", j.Command)
	}
	return e.connect(j)
}

func (e *env) connect(j api.NodeJoin) (stop func()) {
	e.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		tunnel.Run(ctx, tunnel.Options{Panel: e.srv.URL, Token: j.Token, Handler: e.node, Log: slog.New(slog.DiscardHandler)})
	}()
	stop = func() { cancel(); <-done }
	e.Cleanup(stop)
	e.eventually("node online", func() bool { return e.online(j.Node.ID) })
	return stop
}

func (e *env) online(id string) bool {
	var n api.Node
	e.admin.must(200, "GET", "/api/nodes/"+id, nil, &n)
	return n.Online
}

func TestRemoteNode(t *testing.T) {
	e := start(t, false)
	if got, _ := e.admin.do("POST", "/api/servers", generic("s"), nil); got != 503 {
		t.Errorf("creating without any node: %d", got)
	}
	var j api.NodeJoin
	e.admin.must(201, "POST", "/api/nodes", api.CreateNodeRequest{Name: "vps", PublicHost: "play.example.com"}, &j)
	stop := e.connect(j)
	d := e.server(e.admin, "s")
	e.admin.must(409, "DELETE", "/api/nodes/"+j.Node.ID, nil, nil)

	stop()
	e.eventually("unknown", func() bool { return e.state(d.ID) == "unknown" })
	power := api.PowerRequest{Action: "start"}
	if got := e.admin.must(503, "POST", "/api/servers/"+d.ID+"/power", power, nil); got.Code != "node_offline" {
		t.Errorf("%+v", got)
	}
	e.admin.must(503, "GET", "/api/servers/"+d.ID+"/files?path=/", nil, nil)
	// Settings are saved now and arrive later.
	name := "changed while away"
	e.admin.must(200, "PATCH", "/api/servers/"+d.ID, api.UpdateServerRequest{Name: &name}, nil)
	stop = e.connect(j)
	if got := e.node.spec(d.ID).Name; got != name {
		t.Errorf("the node has %q", got)
	}
	e.admin.must(202, "POST", "/api/servers/"+d.ID+"/power", power, nil)

	// A second connection with the same token takes over without a gap.
	syncs := e.node.syncs.Load()
	stopSecond := e.connect(j)
	e.eventually("second connection synced", func() bool { return e.node.syncs.Load() > syncs })
	stop()
	time.Sleep(100 * time.Millisecond)
	if !e.online(j.Node.ID) {
		t.Error("the end of the replaced connection took the node offline")
	}
	stopSecond()

	stop = e.connect(j)
	var fresh api.NodeJoin
	e.admin.must(200, "POST", "/api/nodes/"+j.Node.ID+"/token", nil, &fresh)
	e.eventually("old token refused", func() bool { return !e.online(j.Node.ID) })
	stop()

	// Deleting works without the node; it removes the files when it is back,
	// but never those of a server that the panel does not know to be deleted.
	e.node.set("stranger", "running")
	e.admin.must(204, "DELETE", "/api/servers/"+d.ID, nil, nil)
	e.admin.must(404, "GET", "/api/servers/"+d.ID, nil, nil)
	if e.node.spec(d.ID).ID == "" {
		t.Fatal("the fake node lost the server by itself")
	}
	e.connect(fresh)
	e.node.mu.Lock()
	_, deleted := e.node.states[d.ID]
	_, stranger := e.node.states["stranger"]
	e.node.mu.Unlock()
	if deleted || !stranger {
		t.Errorf("deleted server still there: %v, foreign server still there: %v", deleted, stranger)
	}
	if left, err := e.p.st.PendingDeletions(t.Context(), j.Node.ID); len(left) != 0 || err != nil {
		t.Errorf("%v %v", left, err)
	}
	var n api.Node
	e.admin.must(200, "GET", "/api/nodes/"+j.Node.ID, nil, &n)
	if !slices.ContainsFunc(n.Info.Warnings, func(w string) bool { return strings.Contains(w, "stranger") }) {
		t.Errorf("no word about the unknown server: %q", n.Info.Warnings)
	}
	e.admin.must(204, "DELETE", "/api/nodes/"+j.Node.ID, nil, nil)
}

// ---------- realtime ----------

func (c *client) dial(path string) *websocket.Conn {
	c.e.Helper()
	ws, _, err := websocket.Dial(c.e.Context(), "ws"+strings.TrimPrefix(c.e.srv.URL, "http")+path,
		&websocket.DialOptions{HTTPClient: &c.http, HTTPHeader: c.header})
	if err != nil {
		c.e.Fatal(err)
	}
	c.e.Cleanup(func() { ws.CloseNow() })
	return ws
}

func (c *client) console(path string) (<-chan api.Frame, *websocket.Conn) {
	c.e.Helper()
	ws := c.dial(path)
	ch := make(chan api.Frame, 1000)
	go func() {
		defer close(ch)
		for {
			var f api.Frame
			if wsjson.Read(context.Background(), ws, &f) != nil {
				return
			}
			ch <- f
		}
	}()
	return ch, ws
}

func (c *client) frames(path string) <-chan api.Frame {
	c.e.Helper()
	res := c.send("GET", path, nil)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		c.e.Fatalf("%d %v", res.StatusCode, res.Header)
	}
	c.e.Cleanup(func() { res.Body.Close() })
	ch := make(chan api.Frame, 1000)
	go func() {
		defer close(ch)
		for lines := bufio.NewScanner(res.Body); lines.Scan(); {
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				var f api.Frame
				json.Unmarshal([]byte(data), &f)
				ch <- f
			}
		}
	}()
	return ch
}

// until reads frames up to the wanted one; seen gets the others.
func until(t *testing.T, ch <-chan api.Frame, want func(api.Frame) bool, seen func(api.Frame)) api.Frame {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case f, ok := <-ch:
			if !ok {
				t.Fatal("stream ended")
			}
			if want(f) {
				return f
			}
			if seen != nil {
				seen(f)
			}
		case <-timeout:
			t.Fatal("the frame did not come")
		}
	}
}

func TestEventsAreFiltered(t *testing.T) {
	e := start(t, true)
	mine := e.server(e.admin, "shared")
	hidden := e.server(e.admin, "hidden")
	member, u := e.user("ayu", api.Quota{})
	ch := member.frames("/api/events")
	noLeak := func(f api.Frame) {
		if f.ServerID == hidden.ID || f.Type == "node" {
			t.Errorf("leaked %+v", f)
		}
	}
	is := func(typ, id string) func(api.Frame) bool {
		return func(f api.Frame) bool { return f.Type == typ && f.ServerID == id }
	}
	e.admin.must(201, "POST", "/api/servers/"+mine.ID+"/members", api.SaveMemberRequest{Login: "ayu"}, nil)
	until(t, ch, is("server_created", mine.ID), noLeak)
	e.node.set(hidden.ID, "running")
	e.node.set(mine.ID, "running")
	if f := until(t, ch, is("state", mine.ID), noLeak); f.State != "running" {
		t.Errorf("%+v", f)
	}
	// Told again when their access changes, so that an open page can follow.
	e.admin.must(200, "PATCH", "/api/servers/"+mine.ID+"/members/"+u.ID, api.SaveMemberRequest{Permissions: []string{api.PermPower}}, nil)
	until(t, ch, is("server_created", mine.ID), noLeak)
	e.admin.must(204, "DELETE", "/api/servers/"+mine.ID+"/members/"+u.ID, nil, nil)
	until(t, ch, is("server_deleted", mine.ID), noLeak)
	e.node.set(mine.ID, "offline")

	admin := e.admin.frames("/api/events")
	until(t, admin, func(f api.Frame) bool { return f.Type == "node" && *f.Online }, nil)
	third := e.server(e.admin, "third")
	until(t, admin, is("server_created", third.ID), nil)
	e.admin.must(204, "DELETE", "/api/servers/"+third.ID, nil, nil)
	until(t, admin, is("server_deleted", third.ID), nil)

	yes := true
	e.admin.must(200, "PATCH", "/api/users/"+u.ID, api.UpdateUserRequest{Suspended: &yes}, nil)
	for f := range ch { // ends, because the stream is closed
		if f.ServerID == mine.ID {
			t.Errorf("after losing access: %+v", f)
		}
	}
}

// A restore outlives the page that started it, so its state travels with the server's.
func TestBusyServer(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	ch := e.admin.frames("/api/events")
	at := time.Now().UTC().Truncate(time.Second)
	e.node.emit(nodeapi.Event{Type: "state", ServerID: d.ID, Status: &nodeapi.ServerStatus{State: "crashed", Busy: "restore", RestartAt: &at,
		Stats: &api.ServerStats{DiskMB: 7, At: at}}})
	state := func(f api.Frame) bool { return f.Type == "state" && f.State == "crashed" }
	if f := until(t, ch, state, nil); f.Busy != "restore" {
		t.Errorf("%+v", f)
	}
	if f := until(t, e.admin.frames("/api/events"), state, nil); f.Busy != "restore" {
		t.Errorf("on connect: %+v", f)
	}
	var got api.ServerDetail
	e.admin.must(200, "GET", "/api/servers/"+d.ID, nil, &got)
	if got.Busy != "restore" || got.RestartAt == nil || !got.RestartAt.Equal(at) || got.Stats == nil || got.Stats.DiskMB != 7 {
		t.Errorf("%q %v %+v", got.Busy, got.RestartAt, got.Stats)
	}
	e.node.set(d.ID, "offline")
	if f := until(t, ch, func(f api.Frame) bool { return f.Type == "state" && f.State == "offline" }, nil); f.Busy != "" {
		t.Errorf("%+v", f)
	}
}

// The game runs, and still nobody can join.
func TestClosedPort(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	ch := e.admin.frames("/api/events")
	tell := func(port int) {
		e.node.emit(nodeapi.Event{Type: "state", ServerID: d.ID, Status: &nodeapi.ServerStatus{State: "running", ClosedPort: port}})
	}
	tell(0)
	until(t, ch, func(f api.Frame) bool { return f.State == "running" }, nil)
	tell(19132)
	closed := func(f api.Frame) bool { return f.Type == "state" && f.State == "running" && f.ClosedPort == 19132 }
	until(t, ch, closed, nil)
	until(t, e.admin.frames("/api/events"), closed, nil)
	var got api.ServerDetail
	e.admin.must(200, "GET", "/api/servers/"+d.ID, nil, &got)
	if got.ClosedPort != 19132 {
		t.Errorf("%+v", got)
	}
	tell(0)
	until(t, ch, func(f api.Frame) bool { return f.State == "running" && f.ClosedPort == 0 }, nil)
}

// A server keeps the template it was created with, but its node has to know what
// we learned about the game's ports since.
func TestOldServersLearnAboutPorts(t *testing.T) {
	e := start(t, true)
	req := generic("s")
	req.TemplateID, req.Variables = "minecraft-bedrock", map[string]string{"EULA": "true"}
	req.Limits.MemoryMB = 1024
	var d api.ServerDetail
	e.admin.must(201, "POST", "/api/servers", req, &d)
	if _, err := e.p.st.W.Exec(`UPDATE servers SET template = json_set(json_remove(template, '$.ports[0].listens', '$.ports[0].must_be_free'), '$.name', 'Old')`); err != nil {
		t.Fatal(err)
	}
	e.admin.must(200, "PATCH", "/api/servers/"+d.ID, map[string]string{"name": "new"}, nil) // tells the node
	e.node.mu.Lock()
	defer e.node.mu.Unlock()
	if got := e.node.specs[d.ID].Template; got.Name != "Old" || got.Ports[0].Listens != "tcp" || !got.Ports[0].MustBeFree {
		t.Errorf("%s %+v", got.Name, got.Ports)
	}
}

func TestEventsReplayStats(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	e.node.set(d.ID, "running")
	base := time.Now().Truncate(time.Second)
	for i := range 70 {
		e.node.emit(nodeapi.Event{Type: "stats", ServerID: d.ID, Stats: &api.ServerStats{MemoryMB: i, At: base.Add(time.Duration(i) * time.Second),
			Players: &api.Players{Online: i, Max: 80, Names: []string{"ayu"}}}})
	}
	e.eventually("last sample", func() bool {
		var d2 api.ServerDetail
		e.admin.must(200, "GET", "/api/servers/"+d.ID, nil, &d2)
		return d2.Stats != nil && d2.Stats.MemoryMB == 69
	})
	var got []int
	until(t, e.admin.frames("/api/events"), func(f api.Frame) bool { return f.Type == "node" }, func(f api.Frame) {
		if f.Type == "stats" {
			got = append(got, f.Stats.MemoryMB)
			if last := f.Stats.MemoryMB == 69; f.Stats.Players.Online != f.Stats.MemoryMB || last != (len(f.Stats.Players.Names) == 1) {
				t.Errorf("%+v", f.Stats.Players)
			}
		}
	})
	if len(got) != 60 || got[0] != 10 || !slices.IsSorted(got) {
		t.Errorf("replayed %v", got)
	}
}

func TestConsole(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	member, u := e.user("ayu", api.Quota{})
	base := "/api/servers/" + d.ID
	e.admin.must(201, "POST", base+"/members", api.SaveMemberRequest{Login: "ayu", Permissions: []string{api.PermConsoleRead}}, nil)
	ch, ws := member.console(base + "/ws")
	typ := func(typ string) func(api.Frame) bool { return func(f api.Frame) bool { return f.Type == typ } }
	if f := until(t, ch, typ("hello"), nil); f.State != "offline" || len(f.Lines) != 1 {
		t.Errorf("%+v", f)
	}
	until(t, ch, typ("line"), nil)
	say := func() { wsjson.Write(t.Context(), ws, api.Frame{Type: "command", Command: "say hi"}) }
	say()
	until(t, ch, typ("error"), nil) // may read only
	e.admin.must(200, "PATCH", base+"/members/"+u.ID, api.SaveMemberRequest{Permissions: []string{api.PermConsoleRead, api.PermConsoleWrite}}, nil)
	say()
	e.eventually("command recorded", func() bool {
		var page api.Page[api.Activity]
		e.admin.must(200, "GET", base+"/activity", nil, &page)
		return slices.ContainsFunc(page.Items, func(a api.Activity) bool { return a.Event == "server.command" && a.ActorName == "ayu" })
	})
	e.node.set(d.ID, "running")
	until(t, ch, func(f api.Frame) bool { return f.Type == "state" && f.State == "running" }, nil)

	e.admin.must(204, "DELETE", base+"/members/"+u.ID, nil, nil)
	timeout := time.After(5 * time.Second)
	for {
		select {
		case _, open := <-ch:
			if !open {
				return
			}
		case <-timeout:
			t.Fatal("a removed member still reads the console")
		}
	}
}

// ---------- the rest ----------

func TestUIAndMisc(t *testing.T) {
	e := start(t, true)
	c := e.client()
	res := c.send("GET", "/servers/abc/console", nil)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") ||
		res.Header.Get("Cache-Control") != "no-cache" || strings.Contains(strings.Split(res.Header.Get("Content-Security-Policy"), "style-src")[0], "unsafe") {
		t.Errorf("%d %v", res.StatusCode, res.Header)
	}
	if res := c.send("GET", "/assets/gone-123.js", nil); res.StatusCode != 404 {
		t.Errorf("missing asset: %d", res.StatusCode)
	}
	if got := c.must(404, "GET", "/api/nope", nil, nil); got.Code != "not_found" {
		t.Errorf("%+v", got)
	}
	c.must(404, "POST", "/api/bootstrap", nil, nil)

	c.must(401, "GET", "/metrics", nil, nil)
	c.header.Set("Authorization", "Bearer scrape")
	res = c.send("GET", "/metrics", nil)
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(b), `gapura_node_up{node="Local"} 1`) {
		t.Errorf("%d %s", res.StatusCode, b)
	}

	var o api.Overview
	e.server(e.admin, "s")
	e.admin.must(200, "GET", "/api/overview", nil, &o)
	if o.Servers != 1 || o.NodesOnline != 1 || o.MemoryTotalMB != 8192 {
		t.Errorf("%+v", o)
	}
}

func TestForwardedProtoMakesCookieSecure(t *testing.T) {
	e := start(t, false)
	c := e.client()
	c.header.Set("X-Forwarded-Proto", "https")
	res := c.send("POST", "/api/auth/login", api.LoginRequest{Login: "root", Password: password})
	res.Body.Close()
	if ck := res.Cookies(); len(ck) != 1 || !ck[0].Secure {
		t.Errorf("%+v", ck)
	}
	if u, _ := url.Parse(e.srv.URL); u.Scheme != "http" {
		t.Fatal("the test needs plain http")
	}
}
