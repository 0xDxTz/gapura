package node

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/node/shim"
	"github.com/0xDxTz/game-panel/internal/node/volume"
)

// historyLines is how much of the past a new console viewer gets.
const historyLines = 1000

func (s *server) logFile() string { return filepath.Join(s.runDir(), shim.LogFile) }

func (s *server) lastRun() int64 {
	if t := shim.Tail(s.logFile(), shim.Cursor{}, 1); len(t) == 1 {
		return t[0].Run
	}
	return 0
}

// note writes a line to the console on behalf of the node. The history has
// one writer at a time: the shim while there is one, us otherwise. Called with
// s.mu held.
func (s *server) note(text string) {
	if s.up != nil {
		s.n.spawn(func() {
			ctx, cancel := context.WithTimeout(s.n.ctx, 5*time.Second)
			defer cancel()
			shim.Do(ctx, s.runDir(), shim.Request{Op: "say", Text: text})
		})
		return
	}
	run := s.lastRun()
	if op := s.saved.Op; op != nil {
		run = op.Run
	}
	log, err := shim.OpenLog(s.logFile(), run)
	if err == nil {
		err = log.Append([]api.ConsoleLine{{Stream: "sys", Text: text, At: time.Now().UTC().Truncate(time.Millisecond)}})
		log.Close()
	}
	if err != nil {
		s.n.log.Warn("writing the console", "server", s.id, "err", err)
	}
	s.wake()
}

func (s *server) say(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.note(text)
}

// console sends the recent history and then everything that happens until ctx
// ends or send fails. It holds no lines itself: they come from the shim, or
// from the log while there is none, and the cursor makes the two fit together.
func (s *server) console(ctx context.Context, send func(api.Frame) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	locked := func(f api.Frame) error {
		mu.Lock()
		defer mu.Unlock()
		return send(f)
	}

	st := s.status()
	history := shim.Tail(s.logFile(), shim.Cursor{}, historyLines)
	var cursor shim.Cursor
	if n := len(history); n > 0 {
		cursor = shim.CursorOf(history[n-1])
	}
	if err := locked(api.Frame{Type: "hello", State: st.State, Stats: st.Stats, Lines: history}); err != nil {
		return err
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
		s.watchState(ctx, st.State, func(state string) error {
			return locked(api.Frame{Type: "state", State: state})
		})
	}()
	defer func() { cancel(); <-done }()

	lines := func(kind string, l []api.ConsoleLine) error {
		if len(l) == 0 {
			return nil
		}
		cursor = shim.CursorOf(l[len(l)-1])
		return locked(api.Frame{Type: kind, Lines: l})
	}
	for {
		s.mu.Lock()
		up, changed, state, gone := s.up, s.changed, s.saved.State, s.retired && s.saved.Op == nil
		s.mu.Unlock()
		if gone {
			return volume.ErrNotFound
		}
		kind := "line"
		if state == installing {
			kind = "install"
		}
		if up != nil {
			err := shim.Watch(ctx, s.runDir(), shim.Request{Lines: true, After: cursor}, func(ev shim.Event) error {
				return lines(kind, ev.Lines)
			})
			if err != nil && !errors.Is(err, shim.ErrGone) {
				return err
			}
			// The end of the shim reaches the server in a moment.
			select {
			case <-changed:
			case <-time.After(200 * time.Millisecond):
			case <-ctx.Done():
				return ctx.Err()
			}
			continue
		}
		if err := lines(kind, shim.Tail(s.logFile(), cursor, historyLines)); err != nil {
			return err
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *server) watchState(ctx context.Context, last string, send func(string) error) {
	for {
		s.mu.Lock()
		state, changed := s.saved.State, s.changed
		s.mu.Unlock()
		if state != last {
			if send(state) != nil {
				return
			}
			last = state
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return
		}
	}
}
