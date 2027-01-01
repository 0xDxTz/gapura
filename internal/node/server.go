package node

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/node/sleep"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/report"
)

const (
	offline       = "offline"
	starting      = "starting"
	running       = "running"
	stopping      = "stopping"
	crashed       = "crashed"
	installing    = "installing"
	installFailed = "install_failed"
)

// crashPolicy decides how often a crashing server is started again.
type crashPolicy struct {
	delays []time.Duration // before the first, second, ... restart in a row
	stable time.Duration   // running this long ends the row
}

var defaultCrashPolicy = crashPolicy{
	delays: []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute},
	stable: time.Minute,
}

// saved is state.json: what a new node process needs to carry on.
type saved struct {
	State        api.ServerState `json:"state"`
	Wanted       bool            `json:"wanted"` // should be running, also after a reboot
	Retry        bool            `json:"retry"`  // a restart after a crash was pending
	Crashes      int             `json:"crashes"`
	Installed    bool            `json:"installed"`
	InstallError string          `json:"install_error,omitempty"`
	Boot         string          `json:"boot"`
	UID          int             `json:"uid,omitempty"`
	Op           *operation      `json:"op,omitempty"`
	DiskBytes    int64           `json:"disk_bytes,omitempty"`    // as last measured
	StartSeconds int             `json:"start_seconds,omitempty"` // how long the last start took
	Doubt        string          `json:"doubt,omitempty"`         // see sleep.Config
	GameVersion  string          `json:"game_version,omitempty"`  // as it said last
	// Ended and Started are for problem reports. They are never changed, only replaced.
	Ended   *nodeapi.Ending `json:"ended,omitempty"`
	Started *nodeapi.Start  `json:"started,omitempty"`
	// World is the last import whose world is completely in place, and Created
	// when this node got the server. See nodeapi.WorldState.
	World   string    `json:"world,omitempty"`
	Ran     bool      `json:"ran,omitempty"` // its game was started on a node it came from
	Created time.Time `json:"created,omitzero"`
	// Written holds, by file, the settings behind the keys that people also
	// change in the game (template.ConfigFile.Keep) as of the last start. Null
	// when it is not known: the server is older than this, or its files came
	// from another node. Then the files are right.
	Written map[string]map[string]string `json:"written"`
}

// operation is one run of the game or of the install script, from its
// preparation in the node to the exit of its shim.
type operation struct {
	Kind        string `json:"kind"` // shim.KindRun or shim.KindInstall
	Run         int64  `json:"run"`
	Launched    bool   `json:"launched"`           // a shim is, or was, responsible
	Asked       string `json:"asked,omitempty"`    // "stop" or "kill"
	Again       bool   `json:"again,omitempty"`    // start again after it stopped
	Wipe        bool   `json:"wipe,omitempty"`     // install: delete everything first
	Fingerprint string `json:"fingerprint"`        // of the settings it started with
	Start       bool   `json:"start,omitempty"`    // install: start afterwards
	Sleep       bool   `json:"sleep,omitempty"`    // it is stopped because nobody is on
	WokenBy     string `json:"woken_by,omitempty"` // address of who it was started for
	Visitor     string `json:"visitor,omitempty"`  // and the name they gave

	// ClosedPort is one that players need and nothing listens on.
	ClosedPort     int    `json:"closed_port,omitempty"`
	ClosedProtocol string `json:"closed_protocol,omitempty"` // tcp or udp, whichever it is
	// Blocked: it was never launched, because a port did not become free.
	Blocked bool `json:"-"`

	// Ports it started with; nil when that was before they were noted.
	Ports []api.ServerPort `json:"ports,omitempty"`
}

// server is one game server. All fields below mu are guarded by it. At most
// one operation goroutine exists per server; it alone ends the operation.
type server struct {
	n  *Node
	id string

	mu      sync.Mutex
	spec    nodeapi.ServerSpec
	saved   saved
	print   string             // fingerprint of spec
	up      *shim.Status       // last word of the live shim, nil without one
	cancel  context.CancelFunc // ends the preparation of Op
	retry   *time.Timer        // pending restart after a crash
	retryAt *time.Time         // when that is
	lock    string             // what it is busy with and may not start for, or ""
	files   fileUse
	retired bool          // being deleted
	changed chan struct{} // closed at every change of state or shim, and at notes

	sleeper *sleep.Listener // holds the port while the state is sleeping
	guests  guests          // has a lock of its own

	outsideAt *time.Time             // when somebody was connected from the internet
	external  netip.Addr             // address of the router that this is about
	told      *nodeapi.ServerNetwork // what the panel knows
	relayed   relayed

	stats *api.ServerStats
	meter meter
	disk  diskUsage
}

func (n *Node) newServer(id string) *server {
	return &server{n: n, id: id, changed: make(chan struct{}), saved: saved{State: offline}}
}

func (n *Node) loadServer(id string) (*server, error) {
	s := n.newServer(id)
	if err := readJSON(s.file("spec.json"), &s.spec); err != nil {
		return nil, err
	}
	if err := readJSON(s.file("state.json"), &s.saved); err != nil {
		return nil, err
	}
	s.print = fingerprint(s.spec)
	s.disk.bytes = s.saved.DiskBytes
	s.stats = s.atRest()
	return s, nil
}

// createServer makes the directories of a new server. Called with n.mu held.
func (n *Node) createServer(spec nodeapi.ServerSpec) (*server, error) {
	s := n.newServer(spec.ID)
	s.spec, s.print, s.saved.Boot, s.saved.Created = spec, fingerprint(spec), n.bootID, time.Now().UTC()
	if n.drv.BaseUID != 0 {
		s.saved.UID = n.nextUID
		if err := n.saveNextUID(n.nextUID + 1); err != nil {
			return nil, err
		}
	}
	for _, dir := range []string{n.path("servers", s.id), s.runDir(), s.volumeDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	if uid := s.saved.UID; uid != 0 {
		if err := os.Lchown(s.volumeDir(), uid, uid); err != nil {
			return nil, err
		}
	}
	// state.json first: a server exists once it has a spec.
	if err := writeJSONFile(s.file("state.json"), s.saved); err != nil {
		return nil, err
	}
	return s, writeJSONFile(s.file("spec.json"), spec)
}

// Uids are never handed out twice, so that no file a deleted server left
// anywhere can fall to a new one.
func (n *Node) loadNextUID() error {
	n.nextUID = n.drv.BaseUID
	for _, s := range n.servers {
		n.nextUID = max(n.nextUID, s.saved.UID+1)
	}
	b, err := os.ReadFile(n.path("next_uid"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	next, err := strconv.Atoi(strings.TrimSpace(string(b)))
	n.nextUID = max(n.nextUID, next)
	return err
}

func (n *Node) saveNextUID(next int) error {
	n.nextUID = next
	return writeFile(n.path("next_uid"), []byte(strconv.Itoa(next)))
}

func (s *server) file(name string) string { return s.n.path("servers", s.id, name) }
func (s *server) runDir() string          { return s.n.path("run", s.id) }
func (s *server) volumeDir() string       { return s.n.path("volumes", s.id) }

// fingerprint covers everything that only takes effect at a start.
func fingerprint(s nodeapi.ServerSpec) string {
	limits := s.Limits
	limits.DiskMB = 0 // applies at once
	t := s.Template
	b, _ := json.Marshal([]any{s.Start, s.Variables, s.Ports, limits, t.Runtime, t.TTY, t.Env, t.Stop, t.Ready, t.Files})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// ---------- requests ----------

func (s *server) status() nodeapi.ServerStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked()
}

func (s *server) statusLocked() nodeapi.ServerStatus {
	st := nodeapi.ServerStatus{
		ID: s.id, State: s.saved.State, InstallError: s.saved.InstallError, Stats: s.stats, Busy: s.busyWith(), RestartAt: s.retryAt,
		GameVersion: s.saved.GameVersion,
	}
	if op := s.saved.Op; op != nil {
		st.WokenBy = op.Visitor
		if s.saved.State == running {
			st.ClosedPort, st.ClosedProtocol = op.ClosedPort, op.ClosedProtocol
		}
		st.RestartNeeded = op.Kind == shim.KindRun && op.Fingerprint != s.print
	}
	return st
}

func (s *server) update(spec nodeapi.ServerSpec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.retired {
		return volume.ErrNotFound
	}
	if spec.WorldImport != "" && s.hasRun() {
		spec.Suspended = false // see nodeapi.ServerSpec
	}
	if !reflect.DeepEqual(spec, s.spec) {
		if err := writeJSONFile(s.file("spec.json"), spec); err != nil {
			return err
		}
		before := s.statusLocked()
		s.spec, s.print = spec, fingerprint(spec)
		if before != s.statusLocked() {
			s.publish()
		}
		s.expose() // the ports may be new
	}
	switch op := s.saved.Op; {
	case s.saved.State == sleeping && spec.Suspended:
		s.rise("The server is suspended and does not wake any more.")
	case s.saved.State == sleeping && !s.canSleep():
		s.note("The server may not sleep any more and starts.")
		if err := s.start(); err != nil {
			s.rise("Not started: " + err.Error())
		}
	case s.saved.State == sleeping:
		s.attend() // the port or the name may be new
	case spec.Suspended && op != nil && op.Kind == shim.KindRun && op.Asked == "":
		s.saved.Wanted = false
		s.halt("stop")
	case spec.Suspended:
		s.dropRetry()
	}
	return nil
}

func (s *server) power(action string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.retired {
		return volume.ErrNotFound
	}
	op := s.saved.Op
	inInstall := op != nil && op.Kind == shim.KindInstall
	switch action {
	case "start":
		s.saved.Crashes = 0                                               // someone looked at it
		if op != nil && op.Sleep && op.Asked != "" && !s.spec.Suspended { // just falling asleep
			op.Sleep, op.Again = false, true
			return s.save()
		}
		if op != nil && op.Asked != "" && !inInstall {
			return volume.Conflict("The server is still stopping. Use restart to start it afterwards.")
		}
		return s.start()
	case "restart":
		switch {
		case op == nil:
			return s.start()
		case inInstall:
			return volume.Conflict("The server is being installed.")
		case s.spec.Suspended:
			return volume.Conflict("The server is suspended.")
		}
		s.saved.Wanted, op.Again, op.Sleep = true, true, false
		if op.Asked == "" {
			s.halt("stop")
		} else {
			s.save()
		}
		return nil
	case "stop":
		switch {
		case s.saved.Retry:
			s.dropRetry()
			return nil
		case s.saved.State == sleeping:
			s.rise("Stopped. Joining does not wake the server any more.")
			return nil
		case op == nil:
			return volume.Conflict("The server is not running.")
		case inInstall:
			return volume.Conflict("The server is being installed. Use kill to cancel the installation.")
		case op.Asked != "" && !op.Again && !op.Sleep:
			return volume.Conflict("The server is already stopping.")
		}
		s.saved.Wanted, op.Again, op.Sleep = false, false, false
		if op.Asked == "" {
			s.halt("stop")
		} else {
			s.save()
		}
		return nil
	case "kill":
		switch {
		case s.saved.Retry:
			s.dropRetry()
			return nil
		case s.saved.State == sleeping:
			s.rise("Stopped. Joining does not wake the server any more.")
			return nil
		case op == nil:
			return volume.Conflict("The server is not running.")
		}
		s.saved.Wanted, op.Again, op.Start, op.Sleep = false, false, false, false
		s.halt("kill")
		return nil
	}
	return volume.Invalid("Unknown power action %q.", action)
}

func (s *server) start() error { return s.startAs(operation{}) }

// startAs starts the game; op may say for whom.
func (s *server) startAs(op operation) error {
	switch {
	case s.saved.Op != nil && s.saved.Op.Kind == shim.KindInstall:
		return volume.Conflict("The server is being installed.")
	case s.saved.Op != nil:
		return volume.Conflict("The server is already running.")
	case s.spec.Suspended:
		return volume.Conflict("The server is suspended.")
	case s.spec.Moving:
		return errMoving
	case s.lock != "":
		return s.busy()
	case !s.saved.Installed:
		return volume.Conflict("The server is not installed. Run the installation first.")
	}
	s.saved.Wanted = true
	op.Kind, op.Fingerprint, op.Ports = shim.KindRun, s.print, s.spec.Ports
	return s.begin(op, starting)
}

func (s *server) install(r nodeapi.InstallRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.retired:
		return volume.ErrNotFound
	case s.saved.Op != nil && s.saved.Op.Kind == shim.KindInstall:
		return volume.Conflict("The server is already being installed.")
	case s.saved.Op != nil:
		return volume.Conflict("Stop the server before installing it again.")
	case s.spec.Moving:
		return errMoving
	case s.lock != "":
		return s.busy()
	}
	s.saved.Wanted, s.saved.Installed, s.saved.InstallError = false, false, ""
	return s.begin(operation{Kind: shim.KindInstall, Wipe: r.Wipe, Start: r.StartAfter}, installing)
}

// busyWith is what a person reads as the reason why it may not start.
func (s *server) busyWith() string {
	if s.spec.Moving {
		return "transfer"
	}
	return s.lock
}

func (s *server) busy() error {
	if s.lock == "restore" {
		return volume.Conflict("A backup is being restored. Wait until that is done.")
	}
	return volume.Conflict("The server is busy: %s.", s.lock)
}

func (s *server) command(ctx context.Context, text string) error {
	s.mu.Lock()
	up := s.up
	s.meter.emptySince = time.Time{} // somebody is working on it, if only from outside
	s.mu.Unlock()
	if up == nil || up.Kind != shim.KindRun {
		return volume.Conflict("The server is not running.")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := shim.Do(ctx, s.runDir(), shim.Request{Op: "command", Text: text}); err != nil {
		return volume.Conflict("The command was not sent: %s.", err)
	}
	return nil
}

// retire stops everything for good, before the server is deleted.
func (s *server) retire(ctx context.Context) error {
	s.mu.Lock()
	if s.lock != "" {
		defer s.mu.Unlock()
		return s.busy()
	}
	s.retired = true
	s.attend()
	s.expose()
	s.dropRetry()
	if op := s.saved.Op; op != nil {
		s.saved.Wanted, op.Again, op.Start = false, false, false
		s.halt("kill")
	}
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		s.mu.Lock()
		busy, changed := s.saved.Op != nil, s.changed
		s.mu.Unlock()
		if !busy {
			return nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			s.mu.Lock()
			s.retired = false
			s.attend()
			s.expose()
			s.mu.Unlock()
			return volume.Conflict("The server could not be stopped, so it was not deleted.")
		}
	}
}

// ---------- operations; every method here is called with s.mu held ----------

func (s *server) begin(op operation, state api.ServerState) error {
	s.stopRetryTimer()
	op.Run = max(time.Now().UnixMilli(), s.lastRun()+1)
	ctx, cancel := context.WithCancel(s.n.ctx)
	before := s.saved
	s.saved.Op, s.saved.Retry, s.saved.Boot = &op, false, s.n.bootID
	s.saved.State = state
	if op.Kind == shim.KindRun {
		s.saved.Started = &nodeapi.Start{}
	}
	if err := s.save(); err != nil {
		s.saved = before
		cancel()
		return err
	}
	s.cancel, s.stats, s.meter = cancel, nil, meter{}
	s.attend()  // gives the port back before anything can launch
	begun := op // the goroutine's own; the one in saved changes under the lock
	if !s.n.spawn(func() { defer cancel(); s.operate(ctx, begun) }) {
		return errors.New("the node is shutting down") // state.json lets the next one do it
	}
	s.publish()
	return nil
}

// halt asks the current operation to end, at whatever stage it is.
func (s *server) halt(how string) {
	op := s.saved.Op
	op.Asked = how
	if op.Kind == shim.KindRun {
		s.saved.State = stopping
	}
	s.save()
	s.publish()
	switch {
	case !op.Launched:
		s.cancel()
	case s.up != nil:
		s.relay(how)
	} // otherwise the shim is just coming up and onStatus relays it
}

func (s *server) relay(how string) {
	s.n.spawn(func() {
		ctx, cancel := context.WithTimeout(s.n.ctx, 10*time.Second)
		defer cancel()
		err := shim.Do(ctx, s.runDir(), shim.Request{Op: how})
		if err != nil && how == "kill" {
			err = s.n.drv.Kill(ctx, s.id, s.runDir())
		}
		if err != nil && s.n.ctx.Err() == nil {
			s.n.log.Warn("could not "+how+" server", "server", s.id, "err", err)
		}
	})
}

func (s *server) stopRetryTimer() {
	if s.retry != nil {
		s.retry.Stop()
		s.retry, s.retryAt = nil, nil
	}
}

// dropRetry gives up a pending restart after a crash.
func (s *server) dropRetry() {
	if !s.saved.Retry {
		return
	}
	s.stopRetryTimer()
	s.saved.Retry, s.saved.Wanted, s.saved.State = false, false, offline
	s.note("The restart was cancelled.")
	s.save()
	s.publish()
}

// finish ends the current operation and decides what happens next.
func (s *server) finish(exit shim.Exit) {
	op := *s.saved.Op
	s.up, s.cancel, s.saved.Op = nil, nil, nil
	s.stats = s.atRest()
	s.disk.expire() // games and installers change it a lot
	if op.Asked != "" {
		exit.Reason = shim.ByStop
	}
	s.saved.Ended = s.ending(op, exit)
	if op.Kind == shim.KindRun && exit.Clean() {
		exit.Reason = shim.ByStop // the wish came from inside the game
	}

	switch {
	case op.Kind == shim.KindInstall && exit.Code == 0 && exit.Error == "" && exit.Reason == shim.ByItself:
		s.saved.State, s.saved.Installed, s.saved.GameVersion = offline, true, ""
		if op.Start {
			s.save()
			if err := s.start(); err == nil {
				return
			}
		}
	case op.Kind == shim.KindInstall:
		s.saved.State = installFailed
		s.saved.InstallError = s.whyInstallFailed(exit)
		s.saved.Ended.Why = report.Reason(s.saved.InstallError)
	case exit.Reason != shim.ByItself:
		s.saved.State, s.saved.Crashes = offline, 0
		if op.Again {
			s.save()
			err := s.start()
			if err == nil {
				return
			}
			s.note("Not started again: " + err.Error())
		} else if op.Sleep && s.fallAsleep() {
			// it stays wanted; whoever joins wakes it
		} else if op.Sleep && !s.spec.Suspended && !s.retired { // sleeping was turned off meanwhile
			s.save()
			if err := s.start(); err == nil {
				return
			}
		} else if exit.Reason == shim.ByStop {
			s.saved.Wanted = false
		} // else the machine goes down and the server stays wanted
	default:
		s.crash(op, exit)
	}
	s.save()
	s.publish()
}

func (s *server) whyInstallFailed(exit shim.Exit) string {
	switch {
	case exit.Reason == shim.ByStop:
		return "The installation was cancelled."
	case exit.Reason == shim.ByShutdown:
		return "The installation was interrupted by a shutdown."
	case exit.Error != "":
		return exit.Error
	}
	msg := fmt.Sprintf("The install script failed (%s).", exit)
	for _, l := range shim.Tail(s.logFile(), shim.Cursor{Run: exit.Run}, 5) {
		if l.Stream != "sys" && strings.TrimSpace(l.Text) != "" {
			msg = fmt.Sprintf("The install script failed (%s): %s", exit, l.Text)
		}
	}
	return msg
}

func (s *server) crash(op operation, exit shim.Exit) {
	s.saved.State = crashed
	if exit.Ready && exit.At.Sub(exit.StartedAt) >= s.n.crash.stable {
		s.saved.Crashes = 0
	}
	s.saved.Crashes++
	delays := s.n.crash.delays
	switch {
	case !op.Launched && !op.Blocked:
		return // it could not even be prepared; a retry would fail the same way
	case s.wrongProcessor(exit):
		s.note(fmt.Sprintf("The game's program is made for another kind of processor, this machine has %s. It probably came from another node. "+
			"Reinstall the server to get the right one; keep its files.", runtime.GOARCH))
		s.saved.Crashes = 0
		return // the same again
	case !s.spec.CrashRestart || s.spec.Suspended || s.retired:
		return
	case s.saved.Crashes > len(delays):
		s.note(fmt.Sprintf("It crashed %d times in a row and will not be restarted again. Fix the cause, then start it.", s.saved.Crashes))
		s.saved.Crashes = 0
		return
	}
	wait := delays[s.saved.Crashes-1]
	s.note(fmt.Sprintf("Restarting in %s (attempt %d of %d).", wait, s.saved.Crashes, len(delays)))
	s.saved.Retry = true
	s.retryIn(wait)
}

// wrongProcessor recognises what the shell says about a program that the kernel
// cannot run at all.
func (s *server) wrongProcessor(exit shim.Exit) bool {
	return slices.ContainsFunc(shim.Tail(s.logFile(), shim.Cursor{Run: exit.Run}, 5), func(l api.ConsoleLine) bool {
		return l.Stream != "sys" && (exit.Code == 126 && strings.Contains(l.Text, "Exec format error") ||
			exit.Code != 0 && platform.Name == platform.MacOS && strings.Contains(l.Text, ": cannot execute binary file"))
	})
}

func (s *server) retryIn(wait time.Duration) {
	s.stopRetryTimer()
	var t *time.Timer
	t = time.AfterFunc(wait, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.retry != t || s.n.ctx.Err() != nil { // replaced, or left to the next node
			return
		}
		if err := s.start(); err != nil {
			s.note("Not restarted: " + err.Error())
			s.saved.Retry, s.retry, s.retryAt = false, nil, nil
			s.save()
			s.publish()
		}
	})
	at := time.Now().Add(wait).UTC()
	s.retry, s.retryAt = t, &at
}

func (s *server) save() error {
	err := writeJSONFile(s.file("state.json"), s.saved)
	if err != nil {
		s.n.log.Error("saving server state", "server", s.id, "err", err)
	}
	return err
}

// publish tells everyone who listens about the current state.
func (s *server) publish() {
	s.attend()
	s.expose()
	s.wake()
	if !s.retired {
		st := s.statusLocked()
		s.n.events.emit(nodeapi.Event{Type: "state", ServerID: s.id, Status: &st})
	}
}

func (s *server) wake() {
	close(s.changed)
	s.changed = make(chan struct{})
}

// ---------- the operation goroutine ----------

func (s *server) operate(ctx context.Context, op operation) {
	unit, conf, err := s.prepare(ctx, op)
	if err == nil {
		err = shim.WriteConfig(s.runDir(), conf)
	}
	s.mu.Lock()
	if s.n.ctx.Err() != nil { // state.json lets the next node repeat it
		s.mu.Unlock()
		return
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		s.saved.Op.Launched = true
		err = s.save()
	}
	s.mu.Unlock()
	if err == nil {
		err = s.n.drv.Launch(s.n.ctx, unit)
	}
	if err != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		exit := shim.Exit{Run: op.Run, Code: -1, Error: sentence(err)}
		if s.saved.Op.Asked != "" {
			s.note("Cancelled.")
		} else {
			s.saved.Op.Blocked = errors.As(err, new(portTaken))
			s.note(exit.Error)
		}
		s.finish(exit)
		return
	}
	s.follow(op.Run, 15*time.Second, nil)
}

// follow stays with a shim until its game ends. attached, when not nil, is
// called once it is known whether the shim lives.
func (s *server) follow(run int64, patience time.Duration, attached func()) {
	settled := func() {
		if attached != nil {
			attached()
			attached = nil
		}
	}
	defer settled()
	for deadline := time.Now().Add(patience); ; {
		var exit *shim.Exit
		err := shim.Watch(s.n.ctx, s.runDir(), shim.Request{}, func(ev shim.Event) error {
			if ev.Status == nil || ev.Status.Run != run {
				return nil
			}
			exit = ev.Status.Exit
			deadline = time.Now().Add(2 * time.Second) // from here on, losing it is suspicious
			s.onStatus(*ev.Status)
			settled()
			return nil
		})
		if s.n.ctx.Err() != nil {
			return
		}
		if exit == nil {
			exit = shim.ReadExit(s.runDir(), run)
		}
		if exit == nil && time.Now().After(deadline) {
			s.n.log.Warn("lost a server's shim", "server", s.id, "err", err)
			ctx, cancel := context.WithTimeout(s.n.ctx, 10*time.Second)
			s.n.drv.Kill(ctx, s.id, s.runDir()) // nothing may linger and hold the port
			cancel()
			exit = &shim.Exit{Run: run, Code: -1, Error: "The process that supervises it was killed."}
			s.mu.Lock()
			s.up = nil
			s.note(exit.Error)
			s.mu.Unlock()
		}
		if exit != nil {
			s.mu.Lock()
			s.finish(*exit)
			s.mu.Unlock()
			return
		}
		pause(s.n.ctx, 30*time.Millisecond)
	}
}

func (s *server) onStatus(st shim.Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	op := s.saved.Op
	first := s.up == nil
	s.up = &st
	if first && op.Asked != "" {
		s.relay(op.Asked)
	}
	state := s.saved.State
	switch {
	case st.Kind == shim.KindInstall:
		state = installing
	case st.Stopping || op.Asked != "":
		state = stopping
	case st.Ready:
		state = running
	default:
		state = starting
	}
	if state == running && (first || state != s.saved.State) {
		s.checkPorts(op)
	}
	if state != s.saved.State {
		if state == running {
			s.startupTook(op)
		}
		s.saved.State = state
		s.save()
		s.publish()
	} else if first {
		s.wake() // console viewers can now follow the shim
	}
}

// recover finds out what became of the server while no node was watching. It
// reports whether the server should be started now.
func (s *server) recover() (start bool) {
	s.mu.Lock()
	op := s.saved.Op
	// Outside of Linux the id also changes with the session of the user, which
	// a shim can survive.
	sameBoot := s.saved.Boot == s.n.bootID || op != nil && shim.PID(s.runDir()) != 0
	if op == nil {
		defer s.mu.Unlock()
		if !sameBoot {
			s.saved.Crashes = 0
		}
		switch {
		case s.saved.State == sleeping:
			s.attend()
			return false
		case !s.saved.Wanted || s.spec.Suspended:
			return false
		case sameBoot && s.saved.State == crashed:
			return s.saved.Retry && s.spec.CrashRestart
		}
		return s.spec.AutoStart
	}

	if !op.Launched { // only the node was working on it: do it again
		defer s.mu.Unlock()
		s.saved.Op, s.saved.State = nil, offline
		if op.Kind == shim.KindInstall && op.Asked == "" {
			if err := s.begin(operation{Kind: op.Kind, Wipe: op.Wipe, Start: op.Start}, installing); err != nil {
				s.n.log.Error("repeating the installation", "server", s.id, "err", err)
			}
			return false
		}
		if op.Kind == shim.KindInstall {
			s.saved.State, s.saved.InstallError = installFailed, "The installation was cancelled."
		}
		s.save()
		return op.Kind == shim.KindRun && s.saved.Wanted && (sameBoot || s.spec.AutoStart)
	}

	if !sameBoot {
		exit := shim.ReadExit(s.runDir(), op.Run)
		if exit == nil {
			exit = &shim.Exit{Run: op.Run, Reason: shim.ByShutdown}
			s.note("The machine was restarted.")
		}
		s.finish(*exit)
	} else {
		attached := make(chan struct{})
		s.mu.Unlock()
		if s.n.spawn(func() { s.follow(op.Run, 2*time.Second, func() { close(attached) }) }) {
			<-attached
		}
		s.mu.Lock()
	}
	defer s.mu.Unlock()
	return s.saved.Op == nil && s.saved.State == offline && s.saved.Wanted && s.spec.AutoStart
}

// sentence makes an error presentable on the console.
func sentence(err error) string {
	msg := err.Error()
	if msg == "" {
		return "Unknown error."
	}
	msg = strings.ToUpper(msg[:1]) + msg[1:]
	if !strings.HasSuffix(msg, ".") {
		msg += "."
	}
	return msg
}

// ---------- files ----------

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func writeJSONFile(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeFile(path, b)
}

// writeFile replaces path in one step that survives a power loss.
func writeFile(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return platform.Rename(f.Name(), path)
}
