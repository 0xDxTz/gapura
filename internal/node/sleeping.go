package node

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/0xDxTz/game-panel/internal/node/query"
	"github.com/0xDxTz/game-panel/internal/node/shim"
	"github.com/0xDxTz/game-panel/internal/node/sleep"
	"github.com/0xDxTz/game-panel/internal/node/volume"
)

// A sleeping server is a stopped one whose port is held by a sleep.Listener.
// The state "sleeping" in state.json is the whole truth; attend makes the
// listener follow it, so a node restart or a reboot needs nothing special.

const sleeping = "sleeping"

// canSleep is called with s.mu held, like everything else here unless noted.
func (s *server) canSleep() bool {
	return s.spec.SleepMinutes > 0 && !s.spec.Suspended && !s.retired && s.spec.Template.CanSleep() && len(s.spec.Ports) > 0
}

// queryPort is where the game tells who is on, and for games that can sleep
// also where players connect.
func (s *server) queryPort() int {
	for _, p := range s.spec.Ports {
		if q := s.spec.Template.Query; q != nil && p.Name == q.Port {
			return p.Port
		}
	}
	return s.spec.Ports[0].Port
}

// seen takes the result of a player query; nil is "unknown". Only a fresh
// answer of zero can put the server to sleep, and unknown is never empty.
func (s *server) seen(online *int) {
	m := &s.meter
	switch {
	case online == nil:
		if m.quiet >= 3 { // one lost answer is a lag spike, several could hide anything
			m.emptySince = time.Time{}
		}
		return
	case *online > 0:
		m.emptySince, m.visited = time.Time{}, true
		return
	case m.emptySince.IsZero():
		m.emptySince = time.Now()
	}
	op := s.saved.Op
	if !s.canSleep() || s.saved.State != running || op == nil || op.Asked != "" || op.Sleep ||
		time.Since(m.emptySince) < time.Duration(min(s.spec.SleepMinutes, 1<<20))*s.n.sleepMinute {
		return
	}
	s.saved.Doubt = ""
	if !m.visited {
		s.saved.Doubt = op.WokenBy
	}
	op.Sleep = true
	s.note(fmt.Sprintf("Nobody was on for %s. The server goes to sleep and wakes when somebody joins.", minutes(s.spec.SleepMinutes)))
	port := s.queryPort()
	s.n.spawn(func() { // remember how it looks in the server list, then stop it
		st, err := query.JavaStatus(s.n.ctx, port)
		if err == nil {
			err = writeJSONFile(s.file("sleep.json"), st)
		}
		if err != nil {
			s.n.log.Warn("the look of a server that falls asleep is not known", "server", s.id, "err", err)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.saved.Op == op && op.Asked == "" {
			s.halt("stop")
		}
	})
}

func minutes(n int) string {
	if n == 1 {
		return "a minute"
	}
	return fmt.Sprintf("%d minutes", n)
}

// fallAsleep ends a run that was stopped for sleeping. It reports whether the
// server is asleep now; settings may have changed while it was stopping.
func (s *server) fallAsleep() bool {
	if !s.canSleep() {
		return false
	}
	s.saved.State, s.saved.Wanted = sleeping, true
	return true
}

// rise ends the sleep without starting the server.
func (s *server) rise(text string) {
	s.saved.State, s.saved.Wanted = offline, false
	s.note(text)
	s.save()
	s.publish()
}

// attend opens, replaces or closes the listener so that it fits the state.
func (s *server) attend() {
	if s.saved.State != sleeping || s.retired || s.n.ctx.Err() != nil {
		if s.sleeper != nil {
			s.sleeper.Close()
			s.sleeper = nil
		}
		return
	}
	conf := sleep.Config{Port: s.queryPort(), Name: s.spec.Name, Takes: time.Duration(s.saved.StartSeconds) * time.Second, Doubt: s.saved.Doubt}
	if err := readJSON(s.file("sleep.json"), &conf.Status); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.n.log.Warn("reading how a sleeping server looks", "server", s.id, "err", err)
	}
	forced, fill := s.nextProperties()
	s.guests.set(volume.Volume{Dir: s.volumeDir(), Chown: s.saved.UID != 0, UID: s.saved.UID, GID: s.saved.UID}, forced, fill)
	if s.sleeper != nil && s.sleeper.Config() != conf {
		s.sleeper.Close()
		s.sleeper = nil
	}
	if s.sleeper == nil {
		// The callbacks come from goroutines Close does not wait for, so they
		// may be late: the listener tells whether they still mean anything.
		var l *sleep.Listener
		ours := func(fn func()) {
			s.n.spawn(func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.sleeper == l {
					fn()
				}
			})
		}
		l = sleep.Listen(s.n.ctx, conf, s.guests.mayWake,
			func(v sleep.Visitor) { ours(func() { s.wakeFor(v) }) },
			func(err error) {
				ours(func() {
					s.note(fmt.Sprintf("Players cannot wake the server: something else uses port %d.", conf.Port))
					s.n.log.Warn("cannot listen for a sleeping server", "server", s.id, "err", err)
				})
			})
		s.sleeper = l
	}
	s.sleeper.SetBusy(s.lock != "")
}

func (s *server) wakeFor(v sleep.Visitor) {
	s.note(fmt.Sprintf("%s wants to join and woke the server (from %s).", v.Name, v.Addr))
	s.saved.Crashes = 0
	if err := s.startAs(operation{WokenBy: v.Addr.String(), Visitor: v.Name}); err != nil {
		s.note("Not started: " + err.Error())
		s.sleeper.Close() // it has done its one job
		s.sleeper = nil
		s.attend()
	}
}

// startupTook remembers how long players have to wait after a wake.
func (s *server) startupTook(op *operation) {
	if op.Kind == shim.KindRun {
		s.saved.StartSeconds = int(time.Since(time.UnixMilli(op.Run)).Seconds() + 1)
	}
}
