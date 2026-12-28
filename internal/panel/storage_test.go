package panel

import (
	"testing"

	"github.com/0xDxTz/game-panel/internal/api"
)

// Owning a server is not enough to move it or to see where backups go.
func TestStorageAndTransfersAreForAdmins(t *testing.T) {
	e := start(t, true)
	user, _ := e.user("ayu", api.Quota{Servers: 1})
	stranger, _ := e.user("budi", api.Quota{Servers: 1})
	mine := "/api/servers/" + e.server(user, "Mine").ID
	for _, r := range [][2]string{{"GET", "/api/backup-storage"}, {"PUT", "/api/backup-storage"}, {"DELETE", "/api/backup-storage"},
		{"POST", "/api/backup-storage/test"}, {"POST", mine + "/transfer"}, {"DELETE", mine + "/transfer"}} {
		user.must(403, r[0], r[1], nil, nil)
	}
	stranger.must(404, "POST", mine+"/transfer", api.TransferRequest{}, nil)
	stranger.must(404, "DELETE", mine+"/transfer", nil, nil)

	var s api.BackupStorage
	if e.admin.must(200, "GET", "/api/backup-storage", nil, &s); s.Configured {
		t.Errorf("%+v", s)
	}
	err := e.admin.must(400, "PUT", "/api/backup-storage", api.SaveBackupStorageRequest{Endpoint: "ftp://x", Bucket: "?", Prefix: "../x"}, nil)
	for _, f := range []string{"endpoint", "bucket", "prefix", "access_key", "secret_key"} {
		if err.Fields[f] == "" {
			t.Errorf("nothing about %s: %+v", f, err)
		}
	}
	e.admin.must(404, "DELETE", mine+"/transfer", nil, nil)
	e.admin.must(400, "POST", mine+"/transfer", api.TransferRequest{NodeID: "nope"}, nil)
}
