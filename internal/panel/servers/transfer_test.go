package servers

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

// Once the database says that a server is on the other node, nothing may
// delete it there, whatever error came after.
func TestAMovedServerIsNotUndone(t *testing.T) {
	ctx := t.Context()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	node := func(id string) store.Node {
		return store.Node{TokenHash: id, Node: api.Node{ID: id, Name: id, PublicHost: "h", PortStart: 1, PortEnd: 9, CreatedAt: time.Now()}}
	}
	if err := errors.Join(st.CreateUser(ctx, store.User{ID: "u", Username: "u", Email: "u@x", Role: "admin", CreatedAt: time.Now()}, true),
		st.CreateNode(ctx, node("old")), st.CreateNode(ctx, node("new"))); err != nil {
		t.Fatal(err)
	}
	srv, err := st.CreateServer(ctx, store.Server{ID: "srv", Name: "s", OwnerID: "u", TemplateID: "t", TemplateJSON: []byte("{}"), CreatedAt: time.Now()},
		nil, store.Place{Admin: true, Overcommit: true, Candidates: []store.Candidate{{NodeID: "old"}}})
	if err := errors.Join(err, st.StartTransfer(ctx, "srv", "new", nil), st.FinishTransfer(ctx, "srv")); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("it went on undoing: %v", r)
		}
	}()
	(&Service{ctx: ctx, Options: Options{Store: st}}).undo(&move{srv: srv, to: node("new")})
	if list, err := st.PendingDeletions(ctx, "new"); err != nil || len(list) != 0 {
		t.Errorf("to be deleted on the new node: %v %v", list, err)
	}
}
