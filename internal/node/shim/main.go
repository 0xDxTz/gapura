package shim

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Main is the entry point of `gapura shim <run directory>`. It returns when
// the game has ended and everything about it is on disk.
func Main(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: gapura shim <run directory> (started by the node, not by hand)")
		return 2
	}
	if err := run(args[0]); err != nil {
		fmt.Fprintln(os.Stderr, "shim:", err)
		return 1
	}
	return 0
}

func run(dir string) error {
	debug.SetGCPercent(25) // one shim per server: memory matters more than speed
	lock, err := acquire(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	var conf Config
	b, err := os.ReadFile(filepath.Join(dir, configFile))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &conf); err != nil {
		return fmt.Errorf("%s: %w", configFile, err)
	}
	log, err := OpenLog(filepath.Join(dir, LogFile), conf.Run)
	if err != nil {
		return err
	}
	defer log.Close()
	var ready *regexp.Regexp
	if conf.Ready != "" {
		if ready, err = regexp.Compile(conf.Ready); err != nil {
			return fmt.Errorf("ready expression: %w", err)
		}
	}

	unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0)
	// Caught and dropped, not ignored: an ignored signal stays ignored in the
	// game, where it may be the one that stops it.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGHUP, syscall.SIGINT, syscall.SIGPIPE)
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)

	g := &game{conf: conf}
	st := Status{Kind: conf.Kind, Run: conf.Run, PID: os.Getpid(), StartedAt: time.Now().UTC(), Ready: ready == nil}
	if conf.OwnCgroup {
		g.cgroup = ownCgroup()
		st.Cgroup = g.cgroup
	}
	g.hub = newHub(log, ready, st)

	ln, err := viaDir(dir, func(alias string) (*net.UnixListener, error) {
		ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: alias + "/" + socketFile, Net: "unix"})
		if err == nil {
			ln.SetUnlinkOnClose(false) // the alias is gone by then
		}
		return ln, err
	})
	if err != nil {
		return err
	}
	defer os.Remove(filepath.Join(dir, socketFile))

	exited, err := g.start()
	exit := Exit{Run: conf.Run}
	if err != nil {
		exit.Error, exit.Code = err.Error(), 127
	}
	srv := &server{g: g, conns: map[net.Conn]struct{}{}}
	go srv.accept(ln)
	if err == nil {
		exit = g.wait(exited, term)
	}
	exit.StartedAt, exit.At, exit.Ready = st.StartedAt, time.Now().UTC(), g.hub.snapshot().Ready
	g.hub.say(farewell(exit, conf))
	if err := writeJSON(filepath.Join(dir, exitFile), exit); err != nil {
		fmt.Fprintln(os.Stderr, "shim:", err)
	}
	g.hub.update(func(s *Status) { s.Exit = &exit })
	ln.Close()
	srv.drain(2 * time.Second)
	return nil
}

func (g *game) wait(exited <-chan syscall.WaitStatus, term <-chan os.Signal) Exit {
	for {
		select {
		case ws := <-exited:
			return g.finish(ws)
		case <-term:
			g.stop(ByShutdown)
		}
	}
}

func farewell(e Exit, c Config) string {
	switch {
	case e.OutOfMemory:
		return fmt.Sprintf("Killed by the system: it needed more than its memory limit of %d MB.", c.MemoryMB)
	case c.Kind == KindInstall && e.Code == 0:
		return "Installation finished."
	case c.Kind == KindInstall:
		return fmt.Sprintf("Installation failed (%s).", e)
	case e.Error == "" && e.Reason != ByItself:
		return "Stopped."
	case e.Clean():
		return "The game stopped itself."
	case e.Error == "" && !e.Ready:
		return fmt.Sprintf("The server ended before it was ready (%s).", e)
	default:
		return fmt.Sprintf("The server ended by itself (%s).", e)
	}
}

func ownCgroup() string {
	b, _ := os.ReadFile("/proc/self/cgroup")
	for line := range strings.Lines(string(b)) {
		if p, ok := strings.CutPrefix(strings.TrimSpace(line), "0::/"); ok && p != "" {
			return "/sys/fs/cgroup/" + p
		}
	}
	return ""
}

// server answers clients on the unix socket.
type server struct {
	g     *game
	mu    sync.Mutex
	conns map[net.Conn]struct{}
	wg    sync.WaitGroup
}

func (s *server) accept(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns[c] = struct{}{}
		s.wg.Add(1)
		s.mu.Unlock()
		go func() {
			s.handle(c)
			c.Close()
			s.mu.Lock()
			delete(s.conns, c)
			s.mu.Unlock()
			s.wg.Done()
		}()
	}
}

// drain gives watchers a moment to receive the last lines, then hangs up.
func (s *server) drain(patience time.Duration) {
	s.mu.Lock()
	for c := range s.conns {
		c.SetDeadline(time.Now().Add(patience))
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *server) handle(c net.Conn) {
	var r Request
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if json.NewDecoder(c).Decode(&r) != nil {
		return
	}
	c.SetReadDeadline(time.Time{})
	if r.Op == "watch" {
		s.watch(c, r)
		return
	}
	var ev Event
	switch r.Op {
	case "command":
		if err := s.g.command(r.Text); err != nil {
			ev.Error = err.Error()
		}
	case "say":
		s.g.hub.say(r.Text)
	case "stop":
		s.g.stop(ByStop)
	case "kill":
		s.g.kill(ByStop)
	default:
		ev.Error = "unknown request " + r.Op
	}
	json.NewEncoder(c).Encode(ev)
}

func (s *server) watch(c net.Conn, r Request) {
	gone := make(chan struct{})
	go func() { // the client never sends again, so any result means it left
		c.Read(make([]byte, 1))
		close(gone)
	}()
	w := &watcher{lines: r.Lines, gen: -1}
	if r.After.Run >= s.g.conf.Run {
		w.seq = r.After.Seq + 1
	}
	enc := json.NewEncoder(c)
	enc.SetEscapeHTML(false)
	for {
		ev, wait := s.g.hub.poll(w)
		if wait != nil {
			select {
			case <-wait:
			case <-gone:
				return
			}
			continue
		}
		if enc.Encode(ev) != nil || (ev.Status != nil && ev.Status.Exit != nil) {
			return
		}
	}
}
