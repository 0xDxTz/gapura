package activity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

var (
	admin = core.Actor{UserID: "u-admin", Name: "root", Admin: true, IP: "10.0.0.1"}
	alice = core.Actor{UserID: "u-alice", Name: "alice", IP: "10.0.0.2"} // owns s1
	bob   = core.Actor{UserID: "u-bob", Name: "bob", IP: "10.0.0.3"}     // activity.read on s1
	carol = core.Actor{UserID: "u-carol", Name: "carol", IP: "10.0.0.4"} // member of s1 without it
	s1    = &core.ServerRef{ID: "s1", Name: "Survival"}
	s2    = &core.ServerRef{ID: "s2", Name: "Creative"}
)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	exec := func(q string, args ...any) {
		if _, err := st.W.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range []core.Actor{admin, alice, bob, carol} {
		exec("INSERT INTO users (id, username, email, password_hash, role, created_at) VALUES (?,?,?,'','user',0)", a.UserID, a.Name, a.Name)
	}
	exec("INSERT INTO nodes (id, name, token_hash, public_host, port_start, port_end, created_at) VALUES ('n','n','','',1,2,0)")
	for _, s := range []*core.ServerRef{s1, s2} {
		owner := alice.UserID
		if s == s2 {
			owner = admin.UserID
		}
		exec("INSERT INTO servers (id, emblem, name, owner_id, node_id, template_id, template, memory_mb, cpu_percent, disk_mb, created_at) VALUES (?1,?1,?2,?3,'n','t','{}',1,1,1,0)", s.ID, s.Name, owner)
	}
	exec(`INSERT INTO members VALUES ('s1', ?, '["console.read","activity.read"]', 0)`, bob.UserID)
	exec(`INSERT INTO members VALUES ('s1', ?, '["console.read"]', 0)`, carol.UserID)
	return st
}

type servers struct{ core.Servers }

func (servers) Authorize(_ context.Context, a core.Actor, id, perm string) (core.ServerRef, error) {
	if id == "s1" && perm == api.PermActivityRead && (a.Admin || a.UserID == alice.UserID || a.UserID == bob.UserID) {
		return *s1, nil
	}
	return core.ServerRef{}, httpx.NotFound("Server")
}

func get[T any](t *testing.T, h http.Handler, a core.Actor, path string, want int) T {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req.WithContext(core.WithActor(req.Context(), a)))
	if w.Code != want {
		t.Fatalf("GET %s = %d %s, want %d", path, w.Code, w.Body, want)
	}
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCloseFlushesAndSinksGetStoredEntries(t *testing.T) {
	st := openStore(t)
	var sunk []api.Activity // only the writer goroutine appends; Close orders the read
	l := New(st, func(a api.Activity) { sunk = append(sunk, a) })
	const writers, each = 8, 200
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() {
			for i := range each {
				l.Record(context.Background(), alice, "server.command", s1, map[string]any{"command": fmt.Sprint(w, i)})
			}
		})
	}
	wg.Wait()
	l.Close()
	l.Record(context.Background(), alice, "late", nil, nil) // must neither block nor panic

	var n int
	if err := st.R.QueryRow("SELECT count(*) FROM activity").Scan(&n); err != nil || n != writers*each {
		t.Fatalf("stored %d, %v", n, err)
	}
	if len(sunk) != n {
		t.Fatalf("sink got %d of %d", len(sunk), n)
	}
	for _, a := range sunk {
		if a.ID == "" {
			t.Fatal("sink got an entry without id")
		}
	}
}

func TestPagingAndFilter(t *testing.T) {
	st := openStore(t)
	l := New(st)
	for i := range 7 {
		l.Record(context.Background(), alice, "server.power", s1, map[string]any{"n": i})
		l.Record(context.Background(), alice, "serverless_x", s2, nil)
	}
	l.Close()
	mux := http.NewServeMux()
	l.Routes(mux, servers{})

	var got []any
	cursor, pages := "", 0
	for {
		p := get[api.Page[api.Activity]](t, mux, admin, "/api/activity?event=server.&limit=3&cursor="+cursor, 200)
		for _, a := range p.Items {
			got = append(got, a.Data["n"])
		}
		pages++
		if cursor = p.NextCursor; cursor == "" {
			break
		}
	}
	if fmt.Sprint(got) != "[6 5 4 3 2 1 0]" || pages != 3 {
		t.Fatalf("got %v in %d pages", got, pages)
	}
	if p := get[api.Page[api.Activity]](t, mux, bob, "/api/servers/s1/activity?limit=7", 200); len(p.Items) != 7 || p.NextCursor != "" {
		t.Fatalf("server page: %d items, cursor %q", len(p.Items), p.NextCursor)
	} else if p.Items[0].IP != "" {
		t.Fatal("a member saw someone else's address")
	}
	get[api.Error](t, mux, carol, "/api/servers/s1/activity", 404)
	get[api.Error](t, mux, alice, "/api/activity", 403)
	if e := get[api.Error](t, mux, admin, "/api/activity?limit=0&cursor=x", 400); len(e.Fields) != 2 {
		t.Fatalf("fields = %v", e.Fields)
	}
}

func TestRecentShowsOnlyWhatTheActorMaySee(t *testing.T) {
	st := openStore(t)
	l := New(st)
	l.Record(context.Background(), alice, "on-s1", s1, nil)
	l.Record(context.Background(), admin, "on-s2", s2, nil)
	l.Record(context.Background(), carol, "carol-login", nil, nil)
	l.Close()
	for _, c := range []struct {
		actor core.Actor
		want  string
	}{
		{admin, "carol-login on-s2 on-s1"}, {alice, "on-s1"}, {bob, "on-s1"}, {carol, "carol-login"},
	} {
		list, err := l.Recent(context.Background(), c.actor, 10)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, a := range list {
			names = append(names, a.Event)
			if show := c.actor.Admin || a.ActorID == c.actor.UserID; (a.IP != "") != show {
				t.Errorf("%s sees ip %q of %s", c.actor.Name, a.IP, a.ActorName)
			}
		}
		if got := strings.Join(names, " "); got != c.want {
			t.Errorf("%s sees %q, want %q", c.actor.Name, got, c.want)
		}
	}
}

func TestSecretsAndOddValuesAreCleaned(t *testing.T) {
	st := openStore(t)
	l := New(st)
	in := map[string]any{
		"password": "hunter2", "variables": map[string]string{"RCON_PASSWORD": "hunter2", "MOTD": "hi"},
		"nested": map[string]any{"api_token": []string{"hunter2"}}, "changed_password": true,
		"error": errors.New("boom"), "odd": make(chan int), "long": strings.Repeat("é", 5000), "key_id": "k1",
		"paths": []string{strings.Repeat("p", 500_000)},
	}
	l.Record(context.Background(), core.Actor{}, "x", nil, in)
	l.Close()
	var raw string
	if err := st.R.QueryRow("SELECT data FROM activity WHERE actor_name = 'system'").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "hunter2") || len(raw) > 4000 {
		t.Fatalf("stored %s", raw)
	}
	for _, want := range []string{`"MOTD":"hi"`, `"changed_password":true`, `"error":"boom"`, `"key_id":"k1"`} {
		if !strings.Contains(raw, want) {
			t.Errorf("%s missing in %s", want, raw)
		}
	}
	if in["password"] != "hunter2" || len(in["paths"].([]string)[0]) != 500_000 {
		t.Error("the caller's map was changed")
	}
}

func TestPrune(t *testing.T) {
	st := openStore(t)
	now := time.Now()
	list := []api.Activity{
		{Event: "old", At: now.Add(-91 * 24 * time.Hour)}, {Event: "old", At: now.Add(-91 * 24 * time.Hour)},
		{Event: "new", At: now.Add(-89 * 24 * time.Hour)},
	}
	if err := st.InsertActivities(context.Background(), list); err != nil {
		t.Fatal(err)
	}
	New(st).Close() // prunes on start
	left, err := st.ListActivity(context.Background(), store.ActivityFilter{Limit: 10})
	if err != nil || len(left) != 1 || left[0].Event != "new" {
		t.Fatalf("left %v, %v", left, err)
	}
	if n, err := st.PruneActivity(context.Background(), now); err != nil || n != 1 {
		t.Fatalf("pruning everything removed %d, %v", n, err)
	}
}
