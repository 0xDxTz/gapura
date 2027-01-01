package node

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node/query"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/template"
)

// fakeBedrock opens its port like the real one: on all addresses at once,
// without SO_REUSEADDR. When that fails it says nothing and starts all the same.
const fakeBedrock = `
import os, socket, sys
def listen():
    s = socket.socket(socket.AF_INET6)
    s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0)
    try:
        s.bind(("::", int(os.environ["PORT"])))
        s.listen()
        print("Accepting clients", flush=True)
        return s
    except OSError: pass
s = None if os.environ.get("LATE") else listen()
print("Server started.", flush=True)
for line in sys.stdin:
    if line.strip() == "open": s = listen()
    if line.strip() == "stop": break
`

const (
	waiting   = "sys: Waiting for port %d to become free. After players were on, that takes about a minute."
	cannot    = "sys: Players cannot join: the game says it is ready, but it does not listen on port %d (TCP). Restart the server. If that does not help, look for an error above."
	accepting = "out: Accepting clients"
)

func bedrockSpec(t *testing.T, id string, port int) nodeapi.ServerSpec {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("the fake Bedrock server needs python3")
	}
	if platform.Name == platform.Linux { // where the sandbox has its own idea of paths
		python = "python3"
	}
	sp := spec(id, "exec '"+filepath.ToSlash(python)+"' -I server.py")
	sp.Ports = []api.ServerPort{{Name: "game", Protocol: "both", Port: port}}
	sp.Template.Ports = []template.Port{{Name: "game", Protocol: "both", Default: port, Listens: "tcp", MustBeFree: true}}
	sp.Template.Ready.Regex = `Server started\.`
	sp.Template.Install.Script = "cat > server.py <<'END'" + fakeBedrock + "END\n"
	return sp
}

// leftover is a port on which a player was: the connection is over, and the
// system still remembers it for a while (TIME_WAIT).
type leftover struct {
	t      *testing.T
	port   int
	player *net.TCPAddr
}

// leaveConnection plays a game that had a player and is gone. reuse tells
// whether that game set SO_REUSEADDR.
func leaveConnection(t *testing.T, port int, reuse bool) *leftover {
	t.Helper()
	if platform.Name == platform.Windows {
		t.Skip("connections that ended are not in the way here")
	}
	var lc net.ListenConfig
	if !reuse {
		lc.Control = withoutReuse
	}
	ln, err := lc.Listen(t.Context(), "tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	player, err := net.Dial("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	game, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	game.Close() // whoever closes first is left with the memory
	io.Copy(io.Discard, player)
	player.Close()
	ln.Close()
	l := &leftover{t, port, player.LocalAddr().(*net.TCPAddr)}
	if !l.there() {
		t.Fatal("nothing is left on the port")
	}
	return l
}

func (l *leftover) there() bool {
	return taken(l.t.Context(), opening{port: l.port, protocol: "tcp", strict: true})
}

// expire does what otherwise takes a minute. The player calls again from the same
// port, gets an answer about the old connection and rejects it with a reset,
// which ends the memory of it (RFC 1337).
func (l *leftover) expire() {
	l.t.Helper()
	d := net.Dialer{LocalAddr: l.player, Timeout: 2 * time.Second}
	if c, err := d.Dial("tcp4", fmt.Sprintf("127.0.0.1:%d", l.port)); err == nil {
		c.(*net.TCPConn).SetLinger(0)
		c.Close()
	}
	for end := time.Now().Add(90 * time.Second); l.there(); time.Sleep(20 * time.Millisecond) { // or the slow way
		if time.Now().After(end) {
			l.t.Fatal("the port does not become free")
		}
	}
}

func occurs(h *harness, id, line string) (n int) {
	for _, l := range h.log(id) {
		if l == line {
			n++
		}
	}
	return n
}

func TestStartWaitsForConnectionsThatEnded(t *testing.T) {
	const port = 22431
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("strict")
	h.create(bedrockSpec(t, id, port))
	old := leaveConnection(t, port, false)
	h.power(id, "start")
	h.waitLog(id, fmt.Sprintf(waiting, port))
	if st := h.started(id); st == nil || st.Wait != "waiting" || st.Check != "" {
		t.Errorf("for a report: %+v", st)
	}
	time.Sleep(600 * time.Millisecond) // more than two looks
	s, _ := h.n.server(id)
	if st := s.status().State; st != starting {
		t.Errorf("it is %s", st)
	}
	old.expire()
	h.waitState(id, running)
	h.waitLog(id, accepting)
	if n := occurs(h, id, fmt.Sprintf(waiting, port)); n != 1 {
		t.Errorf("said %d times", n)
	}
	eventually(t, "the look at the port", func() bool { st := h.started(id); return st.Wait == "waited" && st.Check == "passed" }, func() string { return fmt.Sprintf("%+v", h.started(id)) })
}

// ordinarySpec sets SO_REUSEADDR, as Java and most games do.
func ordinarySpec(t *testing.T, id string, port int) nodeapi.ServerSpec {
	t.Helper()
	sp := bedrockSpec(t, id, port)
	sp.Template.Ports[0].MustBeFree = false
	sp.Template.Install.Script = strings.Replace(sp.Template.Install.Script, "    try:\n",
		"    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)\n    try:\n", 1)
	return sp
}

func TestOnlyGamesThatNeedItWait(t *testing.T) {
	const port = 22432
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("relaxed")
	h.create(ordinarySpec(t, id, port))
	leaveConnection(t, port, true)
	h.power(id, "start")
	h.waitState(id, running)
	h.waitLog(id, accepting)
	if occurs(h, id, fmt.Sprintf(waiting, port)) != 0 || h.started(id).Wait != "" {
		t.Error("it had to wait")
	}
}

// A server is given the port of another one, whose game did not set the option.
// Then it does not help that this one does.
func TestPortOfAGameWithoutTheOption(t *testing.T) {
	const port, own = 22441, 22442
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("heir")
	sp := ordinarySpec(t, id, own)
	h.create(sp)
	h.power(id, "start")
	h.waitState(id, running)
	old := leaveConnection(t, port, false)
	sp.Ports = []api.ServerPort{{Name: "game", Protocol: "both", Port: port}}
	h.must("PUT", "/v1/servers/"+id, sp)
	h.power(id, "restart")
	if runtime.GOOS != "darwin" { // there it is enough that the new one sets it, so nothing waits
		h.waitLog(id, fmt.Sprintf(waiting, port))
		time.Sleep(600 * time.Millisecond)
		old.expire()
	}
	h.waitState(id, running)
	eventually(t, "the game on its new port", func() bool { return occurs(h, id, accepting) == 2 }, func() string { return strings.Join(h.log(id), "\n") })
}

func TestPowerWhileWaitingForAPort(t *testing.T) {
	const port = 22433
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("impatient")
	h.create(bedrockSpec(t, id, port))
	old := leaveConnection(t, port, false)
	for i, action := range []string{"stop", "kill", "restart"} {
		h.power(id, "start")
		eventually(t, "the wait", func() bool { return occurs(h, id, fmt.Sprintf(waiting, port)) == i+1 }, func() string { return strings.Join(h.log(id), "\n") })
		h.power(id, action)
		if action != "restart" {
			h.waitState(id, offline)
		}
	}
	eventually(t, "a new start", func() bool { return occurs(h, id, fmt.Sprintf(waiting, port)) == 4 }, func() string { return strings.Join(h.log(id), "\n") })
	old.expire()
	h.waitState(id, running)
	h.waitLog(id, accepting)
}

func TestPortThatDoesNotBecomeFree(t *testing.T) {
	const port = 22434
	h := start(t, t.TempDir(), "")
	defer h.finish()
	h.n.portPatience = 300 * time.Millisecond
	id := newID("stuck")
	sp := bedrockSpec(t, id, port)
	h.create(sp)
	old := leaveConnection(t, port, false)
	h.power(id, "start")
	h.waitState(id, crashed)
	if log := strings.Join(h.log(id), "\n"); !strings.Contains(log, fmt.Sprintf("sys: Port %d did not become free within", port)) || strings.Contains(log, "Server started") {
		t.Error(log)
	}

	sp.CrashRestart = true // nobody may be there to start it again
	h.must("PUT", "/v1/servers/"+id, sp)
	h.n.crash.delays = slices.Repeat([]time.Duration{50 * time.Millisecond}, 1000) // enough for the slow way of expire
	h.power(id, "start")
	h.waitLog(id, "sys: Restarting in 50ms (attempt 2 of 1000).")
	old.expire()
	h.waitState(id, running)
	h.waitLog(id, accepting)
}

// Waiting does not help against a program that runs.
func TestPortOfAnotherProgram(t *testing.T) {
	const port = 22443
	h := start(t, t.TempDir(), "")
	defer h.finish()
	for i, protocol := range []string{"tcp", "udp"} {
		id := newID("held" + protocol)
		port := port + i
		sp := ordinarySpec(t, id, port)
		sp.Template.Ports[0].Listens = "both"
		h.create(sp)
		var held io.Closer
		var err error
		if protocol == "tcp" {
			held, err = net.Listen("tcp", fmt.Sprintf(":%d", port))
		} else {
			held, err = net.ListenPacket("udp", fmt.Sprintf(":%d", port))
		}
		if err != nil {
			t.Fatal(err)
		}
		h.power(id, "start")
		h.waitState(id, crashed)
		h.waitLog(id, fmt.Sprintf("sys: Port %d is used by another program, so nobody could join. Stop that one, or give this server another port.", port))
		if occurs(h, id, fmt.Sprintf(waiting, port)) != 0 {
			t.Error("it waited")
		}
		held.Close()
		h.power(id, "start")
		h.waitState(id, running)
	}
}

// The port of the panel's choice may be free only on paper: its last owner was
// given another one, but has not been restarted since.
func TestPortOfARunningServer(t *testing.T) {
	const port, other = 22446, 22447
	h := start(t, t.TempDir(), "")
	defer h.finish()
	first, second := newID("first"), newID("second")
	sp := ordinarySpec(t, first, port)
	h.create(sp)
	h.power(first, "start")
	h.waitState(first, running)
	sp.Ports = []api.ServerPort{{Name: "game", Protocol: "both", Port: other}}
	h.must("PUT", "/v1/servers/"+first, sp)
	h.create(ordinarySpec(t, second, port))
	h.power(second, "start")
	h.waitState(second, crashed)
	h.waitLog(second, fmt.Sprintf("sys: Port %d is used by another game server of this machine, so nobody could join. Stop that one, or give this server another port.", port))
	h.power(first, "restart")
	eventually(t, "the first to move", func() bool { return occurs(h, first, accepting) == 2 }, func() string { return strings.Join(h.log(first), "\n") })
	h.power(second, "start")
	h.waitState(second, running)
	h.waitLog(second, accepting)
}

// A game may not use every port of its template, or start without one.
func TestPortThatIsNotNeeded(t *testing.T) {
	const port, rcon = 22448, 22449
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("extra")
	sp := ordinarySpec(t, id, port) // it promises tcp and nothing about udp
	sp.Ports = append(sp.Ports, api.ServerPort{Name: "rcon", Protocol: "tcp", Port: rcon})
	sp.Template.Ports = append(sp.Template.Ports, template.Port{Name: "rcon", Protocol: "tcp", Default: rcon})
	h.create(sp)
	pc, err := net.ListenPacket("udp", fmt.Sprintf(":%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", rcon))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	h.power(id, "start")
	h.waitState(id, running)
	h.waitLog(id, accepting)
	h.waitLog(id, fmt.Sprintf("sys: Port %d (UDP) is used by another program. The game starts, but has to do without it.", port))
	h.waitLog(id, fmt.Sprintf("sys: Port %d (TCP) is used by another program. The game starts, but has to do without it.", rcon))
}

func TestWarnsWhenNobodyCanJoin(t *testing.T) {
	const port = 22435
	dir := t.TempDir()
	h := start(t, dir, "")
	defer func() { h.finish() }()
	h.n.listenPatience = 300 * time.Millisecond
	id := newID("deaf")
	sp := bedrockSpec(t, id, port)
	sp.Template.Ports[0].MustBeFree = false // nobody knew about it, and the last game here was an ordinary one
	h.create(sp)
	old := leaveConnection(t, port, true)
	events, cancel := h.n.events.subscribe()
	defer cancel()
	h.power(id, "start")
	h.waitState(id, running)
	h.waitLog(id, fmt.Sprintf(cannot, port))
	s, _ := h.n.server(id)
	if st := s.status(); st.State != running || st.ClosedPort != port || st.ClosedProtocol != "tcp" { // the port is both, and only this half is known to be closed
		t.Errorf("%+v", st)
	}
	if st := h.started(id); st.Check != "closed" {
		t.Errorf("for a report: %+v", st)
	}
	if seen, err := Look(dir); err != nil || len(seen) != 1 || seen[0].ClosedPort != port || seen[0].ClosedProto != "tcp" || seen[0].Started.Check != "closed" {
		t.Errorf("%+v %v", seen, err)
	}
	eventually(t, "the panel to hear it", func() bool {
		e := <-events
		return e.Type == "state" && e.Status.ClosedPort == port
	}, func() string { return "" })

	h.leave()
	state := filepath.Join(dir, "node", "servers", id, "state.json")
	b, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	older := strings.Replace(string(b), `"closed_protocol":"tcp"`, `"x":0`, 1) // as a node before this field left it
	if err := os.WriteFile(state, []byte(older), 0o600); err != nil || older == string(b) {
		t.Fatal(err, older)
	}
	h = start(t, dir, "")
	s, _ = h.n.server(id)
	if st := s.status(); st.ClosedPort != port {
		t.Errorf("forgotten by a new node: %+v", st)
	}
	eventually(t, "the protocol", func() bool { return s.status().ClosedProtocol == "tcp" }, func() string { return "" })
	time.Sleep(500 * time.Millisecond)
	if n := occurs(h, id, fmt.Sprintf(cannot, port)); n != 1 {
		t.Errorf("said %d times", n)
	}

	old.expire()
	h.say(id, "open")
	h.waitLog(id, fmt.Sprintf("sys: Port %d is open now, so players can join.", port))
	if st := s.status(); st.ClosedPort != 0 || st.ClosedProtocol != "" || h.started(id).Check != "passed" {
		t.Errorf("%+v", st)
	}
}

func TestNoFalseAlarm(t *testing.T) {
	h := start(t, t.TempDir(), "")
	defer h.finish()
	h.n.listenPatience = 3 * time.Second
	ids := map[string]string{}
	for i, kind := range []string{"late", "silent", "stopped"} {
		id := newID(kind)
		ids[kind] = id
		sp := bedrockSpec(t, id, 22436+i)
		sp.Variables = map[string]string{"LATE": "1"}
		if kind == "silent" {
			sp.Template.Ports[0].Listens = "" // nobody promised anything
		}
		h.create(sp)
		h.power(id, "start")
		h.waitState(id, running)
		switch kind {
		case "late":
			h.say(id, "open")
		case "stopped":
			h.power(id, "stop")
		}
	}
	if st := h.started(ids["late"]); st.Check != "unfinished" && st.Check != "passed" {
		t.Errorf("%+v", st)
	}
	time.Sleep(4 * time.Second)
	for kind, want := range map[string]string{"late": "passed", "silent": "nothing", "stopped": "unfinished"} {
		if st := h.started(ids[kind]); st.Check != want || st.Wait != "" {
			t.Errorf("%s, for a report: %+v, want %s", kind, st, want)
		}
	}
	for kind, id := range ids {
		if log := strings.Join(h.log(id), "\n"); strings.Contains(log, "cannot join") || strings.Contains(log, "is open now") {
			t.Errorf("%s:\n%s", kind, log)
		}
	}
}

func TestListens(t *testing.T) {
	ctx := t.Context()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	for name, look := range map[string]func(context.Context, int) (bool, bool){
		"here":       func(ctx context.Context, p int) (bool, bool) { return listens(ctx, "tcp", p) },
		"by dialing": answers,
	} {
		if open, known := look(ctx, port); !open || !known {
			t.Errorf("%s: open %v, known %v", name, open, known)
		}
	}
	ln.Close()
	for name, look := range map[string]func(context.Context, int) (bool, bool){
		"here":       func(ctx context.Context, p int) (bool, bool) { return listens(ctx, "tcp", p) },
		"by dialing": answers,
	} {
		if open, _ := look(ctx, port); open {
			t.Errorf("%s: a closed port is open", name)
		}
	}

	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	port = pc.LocalAddr().(*net.UDPAddr).Port
	open, known := listens(ctx, "udp", port)
	if here := platform.Name == platform.Linux; open != here || known != here {
		t.Errorf("udp: open %v, known %v", open, known)
	}
	pc.Close()
	if open, _ := listens(ctx, "udp", port); open {
		t.Error("a closed udp port is open")
	}
}

// Asking a Bedrock server for its players must not be what keeps it from
// starting again. It hangs up first, so the memory of it would be on its port.
func TestQueryLeavesNothingBehind(t *testing.T) {
	ln, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Connection", "close")
		json.NewEncoder(w).Encode(map[string]int{"players": 1, "maxPlayers": 10})
	})}
	go srv.Serve(ln)
	defer srv.Close()
	q, err := query.New("bedrock", port)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if p, err := q.Players(t.Context()); err != nil || p.Online != 1 {
			t.Fatal(p, err)
		}
	}
	time.Sleep(100 * time.Millisecond)
	srv.Close()
	if taken(t.Context(), opening{port: port, protocol: "tcp", strict: true}) {
		t.Error("the port is not free after a query")
	}
}
