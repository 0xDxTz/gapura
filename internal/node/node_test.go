package node

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/pkg/sftp"

	"golang.org/x/sys/unix"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node/driver"
	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/template"
)

// The node re-executes its own binary as shim; in tests that is this one.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "shim" {
		dieWithTest(os.Args[2])
		os.Exit(shim.Main(os.Args[2:]))
	}
	os.Exit(m.Run())
}

// dieWithTest stops a shim whose test process is gone. Shims outlive the node
// by design, so without this an interrupted, panicking or timed-out test run
// would leave games behind.
func dieWithTest(runDir string) {
	b, err := os.ReadFile(filepath.Join(runDir, "../../../test.pid"))
	if err != nil {
		os.Exit(1)
	}
	pid, _ := strconv.Atoi(string(b))
	go func() {
		for syscall.Kill(pid, 0) == nil {
			time.Sleep(500 * time.Millisecond)
		}
		for _, p := range append(shim.Descendants(os.Getpid()), os.Getpid()) {
			syscall.Kill(p, syscall.SIGKILL)
		}
	}()
}

// fakeGame boots, answers commands, and stops or crashes when told to.
const fakeGame = `
echo "booting as $SERVER_NAME on $PORT"
sleep 0.2
printf '\033[32mDone\033[0m (0.2s)!\n'
while read -r line; do
  case "$line" in
    stop) echo "saving"; exit 0 ;;
    crash) echo "oh no" >&2; exit 3 ;;
    count) i=0; while [ $i -lt 300 ]; do i=$((i+1)); echo "n$i"; sleep 0.005; done ;;
    *) echo "you said $line" ;;
  esac
done`

func spec(id, start string) nodeapi.ServerSpec {
	return nodeapi.ServerSpec{
		ID: id, Name: "Test " + id, AutoStart: true,
		Ports:  []api.ServerPort{{Name: "game", Protocol: "tcp", Port: 21001}},
		Limits: template.Limits{MemoryMB: 128},
		Template: template.Template{
			ID: "fake", Name: "Fake", Game: "Fake", Category: "generic", Description: "x", Version: 1,
			Ports:   []template.Port{{Name: "game", Protocol: "tcp", Default: 21001}},
			Limits:  template.Limits{MemoryMB: 128},
			Install: template.Install{Script: "echo installed > marker; echo installer done"},
			Start:   start,
			Stop:    template.Stop{Command: "stop", TimeoutSeconds: 5},
			Ready:   template.Ready{Regex: `^Done \(`},
		},
	}
}

type harness struct {
	t    *testing.T
	n    *Node
	srv  *httptest.Server
	stop context.CancelFunc
	done chan struct{}
}

// start runs a node on dir. The driver is the best one of this machine unless
// forced.
func start(t *testing.T, dir, force string) *harness {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "test.pid"), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
	n, err := New(Options{DataDir: dir, Driver: force, Log: slog.New(slog.NewTextHandler(t.Output(), nil))})
	if err != nil {
		t.Fatal(err)
	}
	n.crash = crashPolicy{delays: []time.Duration{50 * time.Millisecond, 50 * time.Millisecond}, stable: time.Hour}
	n.sleepMinute, n.queryEvery = time.Second, 100*time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	h := &harness{t: t, n: n, srv: httptest.NewServer(n.Handler()), stop: cancel, done: make(chan struct{})}
	go func() { defer close(h.done); n.Run(ctx) }()
	<-n.attached
	return h
}

// leave ends the node process, as far as games can tell.
func (h *harness) leave() {
	h.stop()
	<-h.done
	h.srv.CloseClientConnections()
	h.srv.Close()
	if err := h.n.Close(); err != nil {
		h.t.Error(err)
	}
}

// finish deletes all servers, so that no process outlives the test.
func (h *harness) finish() {
	for _, s := range h.n.list() {
		if code, body := h.call("DELETE", "/v1/servers/"+s.id, nil); code != http.StatusNoContent {
			h.t.Errorf("delete: %d %s", code, body)
		}
	}
	h.leave()
}

func (h *harness) call(method, path string, body any) (int, string) {
	h.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, h.srv.URL+path, bytes.NewReader(b))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(out)
}

func (h *harness) must(method, path string, body any) {
	h.t.Helper()
	if code, out := h.call(method, path, body); code/100 != 2 {
		h.t.Fatalf("%s %s: %d %s", method, path, code, out)
	}
}

func (h *harness) power(id, action string) {
	h.t.Helper()
	h.must("POST", "/v1/servers/"+id+"/power", api.PowerRequest{Action: action})
}

func (h *harness) say(id, text string) {
	h.t.Helper()
	h.must("POST", "/v1/servers/"+id+"/command", api.CommandRequest{Command: text})
}

func (h *harness) waitState(id, want string) nodeapi.ServerStatus {
	h.t.Helper()
	s, err := h.n.server(id)
	if err != nil {
		h.t.Fatal(err)
	}
	eventually(h.t, id+" to be "+want, func() bool { return s.status().State == want }, func() string {
		return s.status().State + "\n" + strings.Join(h.log(id), "\n")
	})
	return s.status()
}

func eventually(t *testing.T, what string, ok func() bool, detail func() string) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("waited too long for %s: %s", what, detail())
		}
	}
}

// log is the whole console history as "stream: text".
func (h *harness) log(id string) []string {
	var out []string
	for _, l := range shim.Tail(h.n.path("run", id, shim.LogFile), shim.Cursor{}, 1e6) {
		out = append(out, l.Stream+": "+l.Text)
	}
	return out
}

func (h *harness) waitLog(id, want string) {
	h.t.Helper()
	eventually(h.t, "console line "+want, func() bool { return slices.Contains(h.log(id), want) },
		func() string { return strings.Join(h.log(id), "\n") })
}

// create installs a server and leaves it offline.
func (h *harness) create(s nodeapi.ServerSpec) {
	h.t.Helper()
	h.must("PUT", "/v1/servers/"+s.ID, s)
	h.must("POST", "/v1/servers/"+s.ID+"/install", nodeapi.InstallRequest{})
	h.waitState(s.ID, offline)
}

// viewer collects a console websocket.
type viewer struct {
	mu     sync.Mutex
	frames []api.Frame
}

func (h *harness) view(id string) *viewer {
	h.t.Helper()
	c, _, err := websocket.Dial(h.t.Context(), h.srv.URL+"/v1/servers/"+id+"/console", nil)
	if err != nil {
		h.t.Fatal(err)
	}
	c.SetReadLimit(-1)
	v := &viewer{}
	go func() {
		defer c.CloseNow()
		for {
			_, b, err := c.Read(context.Background())
			if err != nil {
				return
			}
			var f api.Frame
			if err := json.Unmarshal(b, &f); err != nil {
				h.t.Error(err)
			}
			v.mu.Lock()
			v.frames = append(v.frames, f)
			v.mu.Unlock()
		}
	}()
	return v
}

func (v *viewer) lines() (out []api.ConsoleLine) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, f := range v.frames {
		out = append(out, f.Lines...)
	}
	return out
}

func (v *viewer) states() (out []string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, f := range v.frames {
		if f.State != "" {
			out = append(out, f.State)
		}
	}
	return out
}

func has(lines []api.ConsoleLine, text string) bool {
	return slices.ContainsFunc(lines, func(l api.ConsoleLine) bool { return l.Text == text })
}

// onEveryDriver runs a test with the driver chosen for this machine and with
// the fallback that works everywhere.
func onEveryDriver(t *testing.T, fn func(t *testing.T, force string)) {
	d, err := driver.Detect(t.Context(), driver.Options{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range slices.Compact([]string{d.Name, driver.Process}) {
		t.Run(name, func(t *testing.T) { t.Parallel(); fn(t, name) })
	}
}

// Unit names are global on the machine, so ids must be unique.
var idBase = fmt.Sprintf("t%x", time.Now().UnixNano()&0xffffff)

func newID(name string) string {
	idMu.Lock()
	defer idMu.Unlock()
	idCount++
	return fmt.Sprintf("%s-%d-%s", idBase, idCount, name)
}

var (
	idMu    sync.Mutex
	idCount int
)

func TestLifecycle(t *testing.T) {
	onEveryDriver(t, func(t *testing.T, force string) {
		h := start(t, t.TempDir(), force)
		defer h.finish()
		id := newID("life")
		sp := spec(id, fakeGame)
		h.must("PUT", "/v1/servers/"+id, sp)
		if code, out := h.call("POST", "/v1/servers/"+id+"/power", api.PowerRequest{Action: "start"}); code != 409 {
			t.Errorf("start before install: %d %s", code, out)
		}
		v := h.view(id)
		h.must("POST", "/v1/servers/"+id+"/install", nodeapi.InstallRequest{StartAfter: true})
		h.waitState(id, running)
		h.waitLog(id, "out: installer done")
		h.waitLog(id, fmt.Sprintf("out: booting as Test %s on 21001", id))
		if b, _ := os.ReadFile(h.n.path("volumes", id, "marker")); string(b) != "installed\n" {
			t.Errorf("marker is %q", b)
		}

		h.say(id, "hello")
		h.waitLog(id, "in: hello")
		h.waitLog(id, "out: you said hello")
		if code, _ := h.call("POST", "/v1/servers/"+id+"/power", api.PowerRequest{Action: "start"}); code != 409 {
			t.Errorf("start while running: %d", code)
		}

		h.power(id, "restart")
		eventually(t, "a second boot", func() bool {
			n := 0
			for _, l := range h.log(id) {
				if strings.HasPrefix(l, "out: booting") {
					n++
				}
			}
			return n == 2
		}, func() string { return strings.Join(h.log(id), "\n") })
		h.waitState(id, running)

		h.power(id, "stop")
		h.waitState(id, offline)
		h.waitLog(id, "out: saving")
		h.waitLog(id, "sys: Stopped.")
		if code, _ := h.call("POST", "/v1/servers/"+id+"/command", api.CommandRequest{Command: "x"}); code != 409 {
			t.Errorf("command while offline: %d", code)
		}

		eventually(t, "the viewer", func() bool { l := v.lines(); return len(l) == len(h.log(id)) },
			func() string { return fmt.Sprintf("viewer has %d lines, log %d", len(v.lines()), len(h.log(id))) })
		var last shim.Cursor
		for _, l := range v.lines() {
			if c := shim.CursorOf(l); !last.Less(c) {
				t.Errorf("line %v after %v", c, last)
			} else {
				last = c
			}
		}
		want := []string{offline, installing, starting, running, stopping, starting, running, stopping, offline}
		got, i := v.states(), 0 // one that lasted an instant may be skipped, the order may not change
		for _, s := range got {
			for i < len(want) && want[i] != s {
				i++
			}
		}
		if i >= len(want) || got[len(got)-1] != offline {
			t.Errorf("states %v do not follow %v", got, want)
		}
	})
}

func TestStopEscalatesToKill(t *testing.T) {
	onEveryDriver(t, func(t *testing.T, force string) {
		h := start(t, t.TempDir(), force)
		defer h.finish()
		id := newID("stubborn")
		sp := spec(id, `trap '' INT TERM; (trap '' INT TERM; while :; do sleep 0.1; done) & echo "Done ("; while :; do sleep 0.1; done`)
		sp.Template.Stop = template.Stop{Signal: "SIGINT", TimeoutSeconds: 1}
		h.create(sp)
		h.power(id, "start")
		h.waitState(id, running)
		began := time.Now()
		h.power(id, "stop")
		h.waitState(id, stopping)
		h.waitState(id, offline)
		if d := time.Since(began); d < 900*time.Millisecond {
			t.Errorf("killed after only %s", d)
		}
		h.waitLog(id, "sys: Did not stop within 1s, killing it.")

		h.power(id, "start")
		h.waitState(id, running)
		h.power(id, "kill")
		h.waitState(id, offline)
		if n := strings.Count(strings.Join(h.log(id), "\n"), "Did not stop within"); n != 1 {
			t.Errorf("kill should not wait for a graceful stop, %d of them timed out", n)
		}
	})
}

// A client that does not read keeps the old shim alive for a moment after its
// game ended. It must not take the socket of the next one with it.
func TestQuickRestartWithAHangingClient(t *testing.T) {
	onEveryDriver(t, func(t *testing.T, force string) {
		h := start(t, t.TempDir(), force)
		defer h.finish()
		id := newID("hanging")
		h.create(spec(id, fakeGame))
		h.power(id, "start")
		h.waitState(id, running)
		s, _ := h.n.server(id)
		dir, err := os.Open(s.runDir())
		if err != nil {
			t.Fatal(err)
		}
		defer dir.Close()
		c, err := net.Dial("unix", fmt.Sprintf("/proc/self/fd/%d/shim.sock", dir.Fd()))
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close() // connected, but never asks for anything
		time.Sleep(50 * time.Millisecond)
		h.power(id, "kill")
		h.waitState(id, offline)
		h.power(id, "start")
		h.waitState(id, running)
		time.Sleep(2500 * time.Millisecond) // the old shim's patience is over
		h.say(id, "still there?")
		h.waitLog(id, "out: you said still there?")
	})
}

func TestStopSignalReachesWrappedPrograms(t *testing.T) {
	onEveryDriver(t, func(t *testing.T, force string) {
		h := start(t, t.TempDir(), force)
		defer h.finish()
		id := newID("signal")
		sp := spec(id, `sh -c 'trap "echo got it; exit 0" INT; echo "Done ("; while :; do sleep 0.05; done'; echo wrapper ends`)
		sp.Template.Stop = template.Stop{Signal: "SIGINT", TimeoutSeconds: 5}
		h.create(sp)
		h.power(id, "start")
		h.waitState(id, running)
		h.power(id, "stop")
		h.waitState(id, offline)
		h.waitLog(id, "out: got it")
	})
}

func TestCrashRestart(t *testing.T) {
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("crash")
	sp := spec(id, `echo "Done ("; exit 7`)
	sp.CrashRestart = true
	h.create(sp)
	h.power(id, "start")
	h.waitLog(id, "sys: It crashed 3 times in a row and will not be restarted again. Fix the cause, then start it.")
	h.waitState(id, crashed)
	h.waitLog(id, "sys: The server ended by itself (exit code 7).")
	boots := 0
	for _, l := range h.log(id) {
		if l == "out: Done (" {
			boots++
		}
	}
	if boots != 3 {
		t.Errorf("%d boots", boots)
	}

	// The stop command typed on the console is a stop, not a crash.
	sp.Start = fakeGame
	h.must("PUT", "/v1/servers/"+id, sp)
	h.power(id, "start")
	h.waitState(id, running)
	h.say(id, "stop")
	h.waitState(id, offline)

	// A pending restart can be cancelled.
	h.n.crash.delays = []time.Duration{time.Hour}
	h.power(id, "start")
	h.waitState(id, running)
	h.say(id, "crash")
	if at := h.waitState(id, crashed).RestartAt; at == nil || time.Until(*at) < 50*time.Minute {
		t.Errorf("restart at %v", at)
	}
	h.power(id, "stop")
	if at := h.waitState(id, offline).RestartAt; at != nil {
		t.Errorf("restart at %v", at)
	}
}

// A server that moved here from a machine with another processor.
func TestWrongProcessorIsNotTriedAgain(t *testing.T) {
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("arch")
	sp := spec(id, "exec ./game") // an ELF file for a machine that does not exist
	sp.Template.Install.Script = `{ printf '\177ELF\2\1\1\0\0\0\0\0\0\0\0\0\2\0\376\376\1\0\0\0'; head -c 200 /dev/zero; } > game; chmod +x game`
	sp.CrashRestart = true
	h.create(sp)
	h.power(id, "start")
	h.waitLog(id, "sys: The game's program is made for another kind of processor, this machine has "+runtime.GOARCH+
		". It probably came from another node. Reinstall the server to get the right one; keep its files.")
	if st := h.waitState(id, crashed); st.RestartAt != nil {
		t.Errorf("restart at %v", st.RestartAt)
	}
}

// What a stopped server is doing and how much it holds must be known to a
// panel that connects later.
func TestStatusOfStoppedServer(t *testing.T) {
	dir := t.TempDir()
	h := start(t, dir, "")
	id := newID("rest")
	sp := spec(id, fakeGame)
	sp.Template.Install.Script = "head -c 3000000 /dev/zero > world"
	h.create(sp)
	disk := func() int {
		s, _ := h.n.server(id)
		if st := s.status().Stats; st != nil && st.CPUPercent == 0 && st.Processes == 0 {
			return st.DiskMB
		}
		return -1
	}
	eventually(t, "the disk usage", func() bool { return disk() == 2 }, func() string { return fmt.Sprint(disk()) })

	release, err := h.n.Lock(id, "restore")
	if err != nil {
		t.Fatal(err)
	}
	if busy := h.waitState(id, offline).Busy; busy != "restore" {
		t.Errorf("busy with %q", busy)
	}
	if code, body := h.call("POST", "/v1/servers/"+id+"/power", api.PowerRequest{Action: "start"}); code != 409 || !strings.Contains(body, "being restored") {
		t.Error(code, body)
	}
	release()
	if busy := h.waitState(id, offline).Busy; busy != "" {
		t.Errorf("still busy with %q", busy)
	}

	h.leave()
	h = start(t, dir, "")
	defer h.finish()
	if disk() != 2 {
		t.Errorf("after a restart of the node: %d MB", disk())
	}
}

// Exit code 0 is a wish, unless the server never got to run.
func TestExitWithoutBeingAsked(t *testing.T) {
	dir := t.TempDir()
	h := start(t, dir, "")
	ingame, early, away := newID("ingame"), newID("early"), newID("away")
	for id, script := range map[string]string{
		ingame: `echo "Done ("; read -r x; echo "op typed /stop"; exit 0`,
		early:  `echo "no licence, bye"; exit 0`,
		away:   `echo "Done ("; read -r x; exit 0`,
	} {
		sp := spec(id, script)
		sp.CrashRestart = true
		h.create(sp)
		h.power(id, "start")
	}

	h.waitState(ingame, running)
	h.say(ingame, "x")
	h.waitState(ingame, offline)
	h.waitLog(ingame, "sys: The game stopped itself.")

	h.waitLog(early, "sys: The server ended before it was ready (exit code 0).")
	h.waitLog(early, "sys: It crashed 3 times in a row and will not be restarted again. Fix the cause, then start it.")
	h.waitState(early, crashed)

	// The same holds when the node learns of it later.
	h.waitState(away, running)
	s, _ := h.n.server(away)
	h.leave()
	if err := shim.Do(t.Context(), s.runDir(), shim.Request{Op: "command", Text: "x"}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the shim to end", func() bool { return shim.PID(s.runDir()) == 0 }, func() string { return "" })
	h = start(t, dir, "")
	defer h.finish()
	h.waitState(away, offline)
	for _, id := range []string{ingame, away} { // not even after a reboot
		s, _ := h.n.server(id)
		s.mu.Lock()
		if s.saved.Wanted || s.saved.Retry {
			t.Errorf("%s would be started again: %+v", id, s.saved)
		}
		s.mu.Unlock()
	}
	if n := strings.Count(strings.Join(h.log(ingame), "\n"), "sys: Starting"); n != 1 {
		t.Errorf("started %d times", n)
	}
}

func TestNodeRestartKeepsGames(t *testing.T) {
	onEveryDriver(t, func(t *testing.T, force string) {
		dir := t.TempDir()
		h := start(t, dir, force)
		id := newID("keep")
		sp := spec(id, fakeGame)
		sp.CrashRestart = true
		h.create(sp)
		h.power(id, "start")
		h.waitState(id, running)
		h.say(id, "count")
		h.waitLog(id, "out: n20")
		h.leave() // in the middle of the counting

		time.Sleep(300 * time.Millisecond)
		h = start(t, dir, force)
		v := h.view(id)
		if st := h.waitState(id, running); st.RestartNeeded {
			t.Error("nothing changed, yet a restart is needed")
		}
		h.waitLog(id, "out: n300")
		eventually(t, "n300 at the viewer", func() bool { return has(v.lines(), "n300") }, func() string { return "" })
		var seen []string
		for _, l := range v.lines() {
			if strings.HasPrefix(l.Text, "n") {
				seen = append(seen, l.Text)
			}
		}
		for i := range 300 {
			if i >= len(seen) || seen[i] != fmt.Sprintf("n%d", i+1) {
				t.Fatalf("line %d is wrong; got %d lines", i+1, len(seen))
			}
		}
		if len(seen) != 300 {
			t.Errorf("%d lines", len(seen))
		}

		sp.Limits.MemoryMB = 256
		h.must("PUT", "/v1/servers/"+id, sp)
		if s, _ := h.n.server(id); !s.status().RestartNeeded {
			t.Error("a changed limit needs a restart")
		}

		// It ends while nobody watches: once on request, once by itself.
		s, _ := h.n.server(id)
		run := s.runDir()
		h.leave()
		if err := shim.Do(t.Context(), run, shim.Request{Op: "command", Text: "crash"}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(300 * time.Millisecond)
		h = start(t, dir, force)
		h.waitState(id, running) // crash restart, late but done
		h.leave()
		if err := shim.Do(t.Context(), run, shim.Request{Op: "stop"}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(300 * time.Millisecond)
		h = start(t, dir, force)
		defer h.finish()
		h.waitState(id, offline)
	})
}

// A new boot id is what a rebooted machine looks like to the node.
func TestAutostartAfterBoot(t *testing.T) {
	dir := t.TempDir()
	h := start(t, dir, "")
	wanted, manual, stopped := newID("wanted"), newID("manual"), newID("stopped")
	for _, id := range []string{wanted, manual, stopped} {
		sp := spec(id, fakeGame)
		sp.AutoStart = id != manual
		h.create(sp)
		h.power(id, "start")
		h.waitState(id, running)
	}
	h.power(stopped, "stop")
	h.waitState(stopped, offline)
	h.leave()
	for _, id := range []string{wanted, manual, stopped} {
		run := filepath.Join(dir, "node/run", id)
		shim.Do(t.Context(), run, shim.Request{Op: "kill"}) // the power is cut ...
		eventually(t, "the shim to end", func() bool {
			_, err := os.Stat(filepath.Join(run, "shim.sock"))
			return err != nil
		}, func() string { return "" })
		os.Remove(filepath.Join(run, "exit.json")) // ... so nothing was recorded
		state := filepath.Join(dir, "node/servers", id, "state.json")
		var sv saved
		if err := readJSON(state, &sv); err != nil {
			t.Fatal(err)
		}
		sv.Boot = "another boot"
		writeJSONFile(state, sv)
	}
	h = start(t, dir, "")
	defer h.finish()
	h.waitState(wanted, running)
	h.waitState(manual, offline)
	h.waitState(stopped, offline)
}

func TestInstall(t *testing.T) {
	dir := t.TempDir()
	h := start(t, dir, "")
	id := newID("install")
	sp := spec(id, fakeGame)
	sp.Template.Install.Script = `echo working; read -r x || echo "no input"; false; echo never`
	h.must("PUT", "/v1/servers/"+id, sp)
	h.must("POST", "/v1/servers/"+id+"/install", nodeapi.InstallRequest{StartAfter: true})
	if st := h.waitState(id, installFailed); st.InstallError != "The install script failed (exit code 1): no input" {
		t.Errorf("error is %q", st.InstallError)
	}

	// It goes on while the node restarts, wipes, and starts afterwards.
	os.WriteFile(h.n.path("volumes", id, "old"), nil, 0o600)
	locked := h.n.path("volumes", id, "locked/inner")
	os.MkdirAll(locked, 0o700)
	os.WriteFile(filepath.Join(locked, "f"), nil, 0o600)
	os.Chmod(locked, 0)
	os.Chmod(filepath.Dir(locked), 0o500)
	sp.Template.Install.Script = `ls -A; echo begun; sleep 0.7; echo "$SERVER_ID" > made; echo ended`
	h.must("PUT", "/v1/servers/"+id, sp)
	h.must("POST", "/v1/servers/"+id+"/install", nodeapi.InstallRequest{Wipe: true, StartAfter: true})
	h.waitLog(id, "out: begun")
	h.leave()
	h = start(t, dir, "")
	defer h.finish()
	v := h.view(id)
	h.waitState(id, running)
	if b, _ := os.ReadFile(h.n.path("volumes", id, "made")); string(b) != id+"\n" {
		t.Errorf("made is %q", b)
	}
	if h.waitLog(id, "out: ended"); slices.Contains(h.log(id), "out: old") {
		t.Error("the wipe left files")
	}
	kinds := map[string]bool{}
	eventually(t, "the viewer", func() bool { return has(v.lines(), "ended") }, func() string { return "" })
	v.mu.Lock()
	for _, f := range v.frames {
		if has(f.Lines, "ended") {
			kinds[f.Type] = true
		}
	}
	v.mu.Unlock()
	if !kinds["install"] {
		t.Errorf("install output came as %v", kinds)
	}

	h.power(id, "stop")
	h.waitState(id, offline)
	sp.Template.Install.Script = `sleep 100`
	h.must("PUT", "/v1/servers/"+id, sp)
	h.must("POST", "/v1/servers/"+id+"/install", nodeapi.InstallRequest{})
	h.power(id, "kill")
	if st := h.waitState(id, installFailed); st.InstallError != "The installation was cancelled." {
		t.Errorf("error is %q", st.InstallError)
	}
}

// A node that died before it launched the shim left only a note about it.
func TestInterruptedPreparationIsRepeated(t *testing.T) {
	dir := t.TempDir()
	h := start(t, dir, "")
	install, run := newID("install"), newID("run")
	for id, op := range map[string]operation{
		install: {Kind: shim.KindInstall, Run: 1, Start: true},
		run:     {Kind: shim.KindRun, Run: 1},
	} {
		h.create(spec(id, fakeGame))
		s, _ := h.n.server(id)
		s.mu.Lock()
		s.saved.Op, s.saved.Wanted = &op, true
		s.save()
		s.saved.Op = nil
		s.mu.Unlock()
	}
	h.leave()
	h = start(t, dir, "")
	defer h.finish()
	h.waitState(install, running)
	h.waitState(run, running)
}

// gameEnv is the whole environment of a game without variables of its own; the
// shell adds OLDPWD and _.
var gameEnv = []string{"SERVER_ID", "SERVER_NAME", "BIND_IP", "MEMORY_MB", "CPU_PERCENT", "DISK_MB", "PORT", "PORT_GAME",
	"HOME", "USER", "LOGNAME", "SHELL", "PWD", "LANG", "TERM", "PATH", "OLDPWD", "_"}

// forbiddenCalls asks the kernel for things no game needs; harmless when
// granted. Threads and processes must keep working next to it.
const forbiddenCalls = `
import ctypes, os, platform, subprocess, threading
libc = ctypes.CDLL(None, use_errno=True)
x86 = platform.machine() == "x86_64"
for name, nr, args in [
    ("keyctl", 250 if x86 else 219, (0, -4, 0)),
    ("bpf", 321 if x86 else 280, (0, 0, 0)),
    ("userfaultfd", 323 if x86 else 282, (1,)),
    ("io_uring_setup", 425, (0, 0)),
    ("unshare", 272 if x86 else 97, (0x10000000,)),
]:
    ctypes.set_errno(0)
    if libc.syscall(nr, *args) >= 0 or ctypes.get_errno() != 1:
        print("LEAK", name, os.strerror(ctypes.get_errno()))
for fd in os.listdir("/proc/1/fd") + os.listdir("/proc/self/fd"):
    for p in "1", "self":
        link = f"/proc/{p}/fd/{fd}"
        if os.path.islink(link) and "memfd" in os.readlink(link):
            print("LEAK a file of the sandbox:", link)
t = threading.Thread(target=lambda: subprocess.run(["true"], check=True))
t.start(); t.join()
print("calls checked")
`

func TestSandbox(t *testing.T) {
	onEveryDriver(t, func(t *testing.T, force string) {
		dir := t.TempDir()
		h := start(t, dir, force)
		defer h.finish()
		if h.n.drv.Isolation == driver.None {
			t.Skip("no isolation on this machine:", h.n.info.Warnings)
		}
		victim, id := newID("victim"), newID("thief")
		h.create(spec(victim, fakeGame))
		h.power(victim, "start")
		h.waitState(victim, running)
		home, _ := os.UserHomeDir()
		secret := filepath.Join(dir, "panel.key")
		if err := os.WriteFile(secret, []byte("secret"), 0o644); err != nil {
			t.Fatal(err)
		}
		// Abstract sockets of the host, such as a desktop's X server.
		ln, err := net.Listen("unix", "@"+dir)
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		tryAbstract := "try"
		if !h.n.drv.ScopeSockets { // before Linux 6.12
			tryAbstract = ":"
		}
		sp := spec(id, fmt.Sprintf(`
			try() { if "$@" >/dev/null 2>&1; then echo "LEAK $*"; else echo "denied"; fi; }
			try cat %[1]s/panel.key
			try ls %[1]s
			try ls %[2]s
			try ls %[1]s/node/volumes/%[3]s
			try cat %[1]s/node/run/%[3]s/shim.json
			try test -S %[1]s/node/run/%[4]s/shim.sock
			try test -S %[1]s/node/run/%[3]s/shim.sock
			try ls /run/user
			try ls /root
			try cat /etc/shadow
			try cat /etc/fstab
			try touch /usr/x
			try touch /etc/x
			try touch /home/x
			try touch /home/runtimes/x
			try kill -0 %[5]d
			try grep -r %[3]s /proc/1/environ
			try ls /etc/gapura
			try ls /srv /var/lib
			python3 -c '%[7]s'
			cat /proc/self/environ | tr '\0' '\n' | sort | while IFS= read -r l; do echo "env $l"; done
			%[6]s python3 -c 'import socket; socket.socket(socket.AF_UNIX).connect("\0%[1]s")'
			ls /proc | grep -c '^[0-9]' | { read n; [ "$n" -lt 10 ] && echo "few processes" || echo "LEAK $n processes"; }
			grep -q '^NoNewPrivs:.*1' /proc/self/status && echo "no new privs" || echo "LEAK privs"
			grep -q '^CapEff:.*0000000000000000' /proc/self/status && echo "no caps" || echo "LEAK caps"
			echo mine > file && echo "home is $HOME, $(cat file), $(pwd)"
			echo x > /tmp/ok && echo "tmp works"
			python3 -c 'import os; print("java home", os.path.expanduser("~game"))' || echo "java home /home/container"
			echo "Done ("; sleep 100`, dir, home, victim, id, os.Getpid(), tryAbstract, forbiddenCalls))
		h.create(sp)
		h.power(id, "start")
		h.waitState(id, running)
		log := h.log(id)
		for _, l := range log {
			if strings.Contains(l, "LEAK") {
				t.Error(l)
			}
		}
		for _, l := range log {
			if env, ok := strings.CutPrefix(l, "out: env "); ok {
				if key, _, _ := strings.Cut(env, "="); !slices.Contains(gameEnv, key) {
					t.Errorf("%s comes from the host", env)
				}
			}
		}
		for _, want := range []string{"calls checked", "few processes", "no new privs", "no caps", "home is /home/container, mine, /home/container", "tmp works", "java home /home/container"} {
			if !slices.Contains(log, "out: "+want) {
				t.Errorf("missing %q in\n%s", want, strings.Join(log, "\n"))
			}
		}
		if b, _ := os.ReadFile(h.n.path("volumes", id, "file")); string(b) != "mine\n" {
			t.Errorf("file is %q", b)
		}
	})
}

// Bubblewrap starts outside of the sandbox, so what a template or a user puts
// in the environment must not change how it starts: this would load a file of
// the game with the rights of the node.
func TestEnvironmentReachesOnlyTheGame(t *testing.T) {
	h := start(t, t.TempDir(), "")
	defer h.finish()
	if h.n.drv.Isolation != driver.Sandbox {
		t.Skip("no bubblewrap here")
	}
	id := newID("env")
	sp := spec(id, `echo "secret is $SECRET"; tr '\0' ' ' < /proc/1/cmdline; echo; echo "Done ("; cat`)
	library := h.n.path("volumes", id, "library.so")
	sp.Template.Env = map[string]string{"LD_PRELOAD": library, "SECRET": "a = b\nc"}
	h.create(sp)
	if err := os.WriteFile(library, []byte("not a library, which the linker complains about"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.power(id, "start")
	h.waitState(id, running)
	h.waitLog(id, "out: secret is a = b")
	log := strings.Join(h.log(id), "\n")
	// The path does not exist in the sandbox, where the linker says so instead.
	if strings.Contains(log, "file too short") || strings.Contains(log, "invalid ELF header") {
		t.Errorf("a program outside of the sandbox tried to load it:\n%s", log)
	}
	if strings.Contains(log, "SECRET a = b") {
		t.Errorf("the environment is on a command line:\n%s", log)
	}
}

func TestLimitsAndStats(t *testing.T) {
	h := start(t, t.TempDir(), "")
	defer h.finish()
	if !h.n.drv.OwnCgroup() {
		t.Skip("limits need systemd")
	}
	id := newID("limits")
	sp := spec(id, `echo "Done ("; read -r x; x=$(head -c 300M /dev/zero | tr '\0' x)`)
	sp.Limits = template.Limits{MemoryMB: 128, CPUPercent: 50}
	h.create(sp)
	h.power(id, "start")
	h.waitState(id, running)
	s, _ := h.n.server(id)
	s.mu.Lock()
	cgroup, shimPID := s.up.Cgroup, s.up.PID
	s.mu.Unlock()
	oomScore := func(pid int) int {
		b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/oom_score_adj", pid))
		n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		return n
	}
	games := shim.Descendants(shimPID)
	for _, pid := range games {
		if oomScore(pid) <= oomScore(shimPID) {
			t.Errorf("process %d is as safe from the OOM killer as the shim: %d", pid, oomScore(pid))
		}
	}
	if len(games) == 0 {
		t.Error("the game has no processes")
	}
	for file, want := range map[string]string{"memory.max": "201326592", "cpu.max": "50000 100000", "pids.max": "2048"} {
		if b, _ := os.ReadFile(filepath.Join(cgroup, file)); strings.TrimSpace(string(b)) != want {
			t.Errorf("%s is %q, want %q", file, b, want)
		}
	}

	res, err := http.Get(h.srv.URL + "/v1/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	dec := json.NewDecoder(res.Body)
	for seen := map[string]bool{}; !seen["state"] || !seen["stats"] || !seen["node"]; {
		var e nodeapi.Event
		if err := dec.Decode(&e); err != nil {
			t.Fatal(err)
		}
		seen[e.Type] = true
		if e.Type == "stats" && (e.Stats.MemoryMB > 192 || e.Stats.Processes < 1) {
			t.Errorf("stats are %+v", e.Stats)
		}
		if e.Type == "node" && e.NodeStats.MemoryUsedMB == 0 {
			t.Errorf("node stats are %+v", e.NodeStats)
		}
	}

	h.say(id, "eat")
	h.waitState(id, crashed)
	h.waitLog(id, "sys: Killed by the system: it needed more than its memory limit of 128 MB.")
}

func TestCPUPercent(t *testing.T) {
	onEveryDriver(t, func(t *testing.T, force string) {
		dir := t.TempDir()
		h := start(t, dir, force)
		id := newID("busy")
		sp := spec(id, `echo "Done ("; while :; do :; done`)
		sp.Limits.CPUPercent = 50
		h.create(sp)
		h.power(id, "start")
		h.waitState(id, running)

		// counted is the CPU time according to systemd, or to the scheduler
		// where there is no unit.
		counted := func() time.Duration {
			t.Helper()
			if force == driver.User {
				out, err := exec.Command("systemctl", "--user", "show", "--value", "-p", "CPUUsageNSec", driver.UnitName(id)).Output()
				ns, err2 := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
				if err != nil || err2 != nil {
					t.Fatal(err, err2)
				}
				return time.Duration(ns)
			}
			s, _ := h.n.server(id)
			s.mu.Lock()
			pid := s.up.PID
			s.mu.Unlock()
			var sum time.Duration
			for _, p := range shim.Descendants(pid) {
				b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/schedstat", p))
				ns, _ := strconv.ParseInt(strings.Fields(string(b) + " 0")[0], 10, 64)
				sum += time.Duration(ns)
			}
			return sum
		}
		check := func(when string) {
			t.Helper()
			events, cancel := h.n.events.subscribe()
			defer cancel()
			var got []float64
			var before time.Duration
			var began time.Time
			for e := range events {
				if e.Type != "stats" {
					continue
				}
				if got = append(got, e.Stats.CPUPercent); len(got) == 1 {
					before, began = counted(), time.Now()
				}
				if len(got) == 3 {
					break
				}
			}
			want := 100 * float64(counted()-before) / float64(time.Since(began))
			mean := (got[1] + got[2]) / 2
			t.Logf("%s: samples %v, counted %.1f", when, got, want)
			if got[0] < 5 { // an average since the start, not zero
				t.Errorf("%s: the first sample is %.1f%%", when, got[0])
			}
			if want < 5 || mean < want*0.7 || mean > want*1.3 {
				t.Errorf("%s: %.1f%% reported, %.1f%% counted", when, mean, want)
			}
		}
		check("after the start")
		h.leave()
		h = start(t, dir, force)
		defer h.finish()
		h.waitState(id, running)
		check("after a node restart")
	})
}

func TestLockIsFreeAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	f, err := lockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockFile(path); err == nil {
		t.Fatal("locked twice")
	}
	// What a child has between fork and exec.
	child, err := unix.Dup(int(f.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(child)
	if err := unlockFile(f); err != nil {
		t.Fatal(err)
	}
	if f, err = lockFile(path); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestDiskLimitRefusesStart(t *testing.T) {
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("disk")
	sp := spec(id, fakeGame)
	sp.Limits.DiskMB = 1
	h.create(sp)
	os.WriteFile(h.n.path("volumes", id, "big"), bytes.Repeat([]byte("x"), 3<<20), 0o600)
	h.power(id, "start")
	h.waitState(id, crashed)
	h.waitLog(id, "sys: The disk limit is reached: 3 of 1 MB used. Delete files or raise the limit, then start again.")
	os.Remove(h.n.path("volumes", id, "big"))
	h.power(id, "start")
	h.waitState(id, running)
}

func TestConfigFilesAndEnvironment(t *testing.T) {
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("config")
	sp := spec(id, `cat server.properties; echo "$GREETING {{MOTD}} $MEMORY_MB $PORT_GAME"; echo "Done ("; cat`)
	sp.Variables = map[string]string{"MOTD": "hi"}
	sp.Template.Variables = []template.Variable{{Key: "MOTD", Name: "Motd", Type: "string", Default: "none"}}
	sp.Template.Env = map[string]string{"GREETING": "well {{MOTD}}"}
	sp.Template.Files = []template.ConfigFile{{Path: "server.properties", Format: "properties", Create: true, Set: map[string]string{"server-port": "{{PORT}}"}}}
	h.create(sp)
	h.power(id, "start")
	h.waitState(id, running)
	h.waitLog(id, "out: server-port=21001")
	h.waitLog(id, "out: well hi hi 128 21001")
}

func TestTerminal(t *testing.T) {
	onEveryDriver(t, func(t *testing.T, force string) {
		h := start(t, t.TempDir(), force)
		defer h.finish()
		id := newID("tty")
		sp := spec(id, `test -t 0 && test -t 1 && echo "a terminal"; echo "Done ("; printf 'name> '; read -r x; echo "hello $x"; read -r x`)
		sp.Template.TTY = true
		h.create(sp)
		h.power(id, "start")
		h.waitState(id, running)
		h.waitLog(id, "out: a terminal")
		h.waitLog(id, "out: name> ") // a prompt has no newline
		h.say(id, "bob")
		h.waitLog(id, "out: hello bob")
		if slices.Contains(h.log(id), "out: bob") {
			t.Error("the terminal echoed the command")
		}
	})
}

func TestLockSyncAndErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "node/run"), 0o755); err != nil { // as a careless copy leaves it
		t.Fatal(err)
	}
	h := start(t, dir, "")
	defer h.finish()
	if _, err := New(Options{DataDir: dir}); err == nil {
		t.Error("two nodes on one directory")
	}
	for _, p := range []string{"servers", "run", "backups"} {
		if info, err := os.Stat(h.n.path(p)); err != nil || info.Mode().Perm() != 0o700 {
			t.Errorf("%s is open to others: %v %v", p, info.Mode(), err)
		}
	}
	a, b := newID("a"), newID("b")
	h.create(spec(a, fakeGame))
	h.must("PUT", "/v1/servers/"+b, spec(b, fakeGame))
	for _, id := range []string{"..", ".hidden", "a/b", "-x"} {
		if _, err := h.n.put(spec(id, "x")); err == nil {
			t.Errorf("id %q was accepted", id)
		}
	}
	for what, change := range map[string]func(*nodeapi.ServerSpec){
		"negative memory": func(s *nodeapi.ServerSpec) { s.Limits.MemoryMB = -1 },
		"negative CPU":    func(s *nodeapi.ServerSpec) { s.Limits.CPUPercent = -1 },
		"endless disk":    func(s *nodeapi.ServerSpec) { s.Limits.DiskMB = 1 << 43 },
		"port":            func(s *nodeapi.ServerSpec) { s.Ports[0].Port = 70000 },
		"port name":       func(s *nodeapi.ServerSpec) { s.Ports[0].Name = "a=b" },
		"variable name":   func(s *nodeapi.ServerSpec) { s.Variables = map[string]string{"A=B": "x"} },
	} {
		s := spec(a, fakeGame)
		change(&s)
		if _, err := h.n.put(s); err == nil {
			t.Errorf("a bad %s was accepted", what)
		}
	}
	_, out := h.call("POST", "/v1/sync", nodeapi.SyncRequest{Servers: []nodeapi.ServerSpec{spec(a, fakeGame)}})
	var sync nodeapi.SyncResponse
	json.Unmarshal([]byte(out), &sync)
	if len(sync.Servers) != 1 || sync.Servers[0].ID != a || !slices.Equal(sync.Unknown, []string{b}) {
		t.Errorf("sync says %s", out)
	}

	release, err := h.n.Lock(a, "a backup is being restored")
	if err != nil {
		t.Fatal(err)
	}
	code, out := h.call("POST", "/v1/servers/"+a+"/power", api.PowerRequest{Action: "start"})
	if code != 409 || !strings.Contains(out, "a backup is being restored") {
		t.Errorf("start while locked: %d %s", code, out)
	}
	release()
	h.power(a, "start")
	if _, err := h.n.Lock(a, "x"); err == nil {
		t.Error("locked a running server")
	}
	suspended := spec(a, fakeGame)
	suspended.Suspended = true
	h.must("PUT", "/v1/servers/"+a, suspended)
	h.waitState(a, offline)
	if code, _ := h.call("POST", "/v1/servers/"+a+"/power", api.PowerRequest{Action: "start"}); code != 409 {
		t.Errorf("start while suspended: %d", code)
	}
	if code, out := h.call("POST", "/v1/servers/nope/power", nil); code != 404 || !strings.Contains(out, "not_found") {
		t.Errorf("unknown server: %d %s", code, out)
	}
	h.must("DELETE", "/v1/servers/"+b, nil)
	for _, p := range []string{"servers", "volumes", "run"} {
		if _, err := os.Stat(h.n.path(p, b)); err == nil {
			t.Errorf("%s/%s still exists", p, b)
		}
	}
}

// What happens at shutdown and logout: systemd stops the unit, not the node.
func TestShutdownIsGraceful(t *testing.T) {
	dir := t.TempDir()
	h := start(t, dir, "")
	if h.n.drv.Name != driver.User {
		h.finish()
		t.Skip("needs the systemd-user driver")
	}
	id := newID("shutdown")
	h.create(spec(id, fakeGame))
	h.power(id, "start")
	h.waitState(id, running)
	if out, err := exec.Command("systemctl", "--user", "stop", driver.UnitName(id)).CombinedOutput(); err != nil {
		t.Fatalf("%s: %s", err, out)
	}
	h.waitState(id, offline)
	h.waitLog(id, "out: saving")
	h.leave()
	h = start(t, dir, "") // the next login
	defer h.finish()
	h.waitState(id, running)
}

// The volume services are mounted and work on the same directory.
func TestVolumeServices(t *testing.T) {
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("volume")
	h.create(spec(id, fakeGame))
	events, cancel := h.n.events.subscribe()
	defer cancel()
	base := "/v1/servers/" + id
	if code, out := h.call("GET", base+"/files?path=/", nil); code != 200 || !strings.Contains(out, `"marker"`) {
		t.Errorf("files: %d %s", code, out)
	}
	h.must("POST", base+"/backups", nodeapi.BackupRequest{BackupID: "b1"})
	for e := range events {
		if e.Type == "backup" {
			if !e.Backup.OK || e.Backup.SizeBytes == 0 {
				t.Errorf("backup: %+v", e.Backup)
			}
			break
		}
	}

	c, _, err := websocket.Dial(t.Context(), h.srv.URL+base+"/sftp?read_only=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	conn := websocket.NetConn(t.Context(), c, websocket.MessageBinary)
	client, err := sftp.NewClientPipe(conn, conn)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	f, err := client.Open("/marker")
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(f); string(b) != "installed\n" {
		t.Errorf("sftp read %q, %v", b, err)
	}
	if _, err := client.Create("/x"); err == nil {
		t.Error("wrote through a read-only session")
	}

	h.power(id, "start")
	h.waitState(id, running)
	if code, out := h.call("POST", base+"/backups/b1/restore", nodeapi.RestoreRequest{}); code != 409 {
		t.Errorf("restore while running: %d %s", code, out)
	}
	if code, _ := h.call("GET", "/v1/servers/nope/files?path=/", nil); code != 404 {
		t.Errorf("files of an unknown server: %d", code)
	}
}

// Installs and queries the real Bedrock server, for whoever accepts its EULA.
func TestRealBedrockPlayers(t *testing.T) {
	if os.Getenv("GAPURA_TEST_MINECRAFT_EULA") != "true" {
		t.Skip("set GAPURA_TEST_MINECRAFT_EULA=true to accept https://minecraft.net/eula and run a real server")
	}
	catalog, err := template.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(catalog, func(c template.Template) bool { return c.ID == "minecraft-bedrock" })
	if i < 0 {
		t.Fatal("no such template")
	}
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("bedrock")
	sp := spec(id, catalog[i].Start)
	sp.Template = catalog[i]
	sp.Ports = []api.ServerPort{{Name: "game", Protocol: "both", Port: 21010}}
	sp.Limits = template.Limits{MemoryMB: 1024, CPUPercent: 200}
	sp.Variables = map[string]string{"EULA": "true", "MAX_PLAYERS": "7", "ONLINE_MODE": "false"}
	h.must("PUT", "/v1/servers/"+id, sp)
	events, cancel := h.n.events.subscribe()
	defer cancel()
	h.must("POST", "/v1/servers/"+id+"/install", nodeapi.InstallRequest{StartAfter: true})
	for timeout := time.After(5 * time.Minute); ; {
		select {
		case e := <-events:
			if e.Type == "state" && (e.Status.State == installFailed || e.Status.State == crashed) {
				t.Fatal(strings.Join(h.log(id), "\n"))
			}
			if e.Type == "stats" && e.Stats.Players != nil {
				t.Logf("players %+v, memory %d MB", *e.Stats.Players, e.Stats.MemoryMB)
				if e.Stats.Players.Online != 0 || e.Stats.Players.Max != 7 {
					t.Error("wrong numbers")
				}
				return
			}
		case <-timeout:
			t.Fatal("no players reported\n" + strings.Join(h.log(id), "\n"))
		}
	}
}

// Downloads the real runtimes, so it only runs when asked to.
func TestRealRuntimes(t *testing.T) {
	if os.Getenv("GAPURA_TEST_NETWORK") == "" {
		t.Skip("set GAPURA_TEST_NETWORK=1 to download Java and SteamCMD")
	}
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("java")
	sp := spec(id, `java -XshowSettings:all -version; echo "Done ("; cat`)
	sp.Template.Runtime = template.Runtime{Java: "21", SteamCMD: true}
	sp.Limits = template.Limits{MemoryMB: 1000, CPUPercent: 200}
	// Steam's own redistributable is the smallest anonymous download.
	sp.Template.Install.Script = `"$STEAMCMD" +force_install_dir "$PWD/app" +login anonymous +app_update 1007 +quit; ls app`
	h.must("PUT", "/v1/servers/"+id, sp)
	h.must("POST", "/v1/servers/"+id+"/install", nodeapi.InstallRequest{StartAfter: true})
	s, _ := h.n.server(id)
	for end := time.Now().Add(8 * time.Minute); s.status().State == installing && time.Now().Before(end); {
		time.Sleep(time.Second)
	}
	h.waitState(id, running)
	log := strings.Join(h.log(id), "\n")
	for _, want := range []string{"Success! App '1007' fully installed", "Memory Limit: 1.07G", "Effective CPU Count: 2", "user.home = " + "/home/container"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q", want)
		}
	}
	t.Log(log)
}
