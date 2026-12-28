package panel

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
	"github.com/0xDxTz/game-panel/internal/panel/storage/s3test"
	"github.com/0xDxTz/game-panel/internal/panel/store"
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

	ctx, st := t.Context(), e.p.st
	addon, err1 := st.SaveAddon(ctx, store.Addon{ServerID: victim.ID, Source: "modrinth", ProjectID: "p", Name: "P", File: "plugins/p.jar"})
	err2 := st.CreateDatabaseHost(ctx, store.DatabaseHost{DatabaseHost: api.DatabaseHost{ID: "host", Name: "db", Host: "127.0.0.1", Port: 1}})
	err3 := st.CreateDatabase(ctx, store.Database{ServerID: victim.ID, Database: api.Database{ID: "base", Name: "s_x_y", HostID: "host"}}, true)
	var sshKey api.SSHKey
	e.admin.must(201, "POST", "/api/account/ssh-keys", api.CreateSSHKeyRequest{Name: "k",
		PublicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"}, &sshKey)
	if err := errors.Join(err1, err2, err3); err != nil {
		t.Fatal(err)
	}

	for _, r := range []struct {
		method, path string
		body         any
	}{
		{"DELETE", own + "/databases/base", nil},
		{"POST", own + "/databases/base/password", nil},
		{"DELETE", "/api/account/ssh-keys/" + sshKey.ID, nil},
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
	if _, err := st.GetDatabase(ctx, victim.ID, "base"); err != nil {
		t.Error(err)
	}
	ownID := strings.TrimPrefix(own, "/api/servers/")
	if _, err := st.GetAddon(ctx, ownID, addon); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an add-on of another server: %v", err)
	}
	if err := st.DeleteAddon(ctx, ownID, addon); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleted an add-on of another server: %v", err)
	}
}

// A node can say that a backup is done. That it is in the bucket is for the
// bucket to say.
func TestNodesCannotInventBackupsInTheBucket(t *testing.T) {
	e := start(t, true)
	bucket := s3test.New()
	defer bucket.Close()
	d := e.server(e.admin, "s")
	e.admin.must(200, "PUT", "/api/backup-storage", api.SaveBackupStorageRequest{Endpoint: bucket.URL, Region: s3test.Region, Bucket: s3test.Bucket,
		PathStyle: true, AccessKey: s3test.Access, SecretKey: s3test.Secret}, nil)
	path := "/api/servers/" + d.ID + "/backups"
	var b api.Backup
	e.admin.must(201, "POST", path, api.CreateBackupRequest{Location: "s3"}, &b) // the fake node says "done" without a word about parts
	e.eventually("the backup failed", func() bool {
		got, err := e.p.st.GetBackup(t.Context(), d.ID, b.ID)
		return err == nil && got.State == "failed" && got.Error != ""
	})
	e.admin.must(409, "GET", path+"/"+b.ID+"/download", nil, nil)
	e.eventually("the bucket is clean", func() bool { return bucket.Uploads() == 0 && len(bucket.Keys()) == 0 })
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
		"POST /api/users/x/password-link", "GET /api/backup-storage", "PUT /api/backup-storage", "DELETE /api/backup-storage", "POST /api/backup-storage/test",
		"GET /api/database-hosts", "POST /api/database-hosts", "PATCH /api/database-hosts/x", "DELETE /api/database-hosts/x",
		"GET /api/imports", "POST /api/imports", "GET /api/imports/x", "DELETE /api/imports/x", "POST /api/imports/x/run",
	} {
		method, path, _ := strings.Cut(route, " ")
		ayu.must(403, method, path, nil, nil)
		e.client().must(401, method, path, nil, nil)
	}
	for _, path := range []string{"/api/account", "/api/overview", "/api/events", "/api/templates", "/api/templates/generic", "/api/placements", "/api/servers", "/api/account/ssh-keys", "/api/addon-icons/x"} {
		e.client().must(401, "GET", path, nil, nil)
	}
}
