package panel

import (
	"context"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

func TestStreamsPerUserAreLimited(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	other, _ := e.user("ayu", api.Quota{})
	for range 30 {
		e.admin.frames("/api/events")
	}
	e.admin.must(429, "GET", "/api/events", nil, nil)
	other.frames("/api/events") // each user has their own
	path := "/api/servers/" + d.ID + "/ws"
	var last *websocket.Conn
	for range 30 {
		last = e.admin.dial(path)
	}
	e.eventually("thirty consoles", func() bool {
		_, res, err := websocket.Dial(t.Context(), "ws"+e.srv.URL[4:]+path, &websocket.DialOptions{HTTPClient: &e.admin.http, HTTPHeader: e.admin.header})
		return err != nil && res != nil && res.StatusCode == 429
	})
	last.CloseNow()
	e.eventually("a free place", func() bool {
		ws, _, err := websocket.Dial(t.Context(), "ws"+e.srv.URL[4:]+path, &websocket.DialOptions{HTTPClient: &e.admin.http, HTTPHeader: e.admin.header})
		if err == nil {
			ws.CloseNow()
		}
		return err == nil
	})
}

func TestOldestSessionEnds(t *testing.T) {
	e := start(t, false)
	st, now := e.p.st, time.Now()
	var me api.User
	e.admin.must(200, "GET", "/api/account", nil, &me)
	for i := range 60 {
		at := now.Add(-time.Hour + time.Duration(i)*time.Second)
		if err := st.CreateSession(t.Context(), store.Session{ID: store.NewID(), TokenHash: store.NewID(), UserID: me.ID, CreatedAt: at, LastSeenAt: at, ExpiresAt: now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	list, err := st.ListSessions(t.Context(), me.ID, now)
	if err != nil || len(list) != 50 {
		t.Errorf("%d sessions, %v", len(list), err)
	}
	e.admin.must(200, "GET", "/api/account", nil, nil) // the one in use stays
	if err := st.DeleteExpired(t.Context(), now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if list, _ = st.ListSessions(t.Context(), me.ID, now); len(list) != 1 {
		t.Errorf("%d sessions after the others expired", len(list))
	}
}

func TestBackupsPerServerAreLimited(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	for range 100 {
		id := store.NewID()
		if err := e.p.st.CreateBackup(t.Context(), store.Backup{ServerID: d.ID, Backup: api.Backup{ID: id, Name: "x", CreatedBy: "x", CreatedAt: time.Now()}}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.p.st.FinishBackup(t.Context(), d.NodeID, id, "", 1, "", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	e.admin.must(409, "POST", "/api/servers/"+d.ID+"/backups", api.CreateBackupRequest{}, nil)
	if _, err := e.p.servers.CreateBackup(context.Background(), system, d.ID, "", "nightly", 3); err != nil {
		t.Errorf("a schedule that cleans up: %v", err)
	}
}

// A node that flips a state for ever must not fill the activity log.
func TestNodeCannotFloodTheActivityLog(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	for range 200 {
		e.node.set(d.ID, "crashed")
		e.node.set(d.ID, "running")
		e.node.set(d.ID, "sleeping")
		e.node.wake(d.ID, "dxtz")
	}
	e.node.set(d.ID, "offline")
	e.eventually("all events", func() bool { return e.state(d.ID) == "offline" })
	time.Sleep(100 * time.Millisecond)
	var page api.Page[api.Activity]
	e.admin.must(200, "GET", "/api/servers/"+d.ID+"/activity?limit=200", nil, &page)
	reports := 0
	for _, a := range page.Items {
		if a.Event == "server.crash" || a.Event == "server.sleep" || a.Event == "server.wake" {
			reports++
		}
	}
	if reports < 10 || reports > 21 {
		t.Errorf("%d reports were recorded", reports)
	}
}
