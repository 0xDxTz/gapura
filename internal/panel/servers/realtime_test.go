package servers

import (
	"context"
	"testing"

	"github.com/0xDxTz/game-panel/internal/api"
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
