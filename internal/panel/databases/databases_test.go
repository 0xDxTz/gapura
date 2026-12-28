package databases

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

// realHost returns an account of a MariaDB or MySQL server for tests, given as
// GAPURA_TEST_MYSQL=user:password@tcp(host:port)/ with every privilege.
func realHost(t *testing.T) target {
	t.Helper()
	dsn := os.Getenv("GAPURA_TEST_MYSQL")
	if dsn == "" {
		t.Skip("GAPURA_TEST_MYSQL is not set")
	}
	c, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	host, port, err := net.SplitHostPort(c.Addr)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(port)
	return target{host, c.User, c.Passwd, n}
}

type sealer struct{}

func (sealer) Seal(s string) (string, error) { return "sealed:" + s, nil }
func (sealer) Open(s string) (string, error) { return strings.TrimPrefix(s, "sealed:"), nil }

// fixture is a panel with only the databases feature.
type fixture struct {
	*testing.T
	*Service
	mux     *http.ServeMux
	owner   store.User
	servers map[string]string // id -> what "member" may do there
	mu      sync.Mutex
	log     []string // recorded events and everything that was logged
}

func (f *fixture) Handle(pattern string, h http.Handler) { f.mux.Handle(pattern, h) }

func (f *fixture) Record(_ context.Context, _ core.Actor, event string, _ *core.ServerRef, data map[string]any) {
	b, _ := json.Marshal(data)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, event+" "+string(b))
}

func (f *fixture) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, string(p))
	return len(p), nil
}

type fakeServers struct {
	core.Servers
	f *fixture
}

func (s fakeServers) Authorize(_ context.Context, a core.Actor, id, perm string) (core.ServerRef, error) {
	perms, ok := s.f.servers[id]
	switch {
	case !ok:
		return core.ServerRef{}, httpx.NotFound("Server")
	case !a.Admin && a.UserID != s.f.owner.ID && !strings.Contains(perms, perm):
		return core.ServerRef{}, httpx.Forbidden("no")
	}
	return core.ServerRef{ID: id, Name: id, OwnerID: s.f.owner.ID}, nil
}

func newFixture(t *testing.T, quota int) *fixture {
	t.Helper()
	ctx := t.Context()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f := &fixture{T: t, mux: http.NewServeMux(), servers: map[string]string{}}
	f.Service = New(st, sealer{}, fakeServers{f: f}, f)
	f.Routes(f)
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(f, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	f.owner = store.User{ID: store.NewID(), Username: "ayu", Email: "a@x", Role: "user", Quota: api.Quota{Servers: 9, Databases: quota}, CreatedAt: time.Now()}
	node := store.Node{Node: api.Node{ID: "n", Name: "n", PublicHost: "h", PortStart: 1, PortEnd: 9, CreatedAt: time.Now()}}
	if err := errors.Join(st.CreateUser(ctx, f.owner, true), st.CreateNode(ctx, node)); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) server() string {
	f.Helper()
	id := store.NewID()
	if _, err := f.st.CreateServer(f.Context(), store.Server{ID: id, Name: id, Emblem: id, OwnerID: f.owner.ID, TemplateID: "t", TemplateJSON: []byte("{}"),
		Variables: map[string]string{}, CreatedAt: time.Now()}, nil, store.Place{Candidates: []store.Candidate{{NodeID: "n"}}}); err != nil {
		f.Fatal(err)
	}
	f.servers[id] = ""
	return id
}

func (f *fixture) call(as, method, path string, body, out any, want int) api.Error {
	f.Helper()
	a := map[string]core.Actor{"admin": {UserID: "root", Name: "root", Admin: true}, "owner": {UserID: f.owner.ID, Name: "ayu"}, "member": {UserID: "m", Name: "m"}}[as]
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r.WithContext(core.WithActor(r.Context(), a)))
	var e api.Error
	if w.Code >= 400 {
		json.Unmarshal(w.Body.Bytes(), &e)
	} else if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			f.Fatal(err)
		}
	}
	if w.Code != want {
		f.Fatalf("%s %s %s: %d %s, want %d", as, method, path, w.Code, w.Body, want)
	}
	return e
}

func (f *fixture) host(t target, max int) api.DatabaseHost {
	f.Helper()
	var h api.DatabaseHost
	f.call("admin", "POST", "/api/database-hosts", api.SaveDatabaseHostRequest{Name: "Main", Host: t.Host, Port: t.Port, Username: t.Username, Password: t.Password, MaxDatabases: max}, &h, 201)
	return h
}

func login(t target, d api.Database, fn func(*sql.DB) error) error {
	c := mysql.NewConfig()
	c.User, c.Passwd, c.Net, c.Addr, c.DBName, c.Timeout = d.Username, d.Password, "tcp", net.JoinHostPort(t.Host, strconv.Itoa(t.Port)), d.Name, 5*time.Second
	connector, err := mysql.NewConnector(c)
	if err != nil {
		return err
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	return fn(db)
}

func TestDatabaseLifecycle(t *testing.T) {
	real := realHost(t)
	f := newFixture(t, 2)
	h := f.host(real, 0)
	id := f.server()
	path := "/api/servers/" + id + "/databases"
	var d, other api.Database
	f.call("owner", "POST", path, api.CreateDatabaseRequest{Name: "World"}, &d, 201)
	if d.Name != "s_"+id+"_world" || d.Username != d.Name || len(d.Username) > 32 || d.Password == "" || d.Host != real.Host || d.Port != real.Port || d.HostID != h.ID {
		t.Errorf("%+v", d)
	}
	// It works, holds any text, and may do what plugins do.
	if err := login(real, d, func(db *sql.DB) error {
		_, err := db.Exec("CREATE TABLE t (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(50))")
		if err == nil {
			_, err = db.Exec("INSERT INTO t (name) VALUES (?)", "Åyu 🎮")
		}
		if err == nil {
			_, err = db.Exec("CREATE VIEW v AS SELECT * FROM t")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f.call("owner", "POST", path, api.CreateDatabaseRequest{Name: "world"}, nil, 400) // taken
	f.call("owner", "POST", path, api.CreateDatabaseRequest{Name: "other"}, &other, 201)
	if e := f.call("owner", "POST", path, api.CreateDatabaseRequest{Name: "third"}, nil, 403); e.Code != "quota_exceeded" {
		t.Errorf("%+v", e)
	}

	// Nobody gets into a neighbour, not even one whose name fits the pattern
	// that an unescaped "_" in a grant would open.
	lookalike := strings.Replace(d.Name, "_world", "xworld", 1)
	if err := real.with(t.Context(), func(ctx context.Context, c *sql.Conn) error {
		return exec(ctx, c, "x", "CREATE DATABASE "+ident(lookalike), false)
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		real.with(context.Background(), func(ctx context.Context, c *sql.Conn) error {
			return exec(ctx, c, "x", "DROP DATABASE "+ident(lookalike), false)
		})
	})
	login(real, d, func(db *sql.DB) error {
		for _, forbidden := range []string{
			"CREATE TABLE " + ident(other.Name) + ".x (id INT)", "CREATE TABLE " + ident(lookalike) + ".x (id INT)",
			"CREATE DATABASE evil", "SELECT * FROM mysql.global_priv", "SELECT * FROM mysql.user",
			"CREATE USER evil", "GRANT ALL PRIVILEGES ON " + ident(d.Name) + ".* TO " + account(other.Name),
		} {
			if _, err := db.Exec(forbidden); err == nil {
				t.Errorf("allowed: %s", forbidden)
			}
		}
		return nil
	})

	// Only databases.write shows passwords.
	f.servers[id] = api.PermDatabasesRead
	var list api.DatabaseList
	f.call("member", "GET", path, nil, &list, 200)
	if len(list.Items) != 2 || list.Items[0].Password != "" || list.Remaining != 0 || len(list.Hosts) != 1 {
		t.Errorf("%+v", list)
	}
	f.call("member", "POST", path+"/"+d.ID+"/password", nil, nil, 403)
	f.call("owner", "GET", path, nil, &list, 200)
	if list.Items[1].Password != d.Password {
		t.Errorf("the owner sees %q", list.Items[1].Password)
	}

	was := d
	f.call("owner", "POST", path+"/"+d.ID+"/password", nil, &d, 200)
	ping := func(d api.Database) error { return login(real, d, func(db *sql.DB) error { return db.Ping() }) }
	if ping(was) == nil || ping(d) != nil || d.Password == was.Password {
		t.Error("the password was not replaced")
	}
	f.call("owner", "DELETE", path+"/"+d.ID, nil, nil, 204)
	if ping(d) == nil {
		t.Error("the deleted database still opens")
	}
	f.call("owner", "DELETE", path+"/"+d.ID, nil, nil, 404)

	// A server that goes takes its databases along; an open connection does
	// not hold that up.
	f.call("admin", "DELETE", "/api/database-hosts/"+h.ID, nil, nil, 409)
	login(real, other, func(db *sql.DB) error {
		if err := db.Ping(); err != nil {
			t.Error(err)
		}
		if err := f.st.DeleteServer(t.Context(), id, false); err != nil {
			t.Error(err)
		}
		f.sweep(t.Context(), "")
		return nil
	})
	if ping(other) == nil {
		t.Error("the database of the deleted server still opens")
	}
	if left, _ := f.st.LeftoverDatabases(t.Context()); len(left) != 0 {
		t.Errorf("%d left over", len(left))
	}
	f.call("admin", "DELETE", "/api/database-hosts/"+h.ID, nil, nil, 204)

	for _, line := range f.log {
		for _, secret := range []string{d.Password, was.Password, other.Password, real.Password, "IDENTIFIED"} {
			if strings.Contains(line, secret) {
				t.Errorf("a secret was logged: %s", line)
			}
		}
	}
}

// gate is a TCP proxy that can be closed, to make a host unreachable.
func gate(t *testing.T, to target) (target, *atomic.Bool) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var shut atomic.Bool
	real := net.JoinHostPort(to.Host, strconv.Itoa(to.Port))
	go func() {
		for {
			in, err := ln.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", real)
			if err != nil || shut.Load() {
				in.Close()
				continue
			}
			go func() { io.Copy(out, in); out.Close() }()
			go func() { io.Copy(in, out); in.Close() }()
		}
	}()
	to.Host, to.Port = "127.0.0.1", ln.Addr().(*net.TCPAddr).Port
	return to, &shut
}

func TestUnreachableHostIsRetried(t *testing.T) {
	real := realHost(t)
	via, shut := gate(t, real)
	f := newFixture(t, 5)
	h := f.host(via, 2)
	gone, stays := f.server(), f.server()
	var a, b api.Database
	f.call("owner", "POST", "/api/servers/"+gone+"/databases", api.CreateDatabaseRequest{Name: "a"}, &a, 201)
	f.call("owner", "POST", "/api/servers/"+stays+"/databases", api.CreateDatabaseRequest{Name: "b"}, &b, 201)
	f.call("owner", "POST", "/api/servers/"+stays+"/databases", api.CreateDatabaseRequest{Name: "c"}, nil, 409) // the host is full

	shut.Store(true)
	if e := f.call("owner", "POST", "/api/servers/"+stays+"/databases/"+b.ID+"/password", nil, nil, 502); strings.Contains(e.Message, "EOF") || e.Message == "" {
		t.Errorf("%+v", e)
	}
	f.call("owner", "DELETE", "/api/servers/"+stays+"/databases/"+b.ID, nil, nil, 204)
	if err := f.st.DeleteServer(t.Context(), gone, false); err != nil {
		t.Fatal(err)
	}
	f.sweep(t.Context(), "")
	f.call("owner", "POST", "/api/servers/"+stays+"/databases", api.CreateDatabaseRequest{Name: "d"}, nil, 502)
	var hosts []api.DatabaseHost
	f.call("admin", "GET", "/api/database-hosts", nil, &hosts, 200)
	if hosts[0].Databases != 0 || hosts[0].Leftover != 3 || !strings.Contains(hosts[0].LastError, "does not answer") {
		t.Errorf("%+v", hosts[0])
	}
	open := func(d api.Database) bool { return login(real, d, func(db *sql.DB) error { return db.Ping() }) == nil }
	if !open(a) || !open(b) {
		t.Error("the databases went although the host was away")
	}

	shut.Store(false)
	f.sweep(t.Context(), "")
	hosts = nil
	f.call("admin", "GET", "/api/database-hosts", nil, &hosts, 200)
	if open(a) || open(b) || hosts[0].Leftover != 0 || hosts[0].LastError != "" {
		t.Errorf("not cleaned up: %+v", hosts[0])
	}
	f.call("admin", "DELETE", "/api/database-hosts/"+h.ID, nil, nil, 204)
}

func TestHostsAreTestedWhenSaved(t *testing.T) {
	real := realHost(t)
	f := newFixture(t, 1)
	req := api.SaveDatabaseHostRequest{Name: "Main", Host: real.Host, Port: real.Port, Username: real.Username, Password: "wrong"}
	if e := f.call("admin", "POST", "/api/database-hosts", req, nil, 400); e.Fields["password"] == "" {
		t.Errorf("%+v", e)
	}
	// An account that may sign in but not create users is no use.
	limited, pw := "gapura_limited", newPassword()
	if err := real.with(t.Context(), func(ctx context.Context, c *sql.Conn) error {
		return errors.Join(exec(ctx, c, "x", "CREATE USER "+account(limited)+" IDENTIFIED BY "+text(pw), true),
			exec(ctx, c, "x", "GRANT CREATE, DROP ON *.* TO "+account(limited), false))
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		real.with(context.Background(), func(ctx context.Context, c *sql.Conn) error {
			return exec(ctx, c, "x", "DROP USER "+account(limited), false)
		})
	})
	weak := req
	weak.Username, weak.Password = limited, pw
	if e := f.call("admin", "POST", "/api/database-hosts", weak, nil, 400); !strings.Contains(e.Message, "create user") {
		t.Errorf("%+v", e)
	}
	real.with(t.Context(), func(ctx context.Context, c *sql.Conn) error {
		var left int
		c.QueryRowContext(ctx, "SELECT count(*) FROM information_schema.schemata WHERE schema_name LIKE 'gapura_test%'").Scan(&left)
		if left != 0 {
			t.Errorf("%d test databases were left behind", left)
		}
		return nil
	})

	h := f.host(real, 0)
	req.Password = ""
	req.Name = "Renamed"
	f.call("admin", "PATCH", "/api/database-hosts/"+h.ID, req, &h, 200) // the saved password still counts
	if h.Name != "Renamed" {
		t.Errorf("%+v", h)
	}
	// but it is not sent to another address.
	req.Host = "127.0.0.2"
	if e := f.call("admin", "PATCH", "/api/database-hosts/"+h.ID, req, nil, 400); e.Fields["password"] == "" {
		t.Errorf("%+v", e)
	}
}

func TestWithoutHosts(t *testing.T) {
	f := newFixture(t, 1)
	path := "/api/servers/" + f.server() + "/databases"
	f.call("owner", "POST", path, api.CreateDatabaseRequest{Name: "x"}, nil, 409)
	f.call("owner", "POST", path, api.CreateDatabaseRequest{Name: "x`; DROP"}, nil, 400)
	f.call("owner", "GET", "/api/database-hosts", nil, nil, 403)
	f.call("owner", "GET", "/api/servers/nope/databases", nil, nil, 404)
	closed := target{"127.0.0.1", "u", "p", 1}
	e := f.call("admin", "POST", "/api/database-hosts", api.SaveDatabaseHostRequest{Name: "a", Host: closed.Host, Port: closed.Port, Username: "u", Password: "secret-pw"}, nil, 400)
	if !strings.Contains(e.Fields["host"], "does not answer") || strings.Contains(e.Message, "secret-pw") {
		t.Errorf("%+v", e)
	}
	if check("a`b", "") == nil || check("ok", "it's") == nil || ident("a`b") != "`a``b`" || text(`a'\`) != `'a''\\'` {
		t.Error("quoting")
	}
}

// Quotas hold when requests come at once.
func TestQuotaRace(t *testing.T) {
	real := realHost(t)
	f := newFixture(t, 3)
	f.host(real, 0)
	id := f.server()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			b, _ := json.Marshal(api.CreateDatabaseRequest{Name: "n" + strconv.Itoa(i)})
			r := httptest.NewRequest("POST", "/api/servers/"+id+"/databases", bytes.NewReader(b))
			f.mux.ServeHTTP(httptest.NewRecorder(), r.WithContext(core.WithActor(r.Context(), core.Actor{UserID: f.owner.ID})))
		})
	}
	wg.Wait()
	list, err := f.st.ListDatabases(t.Context(), id)
	if err != nil || len(list) != 3 {
		t.Errorf("%d databases, %v", len(list), err)
	}
	f.st.DeleteServer(t.Context(), id, false)
	f.sweep(t.Context(), "")
}

// However changes interleave, the password the panel shows is the real one,
// and nothing stays on the host that the panel does not know of.
func TestChangesAtTheSameMoment(t *testing.T) {
	real := realHost(t)
	f := newFixture(t, 20)
	f.host(real, 0)
	id := f.server()
	path := "/api/servers/" + id + "/databases"
	var d api.Database
	f.call("owner", "POST", path, api.CreateDatabaseRequest{Name: "a"}, &d, 201)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			r := httptest.NewRequest("POST", path+"/"+d.ID+"/password", nil)
			f.mux.ServeHTTP(httptest.NewRecorder(), r.WithContext(core.WithActor(r.Context(), core.Actor{UserID: f.owner.ID})))
		})
	}
	wg.Wait()
	var list api.DatabaseList
	f.call("owner", "GET", path, nil, &list, 200)
	if err := login(real, list.Items[0], func(db *sql.DB) error { return db.Ping() }); err != nil {
		t.Errorf("the shown password does not work: %v", err)
	}

	for i := range 6 { // the server goes while a database of it is created
		wg.Go(func() {
			b, _ := json.Marshal(api.CreateDatabaseRequest{Name: "x" + strconv.Itoa(i)})
			r := httptest.NewRequest("POST", path, bytes.NewReader(b))
			f.mux.ServeHTTP(httptest.NewRecorder(), r.WithContext(core.WithActor(r.Context(), core.Actor{UserID: f.owner.ID})))
		})
	}
	time.Sleep(5 * time.Millisecond)
	if err := f.st.DeleteServer(t.Context(), id, false); err != nil {
		t.Fatal(err)
	}
	f.sweep(t.Context(), "")
	wg.Wait()
	f.sweep(t.Context(), "")
	real.with(t.Context(), func(ctx context.Context, c *sql.Conn) error {
		var left int
		if err := c.QueryRowContext(ctx, "SELECT count(*) FROM information_schema.schemata WHERE schema_name LIKE '%"+id+"%'").Scan(&left); left != 0 || err != nil {
			t.Errorf("%d databases were left behind, %v", left, err)
		}
		return nil
	})
}
