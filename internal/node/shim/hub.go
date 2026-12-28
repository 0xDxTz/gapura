package shim

import (
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

const (
	ringLines = 2000
	ringBytes = 512 << 10
	batchSize = 200
	// A game stuck in a loop can print a million lines a second. Beyond this
	// many per second and stream, lines are counted instead of kept.
	maxLinesPerSecond = 5000
)

// hub holds the console and status of the game. Watchers read from it at
// their own pace, each with a cursor: a slow one skips lines, and never makes
// the game or another watcher wait.
type hub struct {
	mu     sync.Mutex
	log    *Log
	ring   []api.ConsoleLine // ring[seq%ringLines]
	first  int64             // oldest seq still in the ring
	next   int64             // seq of the next line
	bytes  int
	ready  atomic.Pointer[regexp.Regexp] // nil once matched
	status Status
	gen    int           // counts status changes
	wake   chan struct{} // closed on the next change; nil when nobody waits
}

func newHub(log *Log, ready *regexp.Regexp, st Status) *hub {
	h := &hub{
		log: log, status: st,
		ring: make([]api.ConsoleLine, ringLines), first: log.last.Seq + 1, next: log.last.Seq + 1,
	}
	h.ready.Store(ready)
	return h
}

func (h *hub) changed() {
	if h.wake != nil {
		close(h.wake)
		h.wake = nil
	}
}

func (h *hub) say(text string) { h.add("sys", text) }

func (h *hub) add(stream string, texts ...string) {
	if len(texts) == 0 {
		return
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	lines := make([]api.ConsoleLine, len(texts))
	for i, t := range texts {
		lines[i] = api.ConsoleLine{Stream: stream, Text: t, At: now}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.log.Append(lines) // numbers them; a full disk only costs history
	for _, l := range lines {
		slot := &h.ring[l.Seq%ringLines]
		if l.Seq-h.first >= ringLines {
			h.first++
		}
		h.bytes += len(l.Text) - len(slot.Text)
		*slot = l
		h.next = l.Seq + 1
		for h.bytes > ringBytes && h.first < l.Seq {
			old := &h.ring[h.first%ringLines]
			h.bytes -= len(old.Text)
			*old = api.ConsoleLine{}
			h.first++
		}
	}
	h.changed()
}

// saysReady looks for the template's ready expression in program output.
func (h *hub) saysReady(text string) bool {
	re := h.ready.Load()
	return re != nil && re.MatchString(plain(text))
}

func (h *hub) markReady() {
	if h.ready.Swap(nil) != nil {
		h.update(func(s *Status) { s.Ready = true })
	}
}

func (h *hub) update(fn func(*Status)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn(&h.status)
	h.gen++
	h.changed()
}

func (h *hub) snapshot() Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.status
}

// watcher is one client's position.
type watcher struct {
	lines bool
	seq   int64 // next line to send
	gen   int
}

// poll returns what is new for w, or a channel to wait on when nothing is.
// The final status comes only after every line was handed out.
func (h *hub) poll(w *watcher) (Event, <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var ev Event
	w.seq = max(w.seq, h.first)
	if w.lines && w.seq < h.next {
		n := min(h.next-w.seq, batchSize)
		ev.Lines = make([]api.ConsoleLine, 0, n)
		for range n {
			ev.Lines = append(ev.Lines, h.ring[w.seq%ringLines])
			w.seq++
		}
	}
	drained := !w.lines || w.seq == h.next
	if w.gen != h.gen && (h.status.Exit == nil || drained) {
		st := h.status
		ev.Status, w.gen = &st, h.gen
	}
	if ev.Lines == nil && ev.Status == nil {
		if h.wake == nil {
			h.wake = make(chan struct{})
		}
		return ev, h.wake
	}
	return ev, nil
}
