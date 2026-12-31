package shim

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	promptDelay        = 250 * time.Millisecond
	defaultStopTimeout = 30 * time.Second
	stdinQueue         = 64
)

type game struct {
	conf Config
	hub  *hub
	confinement

	pid     int
	stdin   chan string
	readers sync.WaitGroup
	outputs []output

	mu     sync.Mutex
	reason string // why it is stopping
	killed bool
}

// converse starts to read the game's output and to type what it is told.
func (g *game) converse(pid int, input *os.File) {
	g.pid = pid
	for i, f := range g.outputs {
		g.readers.Add(1)
		go g.read([]string{"out", "err"}[i], f)
	}
	g.stdin = make(chan string, stdinQueue)
	if input != nil {
		go func() {
			for line := range g.stdin {
				if _, err := input.WriteString(line + "\n"); err != nil {
					return
				}
			}
		}()
	}
}

// output is where a game writes to. A read ends at the deadline, so that a
// prompt without a line break can be shown.
type output interface {
	io.ReadCloser
	SetReadDeadline(time.Time) error
}

// connectPipes sets up stdio without a terminal. theirs are the game's ends,
// closed after the start.
func (g *game) connectPipes(cmd *exec.Cmd) (input *os.File, theirs []*os.File, err error) {
	if g.conf.Kind == KindInstall { // nothing can answer a question here
		null, err := os.Open(os.DevNull)
		if err != nil {
			return nil, nil, err
		}
		cmd.Stdin, theirs = null, append(theirs, null)
	} else {
		r, w, err := os.Pipe()
		if err != nil {
			return nil, nil, err
		}
		cmd.Stdin, input, theirs = r, w, append(theirs, r)
	}
	for _, dst := range []func(*os.File){
		func(f *os.File) { cmd.Stdout = f },
		func(f *os.File) { cmd.Stderr = f },
	} {
		r, w, err := os.Pipe()
		if err != nil {
			return nil, nil, err
		}
		dst(w)
		g.outputs, theirs = append(g.outputs, timed(r)), append(theirs, w)
	}
	return input, theirs, nil
}

func (g *game) read(stream string, f output) {
	defer g.readers.Done()
	defer f.Close()
	var (
		batch  []string
		count  int
		window time.Time
		ready  bool
	)
	flush := func() {
		g.hub.add(stream, batch...)
		batch = batch[:0]
		if ready { // after the line that says so, or the state is ahead of the console
			ready = false
			g.hub.markReady()
		}
	}
	sp := Splitter{Emit: func(line string) {
		ready = ready || g.hub.saysReady(line)
		if count++; count <= maxLinesPerSecond {
			batch = append(batch, line)
		}
	}}
	buf := make([]byte, 16<<10)
	for {
		var deadline time.Time
		if sp.Pending() || count > maxLinesPerSecond {
			deadline = time.Now().Add(promptDelay)
		}
		f.SetReadDeadline(deadline)
		n, err := f.Read(buf)
		if now := time.Now(); now.Sub(window) >= time.Second {
			if count > maxLinesPerSecond {
				g.hub.say(fmt.Sprintf("%d lines skipped: output is too fast.", count-maxLinesPerSecond))
			}
			window, count = now, 0
		}
		sp.Write(buf[:n])
		if errors.Is(err, os.ErrDeadlineExceeded) {
			sp.Flush()
			err = nil
		}
		if err != nil { // EOF, or EIO from a terminal whose last user left
			sp.Flush()
			flush()
			return
		}
		flush()
	}
}

// command types a line on the game's stdin.
func (g *game) command(text string) error {
	if g.conf.Kind != KindRun {
		return errors.New("commands cannot be sent during an installation")
	}
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return r
		case r == '\n':
			return ' '
		case r < 0x20 || r == 0x7f:
			return -1
		}
		return r
	}, text)
	select {
	case g.stdin <- text:
		g.hub.add("in", text)
	default:
		return errors.New("the server is not reading its input")
	}
	if s := g.conf.Stop.Command; s != "" && strings.TrimSpace(text) == s {
		g.stopping(ByStop) // typed by hand, but still a wish to stop, not a crash
	}
	return nil
}

// stopping records the reason once and arms the kill timer. It reports
// whether this was the first request.
func (g *game) stopping(reason string) bool {
	g.mu.Lock()
	first := g.reason == ""
	if first {
		g.reason = reason
	}
	g.mu.Unlock()
	if !first {
		return false
	}
	g.hub.update(func(s *Status) { s.Stopping = true })
	timeout := time.Duration(g.conf.Stop.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = defaultStopTimeout
	}
	time.AfterFunc(timeout, func() {
		if g.hub.snapshot().Exit == nil {
			g.hub.say(fmt.Sprintf("Did not stop within %s, killing it.", timeout))
			g.kill(reason)
		}
	})
	return true
}

func (g *game) stop(reason string) {
	if g.conf.Kind == KindInstall {
		g.kill(reason)
		return
	}
	if !g.stopping(reason) {
		return
	}
	if c := g.conf.Stop.Command; c != "" && g.command(c) == nil {
		return
	}
	go g.signal(signalNumber(g.conf.Stop.Signal))
}

func (g *game) kill(reason string) {
	g.mu.Lock()
	if g.reason == "" {
		g.reason = reason
	}
	g.killed = true
	g.mu.Unlock()
	g.hub.update(func(s *Status) { s.Stopping = true })
	go g.killAll()
}

// finish cleans up after the main process ended and describes the end.
func (g *game) finish(ws syscall.WaitStatus) Exit {
	g.killAll()
	drained := make(chan struct{})
	go func() { g.readers.Wait(); close(drained) }()
	select {
	case <-drained:
	case <-time.After(time.Second):
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	e := Exit{Run: g.conf.Run, Code: ws.ExitStatus(), Reason: g.reason}
	sig := syscall.Signal(0)
	switch {
	case ws.Signaled():
		sig = ws.Signal()
		e.Code = 128 + int(sig)
	case e.Code > 128 && e.Code <= 128+64: // how shells and bubblewrap pass it on
		sig = syscall.Signal(e.Code - 128)
	}
	if name := signalName(sig); name != "" {
		e.Signal = name
	}
	e.OutOfMemory = e.Code != 0 && !g.killed && g.ranOut()
	return e
}
