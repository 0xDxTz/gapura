package nodes

import (
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/tunnel"
)

type endless struct{}

func (endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a'
	}
	return len(p), nil
}

// A broken node must not be able to fill the panel's memory with one answer.
func TestAnswersAreLimited(t *testing.T) {
	sent := make(chan int64, 1)
	conn := tunnel.Local(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"unknown":["`)
		n, _ := io.CopyN(w, endless{}, 4*maxAnswer)
		sent <- n
	}))
	defer conn.Close()
	var res nodeapi.SyncResponse
	if err := newClient("n", conn).Do(t.Context(), "POST", "/v1/sync", nil, &res); err == nil {
		t.Error("an endless answer was accepted")
	}
	if n := <-sent; n > 2*maxAnswer {
		t.Errorf("%d bytes were read", n)
	}
}

// Such a message is saved, for example as the reason of a failed transfer.
func TestErrorsAreShort(t *testing.T) {
	conn := tunnel.Local(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		io.WriteString(w, `{"code":"conflict","message":"`+strings.Repeat("a", 60_000)+`"}`)
	}))
	defer conn.Close()
	if err := newClient("n", conn).Do(t.Context(), "GET", "/", nil, nil); err == nil || len(err.Error()) > 2*maxText {
		t.Errorf("an error of %d bytes", len(err.Error()))
	}
}

func TestReportsAreTidied(t *testing.T) {
	long := strings.Repeat("é", 100_000)
	many := make([]string, 5000)
	for i := range many {
		many[i] = long[:4000]
	}
	e := nodeapi.Event{
		Status: &nodeapi.ServerStatus{State: "on fire", InstallError: long, Busy: long, ClosedPort: 25565,
			Stats: &api.ServerStats{Players: &api.Players{Online: 7, Names: many}}},
		Stats:  &api.ServerStats{Players: &api.Players{Names: many}},
		Backup: &nodeapi.BackupResult{BackupID: long, Error: long, SizeBytes: -5, SHA256: "<b>"},
	}
	tidy(&e)
	names := e.Status.Stats.Players.Names
	if s := e.Status; s.State != "unknown" || s.ClosedPort != 0 || len(s.InstallError) > 3*maxText || len(s.Busy) > 3*maxWord || len(names) != maxList || len(names[0]) > 3*maxWord || s.Stats.Players.Online != 7 {
		t.Errorf("status %q, %d, %d, %d names", s.State, len(s.InstallError), len(s.Busy), len(names))
	}
	if len(e.Stats.Players.Names) != maxList {
		t.Errorf("%d names", len(e.Stats.Players.Names))
	}
	if b := e.Backup; len(b.BackupID) > 3*maxWord || len(b.Error) > 3*maxText || b.SizeBytes != 0 || b.SHA256 != "" {
		t.Errorf("backup %d %d %d %q", len(b.BackupID), len(b.Error), b.SizeBytes, b.SHA256)
	}
	info := nodeapi.Info{Info: api.NodeInfo{Version: long, Hostname: long, Warnings: many}}
	tidy(&info)
	if info := info.Info; len(info.Version) > 3*maxWord || len(info.Hostname) > 3*maxWord || len(info.Warnings) != maxList {
		t.Errorf("info %d %d %d", len(info.Version), len(info.Hostname), len(info.Warnings))
	}

	res := nodeapi.SyncResponse{Servers: []nodeapi.ServerStatus{{State: "x"}}, Unknown: many}
	tidy(&res)
	if res.Servers[0].State != "unknown" || len(res.Unknown) != len(many) {
		t.Errorf("sync %q, %d", res.Servers[0].State, len(res.Unknown))
	}

	sum := strings.Repeat("0f", 32)
	fine := nodeapi.Event{Status: &nodeapi.ServerStatus{State: "running"}, Backup: &nodeapi.BackupResult{BackupID: "b", OK: true, SizeBytes: 5, SHA256: sum}}
	tidy(&fine)
	if fine.Status.State != "running" || !reflect.DeepEqual(*fine.Backup, nodeapi.BackupResult{BackupID: "b", OK: true, SizeBytes: 5, SHA256: sum}) {
		t.Errorf("an honest report was changed: %+v %+v", fine.Status, fine.Backup)
	}
}
