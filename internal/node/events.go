package node

import (
	"sync"

	"github.com/0xDxTz/game-panel/internal/nodeapi"
)

const (
	eventQueue     = 512
	maxUndelivered = 200
)

// eventHub fans events out to the open /v1/events streams. A reader that
// falls behind is cut off; it reconnects and gets the full state again.
type eventHub struct {
	mu   sync.Mutex
	subs map[chan nodeapi.Event]struct{}
	// How a backup or restore ended is not part of the state sent on connect,
	// so what nobody received waits here for the panel to come back.
	undelivered []nodeapi.Event
}

func newEventHub() *eventHub { return &eventHub{subs: map[chan nodeapi.Event]struct{}{}} }

func (h *eventHub) emit(e nodeapi.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subs) == 0 && (e.Type == "backup" || e.Type == "restore") {
		h.undelivered = append(h.undelivered, e)
		if len(h.undelivered) > maxUndelivered {
			h.undelivered = h.undelivered[1:]
		}
	}
	for ch := range h.subs {
		select {
		case ch <- e:
		default:
			delete(h.subs, ch)
			close(ch)
		}
	}
}

// subscribe returns a stream that begins with what was missed.
func (h *eventHub) subscribe() (events <-chan nodeapi.Event, cancel func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan nodeapi.Event, eventQueue)
	for _, e := range h.undelivered {
		ch <- e
	}
	h.undelivered = nil
	h.subs[ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, ok := h.subs[ch]; ok {
			delete(h.subs, ch)
			close(ch)
		}
	}
}

func (h *eventHub) watched() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs) > 0
}
