// Package shim is the parent process of one game server. It is a re-exec of
// the gapura binary in its own unit or session, so that the node can restart
// or be upgraded while the game keeps running. It owns the game's stdin and
// output, keeps the recent console, stops the game gracefully and records how
// it ended. The node talks to it over a unix socket in the run directory.
package shim

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/template"
)

const (
	configFile = "shim.json"
	exitFile   = "exit.json"
	socketFile = "shim.sock"
	lockFile   = "shim.lock"
)

// CgroupArg in Argv is replaced by the shim's own cgroup directory, which is
// only known once it runs.
const CgroupArg = "@cgroup@"

const (
	KindRun     = "run"
	KindInstall = "install"
)

// Config is what the node hands to a shim, through a file in the run directory
// because it holds secrets that must not show up in a process list.
type Config struct {
	Kind string   `json:"kind"`
	Run  int64    `json:"run"`
	Argv []string `json:"argv"` // sandbox included
	Env  []string `json:"env"`
	Dir  string   `json:"dir"`
	TTY  bool     `json:"tty"`
	// UID and GID the game runs as; 0 keeps the shim's own.
	UID int `json:"uid"`
	GID int `json:"gid"`
	// OwnCgroup is true when the shim's cgroup holds nothing but this server.
	OwnCgroup bool `json:"own_cgroup"`
	// ScopeSockets hides the host's abstract unix sockets from the game.
	ScopeSockets bool `json:"scope_sockets"`
	// Bubblewrap is true when Argv starts it with SandboxOptions.
	Bubblewrap bool `json:"bubblewrap"`

	Stop     template.Stop `json:"stop"`
	Ready    string        `json:"ready"`
	MemoryMB int           `json:"memory_mb"` // for the out-of-memory message
}

// Status is the live state of a shim.
type Status struct {
	Kind      string    `json:"kind"`
	Run       int64     `json:"run"`
	PID       int       `json:"pid"` // of the shim
	Cgroup    string    `json:"cgroup,omitempty"`
	StartedAt time.Time `json:"started_at"`
	Ready     bool      `json:"ready"`
	Stopping  bool      `json:"stopping"`
	Exit      *Exit     `json:"exit,omitempty"`
}

// Why a game ended.
const (
	ByItself   = ""
	ByStop     = "stop"     // asked through the node, or the stop command was typed
	ByShutdown = "shutdown" // the machine or session is going down
)

type Exit struct {
	Run         int64     `json:"run"`
	Code        int       `json:"code"`
	Signal      string    `json:"signal,omitempty"`
	Reason      string    `json:"reason"`
	Ready       bool      `json:"ready"` // it had finished starting
	OutOfMemory bool      `json:"out_of_memory,omitempty"`
	Error       string    `json:"error,omitempty"` // the process could not be started at all
	StartedAt   time.Time `json:"started_at"`
	At          time.Time `json:"at"`
}

// Clean reports that the game chose to end, as when an operator types /stop in
// it. Leaving before it was ever ready is a failed start, whatever the code.
func (e Exit) Clean() bool {
	return e.Reason == ByItself && e.Code == 0 && e.Error == "" && e.Ready
}

func (e Exit) String() string {
	switch {
	case e.Error != "":
		return e.Error
	case e.OutOfMemory:
		return "out of memory"
	case e.Signal != "":
		return e.Signal
	default:
		return fmt.Sprintf("exit code %d", e.Code)
	}
}

// Request is the one message a client sends on a connection.
type Request struct {
	Op    string `json:"op"` // watch|command|say|stop|kill
	Text  string `json:"text,omitempty"`
	Lines bool   `json:"lines,omitempty"` // watch: stream the console too
	After Cursor `json:"after"`           // watch: resume behind this line
}

// Event is what the shim sends back: one of them for most requests, a stream
// for watch. The last event of a watch carries Status.Exit.
type Event struct {
	Status *Status           `json:"status,omitempty"`
	Lines  []api.ConsoleLine `json:"lines,omitempty"`
	Error  string            `json:"error,omitempty"`
}

// ErrGone means that no shim is listening.
var ErrGone = errors.New("the server process is not reachable")

// WriteConfig prepares the run directory for a new shim.
func WriteConfig(runDir string, c Config) error {
	for _, f := range []string{exitFile, socketFile} {
		if err := os.Remove(filepath.Join(runDir, f)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return writeJSON(filepath.Join(runDir, configFile), c)
}

// ReadExit returns how the given run ended, or nil when that was not recorded.
func ReadExit(runDir string, run int64) *Exit {
	var e Exit
	b, err := os.ReadFile(filepath.Join(runDir, exitFile))
	if err != nil || json.Unmarshal(b, &e) != nil || e.Run != run {
		return nil
	}
	return &e
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// acquire makes this process the only shim of the run directory. The previous
// one may still be saying goodbye to slow clients; if we did not wait for it, it
// would remove our socket on its way out. The kernel drops the lock when the
// process ends, however it ends.
func acquire(runDir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(runDir, lockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = unix.FcntlFlock(f.Fd(), unix.F_SETLKW, &unix.Flock_t{Type: unix.F_WRLCK})
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, unix.EINTR) {
			f.Close()
			return nil, err
		}
	}
}

// PID returns the process id of the shim that owns the run directory, or 0.
func PID(runDir string) int {
	f, err := os.OpenFile(filepath.Join(runDir, lockFile), os.O_RDWR, 0)
	if err != nil {
		return 0
	}
	defer f.Close()
	l := unix.Flock_t{Type: unix.F_WRLCK}
	if unix.FcntlFlock(f.Fd(), unix.F_GETLK, &l) != nil || l.Type == unix.F_UNLCK {
		return 0
	}
	return int(l.Pid)
}

// viaDir calls fn with a short alias of dir: socket paths are limited to 108
// bytes, data directories are not.
func viaDir[T any](dir string, fn func(alias string) (T, error)) (T, error) {
	d, err := os.Open(dir)
	if err != nil {
		var zero T
		return zero, err
	}
	defer d.Close()
	return fn(fmt.Sprintf("/proc/self/fd/%d", d.Fd()))
}

func open(ctx context.Context, runDir string, r Request) (net.Conn, error) {
	c, err := viaDir(runDir, func(dir string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", dir+"/"+socketFile)
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrGone, err)
	}
	if err := json.NewEncoder(c).Encode(r); err != nil {
		c.Close()
		return nil, fmt.Errorf("%w: %w", ErrGone, err)
	}
	return c, nil
}

// Do performs one request other than watch.
func Do(ctx context.Context, runDir string, r Request) error {
	c, err := open(ctx, runDir, r)
	if err != nil {
		return err
	}
	defer c.Close()
	defer context.AfterFunc(ctx, func() { c.Close() })()
	var ev Event
	if err := json.NewDecoder(c).Decode(&ev); err != nil {
		return fmt.Errorf("%w: %w", ErrGone, err)
	}
	if ev.Error != "" {
		return errors.New(ev.Error)
	}
	return nil
}

// Watch streams events to fn until the game ended (nil), fn fails or ctx ends.
// ErrGone means the shim disappeared or never was there.
func Watch(ctx context.Context, runDir string, r Request, fn func(Event) error) error {
	r.Op = "watch"
	c, err := open(ctx, runDir, r)
	if err != nil {
		return err
	}
	defer c.Close()
	defer context.AfterFunc(ctx, func() { c.Close() })()
	dec := json.NewDecoder(bufio.NewReader(c))
	for {
		var ev Event
		if err := dec.Decode(&ev); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return fmt.Errorf("%w: %w", ErrGone, err)
		}
		if err := fn(ev); err != nil {
			return err
		}
		if ev.Status != nil && ev.Status.Exit != nil {
			return nil
		}
	}
}
