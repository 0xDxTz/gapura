package schedules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

// fakeServers knows one server, "s1", and which permissions each user has.
type fakeServers struct {
	core.Servers
	perms map[string][]string

	mu    sync.Mutex
	state string
	calls []string
	fail  map[string]error // by call
	block chan struct{}    // when set, "wait" commands hang on it
}

func (f *fakeServers) Authorize(_ context.Context, a core.Actor, id, perm string) (core.ServerRef, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	perms, member := f.perms[a.UserID]
	if id != "s1" || (!a.System() && !member) {
		return core.ServerRef{}, httpx.NotFound("Server")
	}
	if !a.System() && perm != "" && !slices.Contains(perms, perm) {
		return core.ServerRef{}, httpx.Forbidden("You need %s.", perm)
	}
	return core.ServerRef{ID: "s1", Name: "Survival", State: f.state}, nil
}

func (f *fakeServers) call(ctx context.Context, a core.Actor, what string) error {
	f.mu.Lock()
	f.calls = append(f.calls, a.Name+" "+what)
	err, block := f.fail[what], f.block
	f.mu.Unlock()
	if what == "command wait" {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return err
}

func (f *fakeServers) Command(ctx context.Context, a core.Actor, _, c string) error {
	return f.call(ctx, a, "command "+c)
}

func (f *fakeServers) Power(ctx context.Context, a core.Actor, _, p string) error {
	return f.call(ctx, a, "power "+p)
}

func (f *fakeServers) CreateBackup(ctx context.Context, a core.Actor, _, name, scheduleID string, keep int) (api.Backup, error) {
	return api.Backup{}, f.call(ctx, a, fmt.Sprintf("backup %s keep %d scheduled %t", name, keep, scheduleID != ""))
}

func (f *fakeServers) log() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.calls, "; ")
}

type recorder struct {
	mu     sync.Mutex
	events []string
}

func (r *recorder) Record(_ context.Context, a core.Actor, event string, s *core.ServerRef, data map[string]any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, fmt.Sprintf("%s %s %s %v", a.Name, event, s.Name, data["result"]))
}

type fixture struct {
	*Service
	t       *testing.T
	servers *fakeServers
	rec     *recorder
	mux     *http.ServeMux
}

func setup(t *testing.T) fixture {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for _, q := range []string{
		"INSERT INTO users (id, username, email, password_hash, role, created_at) VALUES ('u','u','u','','user',0)",
		"INSERT INTO nodes (id, name, token_hash, public_host, port_start, port_end, created_at) VALUES ('n','n','','',1,2,0)",
		"INSERT INTO servers (id, emblem, name, owner_id, node_id, template_id, template, memory_mb, cpu_percent, disk_mb, created_at) VALUES ('s1','emblem01','Survival','u','n','t','{}',1,1,1,0)",
	} {
		if _, err := st.W.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	servers := &fakeServers{state: "running", fail: map[string]error{}, block: make(chan struct{}), perms: map[string][]string{
		"owner":   {"console.write", "power", "backups.write", "schedules.read", "schedules.write"},
		"planner": {"console.write", "schedules.read", "schedules.write"},
		"viewer":  {"schedules.read"},
	}}
	rec := &recorder{}
	f := fixture{New(st, servers, rec), t, servers, rec, http.NewServeMux()}
	f.second = 20 * time.Millisecond
	f.Routes(f.mux)
	return f
}

func (f fixture) call(user, method, path string, body any, want int, out any) {
	f.t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, "/api/servers/s1/schedules"+path, bytes.NewReader(b))
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, req.WithContext(core.WithActor(req.Context(), core.Actor{UserID: user, Name: user})))
	if w.Code != want {
		f.t.Fatalf("%s %s %s = %d %s, want %d", user, method, path, w.Code, w.Body, want)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			f.t.Fatal(err)
		}
	}
}

func request(steps ...api.ScheduleStep) api.SaveScheduleRequest {
	return api.SaveScheduleRequest{Name: "Nightly", Cron: "0 4 * * *", Timezone: "Asia/Jakarta", Enabled: true, Steps: steps}
}

func command(c string, delay int) api.ScheduleStep {
	return api.ScheduleStep{Action: "command", Payload: c, DelaySeconds: delay}
}

func (f fixture) create(r api.SaveScheduleRequest) api.Schedule {
	f.t.Helper()
	var c api.Schedule
	f.call("owner", "POST", "", r, 201, &c)
	return c
}

// due ticks over the moment the schedule fires.
func (f fixture) due() {
	at := time.Date(2026, 6, 1, 21, 0, 0, 0, time.UTC) // 04:00 in Jakarta
	f.tick(context.Background(), at.Add(-time.Minute), at)
}

func (f fixture) result(id string) string {
	f.t.Helper()
	f.wg.Wait()
	c, err := f.st.GetSchedule(context.Background(), "s1", id)
	if err != nil {
		f.t.Fatal(err)
	}
	if (c.LastRunAt == nil) != (c.LastResult == "") {
		f.t.Fatalf("last run %v with result %q", c.LastRunAt, c.LastResult)
	}
	return c.LastResult
}

func (f fixture) waitCall(want string) {
	f.t.Helper()
	for range 500 {
		if strings.Contains(f.servers.log(), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.t.Fatalf("no call %q in %q", want, f.servers.log())
}

func TestStepsRunInOrderWithDelays(t *testing.T) {
	f := setup(t)
	c := f.create(request(command("say bye", 0), api.ScheduleStep{Action: "backup", Payload: "3", DelaySeconds: 5}, api.ScheduleStep{Action: "power", Payload: "restart"}))
	start := time.Now()
	f.due()
	if r := f.result(c.ID); r != "ok" {
		t.Fatalf("result %q", r)
	}
	if d := time.Since(start); d < 5*f.second {
		t.Fatalf("the delay was not kept: %v", d)
	}
	want := "schedule: Nightly command say bye; schedule: Nightly backup Nightly keep 3 scheduled true; schedule: Nightly power restart"
	if got := f.servers.log(); got != want {
		t.Fatalf("calls %q", got)
	}
	if got := strings.Join(f.rec.events, "; "); got != "owner schedule.create Survival <nil>; schedule: Nightly schedule.run Survival ok" {
		t.Fatalf("events %q", got)
	}
}

func TestStopsAtFirstError(t *testing.T) {
	f := setup(t)
	c := f.create(request(command("a", 0), command("b", 0)))
	f.servers.fail["command a"] = httpx.Conflict("The server is offline.")
	f.due()
	if r := f.result(c.ID); r != "error: step 1: The server is offline." {
		t.Fatalf("result %q", r)
	}
	f.servers.fail["command a"] = errors.New("dial tcp 10.0.0.7: secret detail")
	f.due()
	if r := f.result(c.ID); strings.Contains(r, "secret") || !strings.HasPrefix(r, "error: step 1: ") {
		t.Fatalf("result %q", r)
	}
	if strings.Contains(f.servers.log(), "command b") {
		t.Fatal("went on after an error")
	}
}

func TestOnlyDueEnabledAndOnlineSchedulesRun(t *testing.T) {
	f := setup(t)
	r := request(command("a", 0))
	r.OnlyOnline = true
	c := f.create(r)
	r.Enabled = false
	off := f.create(r)
	if c.NextRunAt == nil || c.NextRunAt.UTC().Hour() != 21 || off.NextRunAt != nil {
		t.Fatalf("next runs %v, %v", c.NextRunAt, off.NextRunAt)
	}
	at := time.Date(2026, 6, 1, 21, 0, 0, 0, time.UTC)
	f.tick(context.Background(), at, at.Add(time.Minute)) // already handled by the tick before
	if r := f.result(c.ID); r != "" {
		t.Fatalf("ran when not due: %q", r)
	}
	f.servers.state = "offline"
	f.due()
	if r := f.result(c.ID); r != "skipped" || f.servers.log() != "" {
		t.Fatalf("offline: %q, calls %q", r, f.servers.log())
	}
	f.servers.state = "running"
	f.due()
	if r := f.result(c.ID); r != "ok" {
		t.Fatalf("online: %q", r)
	}
	if r := f.result(off.ID); r != "" {
		t.Fatalf("disabled one ran: %q", r)
	}
	f.call("owner", "POST", "/"+off.ID+"/run", nil, 202, nil) // by hand it does
	if r := f.result(off.ID); r != "ok" {
		t.Fatalf("by hand: %q", r)
	}
}

func TestNoOverlap(t *testing.T) {
	f := setup(t)
	c := f.create(request(command("wait", 0)))
	f.due()
	f.waitCall("wait")
	f.due()
	f.call("owner", "POST", "/"+c.ID+"/run", nil, 409, nil)
	close(f.servers.block)
	if r := f.result(c.ID); r != "ok" || strings.Count(f.servers.log(), "wait") != 1 {
		t.Fatalf("result %q, calls %q", r, f.servers.log())
	}
	f.due()
	f.wg.Wait()
	if n := strings.Count(f.servers.log(), "wait"); n != 2 {
		t.Fatalf("%d runs, want a second after the first ended", n)
	}
}

func TestEditAndDeleteDuringARun(t *testing.T) {
	f := setup(t)
	r := request(command("wait", 0), command("old", 0))
	c := f.create(r)

	f.due()
	f.waitCall("wait")
	r.Steps = []api.ScheduleStep{command("new", 0)}
	f.call("owner", "PUT", "/"+c.ID, r, 200, nil)
	f.servers.block <- struct{}{}
	if got := f.result(c.ID); got != "ok" || !strings.HasSuffix(f.servers.log(), "command old") {
		t.Fatalf("an edit changed a run in progress: %q, %q", got, f.servers.log())
	}

	r.Steps = []api.ScheduleStep{command("wait", 0), command("after disable", 0)}
	f.call("owner", "PUT", "/"+c.ID, r, 200, nil)
	f.due()
	f.waitCall("old; schedule: Nightly command wait")
	r.Enabled = false
	f.call("owner", "PUT", "/"+c.ID, r, 200, nil)
	f.servers.block <- struct{}{}
	if got := f.result(c.ID); got != "skipped" {
		t.Fatalf("after disable: %q", got)
	}

	f.call("owner", "POST", "/"+c.ID+"/run", nil, 202, nil)
	for strings.Count(f.servers.log(), "wait") < 3 {
		time.Sleep(time.Millisecond)
	}
	f.call("owner", "DELETE", "/"+c.ID, nil, 204, nil)
	f.servers.block <- struct{}{}
	f.wg.Wait()
	if strings.Contains(f.servers.log(), "after disable") {
		t.Fatal("went on after disable or delete")
	}
}

func TestRunStopsWithItsContext(t *testing.T) {
	f := setup(t)
	c := f.create(request(command("a", 900), command("b", 0)))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- f.Run(ctx) }()
	f.call("owner", "POST", "/"+c.ID+"/run", nil, 202, nil)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	if r := f.result(c.ID); r != "error: step 1: the panel was stopped" {
		t.Fatalf("result %q", r)
	}
	f.call("owner", "POST", "/"+c.ID+"/run", nil, 409, nil)
}

func TestPermissions(t *testing.T) {
	f := setup(t)
	power := request(api.ScheduleStep{Action: "power", Payload: "stop"})
	c := f.create(power)
	var e api.Error
	f.call("planner", "POST", "", power, 403, &e)
	if !strings.Contains(e.Message, `"power"`) {
		t.Fatalf("message %q", e.Message)
	}
	f.call("planner", "PUT", "/"+c.ID, power, 403, nil)
	f.call("planner", "POST", "/"+c.ID+"/run", nil, 403, nil)
	f.call("planner", "POST", "", request(command("hi", 0)), 201, nil)
	f.call("viewer", "POST", "", request(command("hi", 0)), 403, nil)
	f.call("viewer", "DELETE", "/"+c.ID, nil, 403, nil)
	var list []api.Schedule
	f.call("viewer", "GET", "", nil, 200, &list)
	if len(list) != 2 {
		t.Fatalf("%d schedules", len(list))
	}
	f.call("stranger", "GET", "", nil, 404, nil)
}

func TestValidation(t *testing.T) {
	f := setup(t)
	bad := api.SaveScheduleRequest{Cron: "0 0 30 2 *", Timezone: "Nowhere", Steps: []api.ScheduleStep{
		command("two\nlines", 0), command("ok", 901), {Action: "power", Payload: "explode"}, {Action: "backup", Payload: "-1"}, {Action: "rm"}, {Action: "backup"},
	}}
	var e api.Error
	f.call("owner", "POST", "", bad, 400, &e)
	want := []string{"cron", "name", "steps.0.payload", "steps.1.delay_seconds", "steps.2.payload", "steps.3.payload", "steps.4.action", "timezone"}
	got := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		got = append(got, k)
	}
	if slices.Sort(got); !slices.Equal(got, want) {
		t.Fatalf("fields %v", e.Fields)
	}
	f.call("owner", "POST", "", request(), 400, nil)
	long := request(command("a", 0))
	long.Cron = "0" + strings.Repeat(",0", 200) + " * * * *"
	f.call("owner", "POST", "", long, 400, nil)
	f.call("owner", "PUT", "/nope", request(command("a", 0)), 404, nil)
	for range maxPerServer {
		f.create(request(command("a", 0)))
	}
	f.call("owner", "POST", "", request(command("a", 0)), 409, nil)
}
