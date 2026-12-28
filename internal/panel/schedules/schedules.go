// Package schedules runs power actions, commands and backups at cron times.
package schedules

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

// maxGap is the longest pause between two ticks that still counts as
// uninterrupted. After a longer one (suspended machine) the runs in between
// are missed, like those while the panel was down.
const maxGap = 2 * time.Minute

// Service keeps no schedule in memory: once a minute it reads the enabled ones
// and starts those that came due since the last look, so edits and deletes
// from anywhere take effect without any bookkeeping.
type Service struct {
	st      *store.Store
	servers core.Servers
	rec     core.Recorder
	second  time.Duration // unit of step delays; shorter in tests

	ctx  context.Context // ends when Run ends; runs live in it
	stop context.CancelFunc

	mu      sync.Mutex
	running map[string]bool // schedule ids
	stopped bool
	wg      sync.WaitGroup
}

func New(st *store.Store, s core.Servers, rec core.Recorder) *Service {
	ctx, stop := context.WithCancel(context.Background())
	return &Service{st: st, servers: s, rec: rec, second: time.Second, ctx: ctx, stop: stop, running: map[string]bool{}}
}

// Run starts schedules on time until ctx ends, then stops unfinished runs.
func (s *Service) Run(ctx context.Context) error {
	last := time.Now()
	for {
		now := time.Now()
		select {
		case <-ctx.Done():
			s.mu.Lock()
			s.stopped = true
			s.mu.Unlock()
			s.stop()
			s.wg.Wait()
			return nil
		case <-time.After(now.Truncate(time.Minute).Add(time.Minute).Sub(now)):
		}
		now = time.Now().Round(0) // wall clock: cron is about it, not about elapsed time
		if from, ok := window(last.Round(0), now); ok {
			s.tick(ctx, from, now)
			last = now
		}
	}
}

// window decides which stretch of time a tick has to look at. It is not ok
// when the clock was set back a little: that stretch was already handled.
func window(last, now time.Time) (from time.Time, ok bool) {
	switch gap := now.Sub(last); {
	case gap > maxGap || gap < -maxGap:
		return now.Add(-time.Minute), true
	case gap <= 0:
		return last, false
	}
	return last, true
}

// tick starts every schedule due in (from, to].
func (s *Service) tick(ctx context.Context, from, to time.Time) {
	list, err := s.st.EnabledSchedules(ctx)
	if err != nil {
		slog.Error("schedules not loaded", "err", err)
		return
	}
	for _, c := range list {
		t, err := parseTiming(c.Cron, c.Timezone)
		if err != nil {
			slog.Error("schedule cannot be timed", "schedule", c.ID, "server", c.ServerID, "err", err)
			continue
		}
		if at := t.next(from); at.IsZero() || at.After(to) {
			continue
		}
		if err := s.start(c, false); err != nil {
			slog.Warn("schedule not started", "schedule", c.Name, "server", c.ServerID, "err", err)
		}
	}
}

// start runs c in the background unless a run of it is still going on.
func (s *Service) start(c store.Schedule, manual bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return httpx.Conflict("The panel is shutting down.")
	}
	if s.running[c.ID] {
		return httpx.Conflict("%q is still running.", c.Name)
	}
	s.running[c.ID] = true
	s.wg.Go(func() {
		s.run(c, manual)
		s.mu.Lock()
		delete(s.running, c.ID)
		s.mu.Unlock()
	})
	return nil
}

var (
	errSkip = errors.New("skipped")
	errGone = errors.New("the schedule was deleted")
)

func (s *Service) run(c store.Schedule, manual bool) {
	started := time.Now()
	ref := core.ServerRef{ID: c.ServerID}
	err := s.steps(c, manual, &ref)
	if errors.Is(err, errGone) {
		return // nowhere left to write a result
	}
	result := "ok"
	if errors.Is(err, errSkip) {
		result = "skipped"
	} else if err != nil {
		result = "error: " + err.Error()
	}
	// Not s.ctx: a run cut short by a shutdown is worth recording as well.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.st.SetScheduleResult(ctx, c.ID, started, result); err != nil {
		slog.Error("schedule result not saved", "schedule", c.ID, "err", err)
	}
	if result != "skipped" {
		s.rec.Record(ctx, actorOf(c), "schedule.run", &ref, map[string]any{"schedule_id": c.ID, "name": c.Name, "result": result})
	}
}

func actorOf(c store.Schedule) core.Actor { return core.Actor{Name: "schedule: " + c.Name} }

// steps works through the steps as they were when the run began and stops at
// the first error. A delete, or a disable during an automatic run, ends it
// before the next step.
func (s *Service) steps(c store.Schedule, manual bool, ref *core.ServerRef) error {
	actor := actorOf(c)
	server, err := s.servers.Authorize(s.ctx, actor, c.ServerID, "")
	if err != nil {
		return explain(err)
	}
	*ref = server
	if c.OnlyOnline && server.State != "running" {
		return errSkip
	}
	for i, step := range c.Steps {
		if step.DelaySeconds > 0 {
			select {
			case <-s.ctx.Done():
			case <-time.After(time.Duration(step.DelaySeconds) * s.second):
			}
		}
		if s.ctx.Err() != nil {
			return fmt.Errorf("step %d: the panel was stopped", i+1)
		}
		switch now, err := s.st.GetSchedule(s.ctx, c.ServerID, c.ID); {
		case errors.Is(err, store.ErrNotFound):
			return errGone
		case err != nil:
			return fmt.Errorf("step %d: %w", i+1, explain(err))
		case !now.Enabled && !manual:
			return errSkip
		}
		if err := s.step(actor, c, step); err != nil {
			return fmt.Errorf("step %d: %w", i+1, explain(err))
		}
	}
	return nil
}

func (s *Service) step(a core.Actor, c store.Schedule, step api.ScheduleStep) error {
	switch step.Action {
	case "command":
		return s.servers.Command(s.ctx, a, c.ServerID, step.Payload)
	case "power":
		return s.servers.Power(s.ctx, a, c.ServerID, step.Payload)
	case "backup":
		keep, err := strconv.Atoi(step.Payload)
		if err != nil {
			return err
		}
		_, err = s.servers.CreateBackup(s.ctx, a, c.ServerID, c.Name, c.ID, keep)
		return err
	}
	return fmt.Errorf("unknown action %q", step.Action)
}

// explain keeps messages meant for people and hides the rest behind the log,
// because results are shown to everyone who may read the schedule.
func explain(err error) error {
	if e, ok := errors.AsType[*httpx.Error](err); ok {
		return errors.New(e.Body.Message)
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("the panel was stopped")
	}
	slog.Error("schedule step failed", "err", err)
	return errors.New("something went wrong on the panel, the log has details")
}
