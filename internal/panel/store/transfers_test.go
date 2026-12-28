package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/template"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func ports(srv Server) (out []int) {
	for _, p := range srv.Ports {
		out = append(out, p.Port)
	}
	return out
}

func TestTransfer(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	owner, a := seed(t, s, api.Quota{Servers: 10})
	b := Node{Node: api.Node{ID: NewID(), Name: "b", PublicHost: "b", PortStart: 30000, PortEnd: 30009, CreatedAt: time.Now()}}
	check(t, s.CreateNode(ctx, b))
	// Like Bedrock: the second port always follows the first.
	body, err := json.Marshal(template.Template{Ports: []template.Port{{Name: "game", Protocol: "udp", Default: 30000}, {Name: "query", Protocol: "udp", Offset: 1}, {Name: "web", Protocol: "tcp"}}})
	check(t, err)
	create := func(node Node, first int) Server {
		t.Helper()
		srv := newServer(owner, 100)
		srv.TemplateJSON = body
		srv, err := s.CreateServer(ctx, srv, []PortWish{{Name: "game", Protocol: "udp", Want: first}, {Name: "query", Protocol: "udp", Offset: 1}, {Name: "web", Protocol: "tcp"}},
			Place{Admin: true, Candidates: []Candidate{{NodeID: node.ID}}})
		check(t, err)
		return srv
	}
	moving, second := create(a, 30003), create(a, 30010)
	create(b, 30004) // takes 30004, which the first one needs for its query port, and 30005
	have := ports(moving)

	var bad *PortError
	if err := s.StartTransfer(ctx, moving.ID, b.ID, map[string]int{"game": 30004}); !errors.As(err, &bad) || bad.Name != "game" {
		t.Errorf("a port in use = %v", err)
	}
	if err := s.StartTransfer(ctx, moving.ID, b.ID, map[string]int{"query": 30008}); !errors.As(err, &bad) || bad.Name != "query" {
		t.Errorf("a follower elsewhere = %v", err)
	}
	check(t, s.StartTransfer(ctx, moving.ID, b.ID, nil))
	if err := s.StartTransfer(ctx, moving.ID, b.ID, nil); !errors.Is(err, ErrMoving) {
		t.Errorf("a second transfer = %v", err)
	}
	next, err := s.TransferPorts(ctx, moving)
	check(t, err)
	want := ports(Server{Ports: next})
	if want[1] != want[0]+1 || want[0] < 30000 || want[2] > 30009 || slices.Contains(want, 30004) || slices.Contains(want, 30005) {
		t.Errorf("reserved %v", want)
	}
	// Nobody else gets what is reserved.
	if _, err := s.CreateServer(ctx, newServer(owner, 100), []PortWish{{Name: "game", Want: want[0]}}, Place{Admin: true, Candidates: []Candidate{{NodeID: b.ID}}}); !errors.As(err, &bad) {
		t.Errorf("a reserved port was given away: %v", err)
	}
	if err := s.StartTransfer(ctx, second.ID, b.ID, map[string]int{"game": want[0]}); !errors.As(err, &bad) {
		t.Errorf("a reserved port was reserved again: %v", err)
	}
	if err := s.CreateBackup(ctx, Backup{ServerID: moving.ID, Backup: api.Backup{ID: "x", CreatedAt: time.Now()}}); !errors.Is(err, ErrLimit) {
		t.Errorf("a backup during a transfer = %v", err)
	}
	if _, err := s.UpdateServer(ctx, moving.ID, map[string]int{"web": 30015}, Place{Admin: true}, func(*Server) error { return nil }); !errors.Is(err, ErrMoving) {
		t.Errorf("other ports during a transfer = %v", err)
	}

	check(t, s.SetTransfer(ctx, moving.ID, "failed", "why"))
	if now, _ := s.GetServer(ctx, moving.ID, ""); now.Moving() || now.NodeID != a.ID || !slices.Equal(ports(now), have) {
		t.Errorf("after a failure: %+v", now)
	}
	if err := s.FinishTransfer(ctx, moving.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("finishing a failed transfer = %v", err)
	}

	check(t, s.StartTransfer(ctx, moving.ID, b.ID, map[string]int{"web": 30007}))
	check(t, s.FinishTransfer(ctx, moving.ID))
	now, err := s.GetServer(ctx, moving.ID, "")
	check(t, err)
	if got := ports(now); now.NodeID != b.ID || now.TransferState != "" || got[1] != got[0]+1 || got[2] != 30007 {
		t.Errorf("%+v", now)
	}
	if ids, _ := s.PendingDeletions(ctx, a.ID); !slices.Equal(ids, []string{moving.ID}) {
		t.Errorf("to delete on the old node: %v", ids)
	}

	// The panel stops during a transfer.
	check(t, s.StartTransfer(ctx, second.ID, b.ID, nil))
	list, err := s.StopTransfers(ctx, "stopped")
	if err != nil || len(list) != 1 || list[0] != (StoppedTransfer{second.ID, b.ID}) {
		t.Errorf("%v %v", list, err)
	}
	if ids, _ := s.PendingDeletions(ctx, b.ID); !slices.Equal(ids, []string{second.ID}) {
		t.Errorf("to delete on the new node: %v", ids)
	}
}

func TestObjectsFollowTheirBackups(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	owner, node := seed(t, s, api.Quota{Servers: 10})
	srv, err := s.CreateServer(ctx, newServer(owner, 100), []PortWish{{Name: "game"}}, Place{Candidates: []Candidate{{NodeID: node.ID}}})
	check(t, err)
	add := func(id, place, failure string) {
		t.Helper()
		b := Backup{ServerID: srv.ID, Backup: api.Backup{ID: id, Location: place, CreatedAt: time.Now()}}
		if place == "s3" {
			b.ObjectKey = "k/" + id
		}
		check(t, s.CreateBackup(ctx, b))
		check(t, s.SetUpload(ctx, id, "up-"+id))
		_, err := s.FinishBackup(ctx, node.ID, id, failure, 1, "", time.Now())
		check(t, err)
	}
	trash := func(want ...string) {
		t.Helper()
		list, err := s.ListTrash(ctx)
		check(t, err)
		got := []string{}
		for _, x := range list {
			got = append(got, x.Key+" "+x.UploadID)
			check(t, s.ForgetTrash(ctx, x.Key))
		}
		slices.Sort(got)
		if !slices.Equal(got, append([]string{}, want...)) {
			t.Errorf("trash %v, want %v", got, want)
		}
	}
	add("a", "s3", "")
	add("b", "s3", "it broke")
	add("c", "node", "")
	add("d", "s3", "")
	trash("k/b up-b")

	// The lock counts at the moment of deletion, however long ago a rotation
	// looked at the list.
	yes := true
	_, err = s.UpdateBackup(ctx, srv.ID, "a", api.UpdateBackupRequest{Locked: &yes})
	check(t, err)
	if err := s.DeleteBackup(ctx, "a", false); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting a locked backup = %v", err)
	}
	trash()
	c, err := s.GetBackup(ctx, srv.ID, "c")
	check(t, err)
	check(t, s.DeleteBackup(ctx, "c", false))
	check(t, s.PutBack(ctx, c))
	if again, err := s.GetBackup(ctx, srv.ID, "c"); err != nil || again.State != "ready" || !again.CreatedAt.Equal(c.CreatedAt) {
		t.Errorf("%+v %v", again, err)
	}
	check(t, s.DeleteBackup(ctx, "d", false))
	trash("k/d up-d")
	check(t, s.DeleteServer(ctx, srv.ID, false))
	trash("k/a up-a", "k/b up-b")
}
