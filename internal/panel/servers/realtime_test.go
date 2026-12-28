package servers

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/auth"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

// A browser that stops reading must cost neither memory nor anyone else's updates.
func TestSlowSubscriberIsCutOff(t *testing.T) {
	var h hub
	h.init()
	add := func(queue int, visible ...string) (*sub, context.Context) {
		ctx, cancel := context.WithCancel(t.Context())
		s := &sub{ch: make(chan api.Frame, queue), cancel: cancel, visible: map[string][]string{}}
		for _, id := range visible {
			s.visible[id] = []string{}
		}
		h.add(s)
		return s, ctx
	}
	_, slow := add(2, "a")
	fast, fine := add(10, "a")
	other, _ := add(10, "b")
	for range 5 {
		h.server(api.Frame{Type: "stats", ServerID: "a"})
	}
	if slow.Err() == nil || len(h.subs) != 2 {
		t.Error("the slow one is still connected")
	}
	if fine.Err() != nil || len(fast.ch) != 5 || len(other.ch) != 0 {
		t.Errorf("fast got %d of 5, other got %d", len(fast.ch), len(other.ch))
	}
}

type answers func() (core.Actor, error)

func (f answers) Revalidate(context.Context, auth.Principal) (core.Actor, error) { return f() }

// Two checks of one connection can overlap. The one that started first knows
// less, so it must not have the last word.
func TestAnOlderCheckDoesNotRestoreAccess(t *testing.T) {
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	asked, answer := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	s := &Service{ctx: t.Context(), Options: Options{Store: st, Auth: answers(func() (core.Actor, error) {
		if calls.Add(1) == 1 {
			close(asked)
			<-answer
			return core.Actor{UserID: "u", Admin: true}, nil // as it was before the change
		}
		return core.Actor{UserID: "u"}, nil
	})}}
	s.hub.init()
	x := &sub{ch: make(chan api.Frame, 1)}
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- s.recheck(x) }()
	<-asked
	go func() { second <- s.recheck(x) }()
	select {
	case err := <-second:
		second <- err
	case <-time.After(100 * time.Millisecond): // it waits for the first
	}
	close(answer)
	if err := errors.Join(<-first, <-second); err != nil {
		t.Fatal(err)
	}
	if x.admin {
		t.Error("the connection still counts as an admin's")
	}
}
