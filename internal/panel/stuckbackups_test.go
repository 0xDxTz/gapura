package panel

import (
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
)

func TestRunningBackupsCanBeDeleted(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	path := "/api/servers/" + d.ID + "/backups"
	e.node.slowBackups.Store(true)
	var b, next api.Backup
	e.admin.must(201, "POST", path, api.CreateBackupRequest{Name: "stuck"}, &b)
	e.admin.must(409, "POST", path, api.CreateBackupRequest{}, nil)
	e.admin.must(204, "DELETE", path+"/"+b.ID, nil, nil)
	if _, told := e.node.dropped.Load(b.ID); !told {
		t.Error("the node was not told to stop")
	}
	e.admin.must(201, "POST", path, api.CreateBackupRequest{}, &next)

	// It was almost done and still arrives: nobody wants it any more.
	e.node.dropped.Clear()
	e.node.emit(nodeapi.Event{Type: "backup", ServerID: d.ID, Backup: &nodeapi.BackupResult{BackupID: b.ID, OK: true, SizeBytes: 3, SHA256: "abc"}})
	e.eventually("the late one is removed", func() bool { _, told := e.node.dropped.Load(b.ID); return told })
	var list []api.Backup
	e.admin.must(200, "GET", path, nil, &list)
	if len(list) != 1 || list[0].ID != next.ID {
		t.Errorf("%+v", list)
	}
}

func TestBackupsOfALostNodeFail(t *testing.T) {
	e := start(t, false)
	var j api.NodeJoin
	e.admin.must(201, "POST", "/api/nodes", api.CreateNodeRequest{Name: "vps", PublicHost: "play.example.com"}, &j)
	stop := e.connect(j)
	d := e.server(e.admin, "s")
	path := "/api/servers/" + d.ID + "/backups"
	e.node.slowBackups.Store(true)
	var b api.Backup
	e.admin.must(201, "POST", path, api.CreateBackupRequest{}, &b)
	state := func() api.Backup {
		var list []api.Backup
		e.admin.must(200, "GET", path, nil, &list)
		return list[0]
	}
	soon := time.Now().Add(time.Minute)
	e.p.servers.LoseBackups(t.Context(), soon) // connected, however long it takes
	stop()
	e.eventually("offline", func() bool { return !e.online(j.Node.ID) })
	e.p.servers.LoseBackups(t.Context(), time.Now().Add(-time.Hour)) // away for a moment only
	if got := state(); got.State != "running" {
		t.Fatalf("given up too early: %+v", got)
	}
	e.p.servers.LoseBackups(t.Context(), soon)
	if got := state(); got.State != "failed" || !strings.Contains(got.Error, "offline for more than an hour") {
		t.Errorf("%+v", got)
	}
	// Without its node too.
	if _, err := e.p.st.W.Exec("UPDATE backups SET state = 'running'"); err != nil {
		t.Fatal(err)
	}
	e.admin.must(204, "DELETE", path+"/"+b.ID, nil, nil)
}
