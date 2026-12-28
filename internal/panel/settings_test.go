package panel

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
)

// paper creates a server whose template can sleep.
func (e *env) paper(c *client, name string) api.ServerDetail {
	e.Helper()
	req := generic(name)
	req.TemplateID, req.Limits.MemoryMB, req.Variables = "minecraft-paper", 1024, map[string]string{"EULA": "true"}
	var d api.ServerDetail
	c.must(201, "POST", "/api/servers", req, &d)
	e.eventually("installed", func() bool { return e.state(d.ID) == "offline" })
	return d
}

func TestSleepAndPublicStatusSettings(t *testing.T) {
	e := start(t, true)
	d, plain := e.paper(e.admin, "Survival"), e.server(e.admin, "Plain")
	if !d.SleepSupported || d.SleepMinutes != 0 || plain.SleepSupported || d.PublicStatus.URL != "" {
		t.Errorf("%+v", d)
	}
	path := "/api/servers/" + d.ID
	patch := func(status int, path string, sleep *int, public *api.PublicStatusSettings) (api.ServerDetail, api.Error) {
		t.Helper()
		var d api.ServerDetail
		err := e.admin.must(status, "PATCH", path, api.UpdateServerRequest{SleepMinutes: sleep, PublicStatus: public}, &d)
		return d, err
	}
	n := func(n int) *int { return &n }
	for _, bad := range []int{-1, 1, 4, 1441} {
		if _, err := patch(400, path, n(bad), nil); err.Fields["sleep_minutes"] == "" {
			t.Errorf("%d: %+v", bad, err)
		}
	}
	patch(400, "/api/servers/"+plain.ID, n(30), nil)
	if d, _ = patch(200, path, n(30), nil); d.SleepMinutes != 30 || e.node.spec(d.ID).SleepMinutes != 30 {
		t.Errorf("%d here, %d on the node", d.SleepMinutes, e.node.spec(d.ID).SleepMinutes)
	}

	for _, bad := range []string{"ab", "with space", "umläut", "a/b", "admin", "api", strings.Repeat("a", 41)} {
		if _, err := patch(400, path, nil, &api.PublicStatusSettings{Slug: bad}); err.Fields["public_status.slug"] == "" {
			t.Errorf("%q: %+v", bad, err)
		}
	}
	d, _ = patch(200, path, nil, &api.PublicStatusSettings{Slug: "Our-World", ShowPlayers: true, URL: "https://evil.example"})
	if p := d.PublicStatus; p.Slug != "our-world" || !p.ShowPlayers || p.URL != e.srv.URL+"/status/our-world" || d.SleepMinutes != 30 {
		t.Errorf("%+v", p)
	}
	if _, err := patch(409, "/api/servers/"+plain.ID, nil, &api.PublicStatusSettings{Slug: "our-world"}); err.Fields["public_status.slug"] == "" {
		t.Errorf("%+v", err)
	}
	patch(200, path, nil, &api.PublicStatusSettings{})
	patch(200, "/api/servers/"+plain.ID, nil, &api.PublicStatusSettings{Slug: "our-world"}) // free again

	// A sleeping server is up as far as starting, stopping and restoring go.
	e.node.set(d.ID, "sleeping")
	e.eventually("sleeping", func() bool { return e.state(d.ID) == "sleeping" })
	e.admin.must(202, "POST", path+"/power", api.PowerRequest{Action: "start"}, nil)
	e.node.set(d.ID, "sleeping")
	yes := true
	e.admin.must(200, "PATCH", path, api.UpdateServerRequest{Suspended: &yes}, nil)
	e.eventually("woken no more", func() bool { return e.state(d.ID) == "offline" })
}

func TestSleepAndWakeAreRecordedOnce(t *testing.T) {
	e := start(t, true)
	d := e.paper(e.admin, "Survival")
	path := "/api/servers/" + d.ID
	e.admin.must(200, "PATCH", path, map[string]any{"sleep_minutes": 15}, nil)
	e.node.set(d.ID, "running")
	for _, state := range []string{"stopping", "sleeping", "sleeping"} {
		e.node.set(d.ID, state)
	}
	e.node.wake(d.ID, "dxtz")
	for _, state := range []string{"running", "stopping", "sleeping"} {
		e.node.set(d.ID, state)
	}
	var got []string
	recorded := func(n int) func() bool {
		return func() bool {
			var page api.Page[api.Activity]
			e.admin.must(200, "GET", path+"/activity", nil, &page)
			got = nil
			for _, a := range slices.Backward(page.Items) {
				switch a.Event {
				case "server.sleep", "server.wake", "server.power":
					got = append(got, fmt.Sprint(a.Event, " ", a.Data))
				}
			}
			return len(got) >= n
		}
	}
	// The state alone would not do: it was "sleeping" once before.
	e.eventually("asleep again", recorded(3))
	e.admin.must(202, "POST", path+"/power", api.PowerRequest{Action: "start"}, nil)
	e.node.set(d.ID, "starting") // for a person, so it is server.power and nothing more
	e.node.set(d.ID, "running")

	want := `server.sleep map[minutes:15], server.wake map[player:dxtz], server.sleep map[minutes:15], server.power map[action:start]`
	e.eventually("the events", recorded(4))
	if s := strings.Join(got, ", "); s != want {
		t.Errorf("recorded %s", s)
	}
}

// The start of the game is what later changes to its add-ons are held against.
func TestStartedFollowsTheProcess(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	stats := func(up int64) {
		e.node.emit(nodeapi.Event{Type: "stats", ServerID: d.ID, Stats: &api.ServerStats{UptimeSeconds: up, At: time.Now()}})
	}
	ago := func() time.Duration { return time.Since(e.p.servers.Started(d.ID)).Round(time.Minute) }
	if !e.p.servers.Started(d.ID).IsZero() {
		t.Error("it does not run")
	}
	e.node.set(d.ID, "running") // the panel came later, or missed the start
	stats(3600)
	e.eventually("an hour", func() bool { return ago() == time.Hour })
	e.node.set(d.ID, "stopping")
	e.node.set(d.ID, "starting")
	e.eventually("a new start", func() bool { return ago() == 0 })
	e.node.set(d.ID, "offline")
	stats(3600)
	e.eventually("the end", func() bool { return e.state(d.ID) == "offline" && e.p.servers.Started(d.ID).IsZero() })
}

func TestTransferIsShown(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	node := d.NodeID
	path := "/api/servers/" + d.ID
	if _, err := e.p.st.W.Exec("INSERT INTO transfers (server_id, to_node_id, state, started_at) VALUES (?,?,'copying',1)", d.ID, node); err != nil {
		t.Fatal(err)
	}
	e.admin.must(200, "GET", path, nil, &d)
	if d.Busy != "transfer" || d.Transfer == nil || d.Transfer.State != "copying" || d.Transfer.ToNodeName != "Local" || d.Transfer.Percent != -1 {
		t.Errorf("busy %q, %+v", d.Busy, d.Transfer)
	}
	e.admin.must(409, "POST", path+"/power", api.PowerRequest{Action: "start"}, nil)
	if _, err := e.p.st.W.Exec("UPDATE transfers SET state = 'failed', error = 'disk full'"); err != nil {
		t.Fatal(err)
	}
	e.admin.must(200, "GET", path, nil, &d)
	if d.Busy != "" || d.Transfer == nil || d.Transfer.Error != "disk full" {
		t.Errorf("busy %q, %+v", d.Busy, d.Transfer)
	}
	e.admin.must(202, "POST", path+"/power", api.PowerRequest{Action: "start"}, nil)
}
