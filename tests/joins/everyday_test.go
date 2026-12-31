package joins

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// player is somebody who is in a game.
type player interface {
	Say(message string) error
	Hear(ctx context.Context, message string) error
	Err() error // nil as long as they are in
	Close() error
}

// game is what the everyday situations need to know about a template.
type game struct {
	template  string
	memory    int
	port      int // the first of twenty; each test has its own, because a used one can stay blocked
	variables map[string]string
	list      string // what the command "list" answers, if there is one
	portName  string // "game" when empty
	uncounted bool   // the server does not tell how many are on
	installed func(t testing.TB, s *server)
	join      func(t testing.TB, s *server, address, name string) (player, error)
}

// step is a part that others do not depend on: they go on when it fails.
func (p *panel) step(name string, f func(t testing.TB)) { p.expect(nil, name, f) }

// flaw is a bug that is known and not fixed yet.
type flaw struct {
	what string
	is   func(message string) bool // whether a failure comes from it; every other one counts
}

// expect is a step that may fail because of a flaw. Then it is shown as skipped.
func (p *panel) expect(known *flaw, name string, f func(t testing.TB)) {
	p.top.Run(name, func(t *testing.T) {
		defer func() { p.t = p.top }()
		p.t = t
		if known != nil {
			p.t = &expecting{TB: t, flaw: known}
		}
		begin := time.Now()
		f(p.t)
		t.Logf("took %s", time.Since(begin).Round(100*time.Millisecond))
		if known != nil {
			t.Logf("NOT NEEDED ANY MORE? It passed, although this is known: %s", known.what)
		}
	})
}

type expecting struct {
	testing.TB
	flaw *flaw
}

func (e *expecting) Fatalf(format string, args ...any) {
	e.Helper()
	message := fmt.Sprintf(format, args...)
	if !e.flaw.is(message) {
		e.TB.Fatal(message)
	}
	e.Skipf("EXPECTED FAILURE, %s\n%s", e.flaw.what, message)
}

// enter has somebody join over that address, or it ends the step.
func (g game) enter(t testing.TB, s *server, address, name string) player {
	t.Helper()
	begin := time.Now()
	c, err := g.join(t, s, address, name)
	// Some games say that they are ready a moment before they listen.
	for err != nil && strings.Contains(err.Error(), "connection refused") && time.Since(begin) < 10*time.Second {
		time.Sleep(100 * time.Millisecond)
		if c, err = g.join(t, s, address, name); err == nil {
			t.Logf("TOO EARLY: the panel said running, but for %s nobody could connect", time.Since(begin).Round(100*time.Millisecond))
		}
	}
	if err != nil {
		log := s.console()
		t.Fatalf("%s did not get in at %s: %v\nThe console:\n%s", name, address, err, strings.Join(log[max(0, len(log)-25):], "\n"))
	}
	t.Cleanup(func() { c.Close() })
	if s.look(); s.ClosedPort != 0 {
		t.Errorf("%s is in, but the panel says that port %d is closed", name, s.ClosedPort)
	}
	return c
}

func (g game) add(p *panel, port int) *server {
	s := p.create(g.template, cmp.Or(g.portName, "game"), port, g.variables, g.memory)
	if g.installed != nil {
		g.installed(p.t, s)
	}
	return s
}

func (g game) counts(s *server, online int) {
	s.p.t.Helper()
	if g.uncounted {
		s.p.t.Log("the number of players was not compared")
		return
	}
	s.counts(online)
}

// talk is two people who hear each other.
func talk(t testing.TB, from, to player, message string) {
	t.Helper()
	if err := from.Say(message); err != nil {
		t.Fatal(err)
	}
	if err := to.Hear(soon(t, 15*time.Second), message); err != nil {
		t.Fatal(err)
	}
}

// everyday is what happens to servers of friends, with players who are there.
func everyday(t testing.TB, p *panel, g game) {
	a := g.add(p, g.port)
	a.startUp()

	p.step("two friends get in and talk", func(t testing.TB) {
		ada := g.enter(t, a, a.address(), "Ada")
		bob := g.enter(t, a, a.address(), "Bob")
		talk(t, ada, bob, "hello Bob")
		talk(t, bob, ada, "hello Ada")
		if g.list != "" {
			from := len(a.console())
			a.command("list")
			a.says(from, 15*time.Second, fmt.Sprintf(g.list, 2))
		}
		g.counts(a, 2)
		ada.Close()
		bob.Close()
		g.counts(a, 0)
	})

	p.step("they stay while the panel is updated", func(t testing.TB) {
		ada := g.enter(t, a, a.address(), "Ada")
		bob := g.enter(t, a, a.address(), "Bob")
		before := p.version()
		p.stop()
		defer func() {
			if p.cmd == nil {
				p.start()
			}
		}()
		newer := os.Getenv("GAPURA_BIN_NEW")
		if newer != "" {
			p.install(newer)
		}
		talk(t, ada, bob, "is the panel gone?")
		p.start()
		p.eventually(30*time.Second, "the node is back", p.nodeOnline)
		if after := p.version(); newer != "" && after == before {
			t.Errorf("it is still version %s", after)
		} else {
			t.Logf("from version %s to %s", before, after)
		}
		// Longer than a game waits for a sign of life.
		for end := time.Now().Add(35 * time.Second); time.Now().Before(end); time.Sleep(time.Second) {
			if ada.Err() != nil || bob.Err() != nil {
				t.Fatalf("they were thrown out: %v, %v", ada.Err(), bob.Err())
			}
		}
		talk(t, bob, ada, "it is back")
		a.look()
		if a.State != "running" {
			t.Errorf("the server is %s", a.State)
		}
		g.counts(a, 2)
	})

	p.step("stopped while they played, and started at once", func(t testing.TB) {
		a.ensure("running")
		ada := g.enter(t, a, a.address(), "Ada")
		a.shutDown()
		a.startUp()
		if ada.Err() == nil {
			t.Error("Ada did not notice")
		}
		g.enter(t, a, a.address(), "Ada")
	})

	p.step("restarted after everybody left", func(t testing.TB) {
		a.ensure("running")
		g.enter(t, a, a.address(), "Ada").Close()
		from := len(a.console())
		a.power("restart")
		a.says(from, time.Minute, "Starting ")
		a.reach("running", 5*time.Minute)
		g.enter(t, a, a.address(), "Ada")
	})

	old, moved := g.port, g.port+10
	p.step("another port", func(t testing.TB) {
		a.ensure("offline")
		a.change(map[string]any{"ports": map[string]int{cmp.Or(g.portName, "game"): moved}})
		a.startUp()
		if a.port() != moved {
			t.Fatalf("it has port %d", a.port())
		}
		g.enter(t, a, a.address(), "Ada")
		if c, err := g.join(t, a, fmt.Sprintf("127.0.0.1:%d", old), "Bob"); err == nil {
			c.Close()
			t.Error("the old port still leads somewhere")
		}
	})

	p.step("a second server on a port that was just used", func(t testing.TB) {
		b := g.add(p, old)
		a.ensure("running")
		used := g.enter(t, a, a.address(), "Ada")
		a.shutDown()
		used.Close()
		a.change(map[string]any{"ports": map[string]int{cmp.Or(g.portName, "game"): moved + 1}})
		b.change(map[string]any{"ports": map[string]int{cmp.Or(g.portName, "game"): moved}})
		b.startUp()
		from := len(b.console())
		g.enter(t, b, fmt.Sprintf("127.0.0.1:%d", moved), "Bob")
		b.says(from-5, 10*time.Second, "Bob")
		b.shutDown()
	})
}

// ensure brings a server into a state after a step that may have failed.
func (s *server) ensure(state string) {
	s.p.t.Helper()
	if s.look(); s.State == state {
		return
	}
	s.p.try("POST", "/servers/"+s.ID+"/power", map[string]any{"action": "kill"}, nil)
	s.p.eventually(time.Minute, "it is stopped", func() error {
		if s.look(); s.State != "offline" {
			return fmt.Errorf("it is %s", s.State)
		}
		return nil
	})
	if state == "running" {
		s.startUp()
	}
}

func (p *panel) version() string {
	var b struct{ Version string }
	p.api("GET", "/bootstrap", nil, &b)
	return b.Version
}
