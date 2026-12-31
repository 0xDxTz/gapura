package node

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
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
	client *net.TCPAddr
}

func leaveConnection(t *testing.T, port int) *leftover {
	t.Helper()
	l := &leftover{t: t, port: port}
	game, player := l.connect()
	l.client = player.LocalAddr().(*net.TCPAddr)
	game.Close() // whoever closes first is left with the memory
	io.Copy(io.Discard, player)
	player.Close()
	eventually(t, "the player to be gone", func() bool {
		if taken(t.Context(), "tcp", port) {
			return true
		}
		if platform.Name == platform.Windows { // it does not mind there
			t.Skip("connections that ended do not block a port here")
		}
		return false
	}, func() string { return "nothing is left on the port" })
	return l
}

func (l *leftover) connect() (game, player *net.TCPConn) {
	l.t.Helper()
	ln, err := net.Listen("tcp4", fmt.Sprintf(":%d", l.port))
	if err != nil {
		l.t.Fatal(err)
	}
	defer ln.Close()
	d := net.Dialer{Timeout: 5 * time.Second}
	if l.client != nil {
		d.LocalAddr = l.client
	}
	c, err := d.Dial("tcp4", fmt.Sprintf("127.0.0.1:%d", l.port))
	if err != nil {
		l.t.Fatal(err)
	}
	s, err := ln.Accept()
	if err != nil {
		l.t.Fatal(err)
	}
	return s.(*net.TCPConn), c.(*net.TCPConn)
}

// expire does what otherwise takes a minute: the same player comes again, which
// revives the old connection, and this one ends with a reset.
func (l *leftover) expire() {
	l.t.Helper()
	game, player := l.connect()
	player.SetLinger(0)
	player.Close()
	game.Close()
	eventually(l.t, "the port to be free", func() bool { return !taken(l.t.Context(), "tcp", l.port) }, func() string { return "it is not" })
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
	old := leaveConnection(t, port)
	h.power(id, "start")
	h.waitLog(id, fmt.Sprintf(waiting, port))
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
}

func TestOnlyGamesThatNeedItWait(t *testing.T) {
	const port = 22432
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("relaxed")
	sp := bedrockSpec(t, id, port)
	sp.Template.Ports[0].MustBeFree = false
	sp.Template.Install.Script = strings.Replace(sp.Template.Install.Script, "    try:\n", // as Java does
		"    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)\n    try:\n", 1)
	h.create(sp)
	leaveConnection(t, port)
	h.power(id, "start")
	h.waitState(id, running)
	h.waitLog(id, accepting)
	if occurs(h, id, fmt.Sprintf(waiting, port)) != 0 {
		t.Error("it had to wait")
	}
}

func TestPowerWhileWaitingForAPort(t *testing.T) {
	const port = 22433
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("impatient")
	h.create(bedrockSpec(t, id, port))
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	for i, action := range []string{"stop", "kill", "restart"} {
		h.power(id, "start")
		eventually(t, "the wait", func() bool { return occurs(h, id, fmt.Sprintf(waiting, port)) == i+1 }, func() string { return strings.Join(h.log(id), "\n") })
		h.power(id, action)
		if action != "restart" {
			h.waitState(id, offline)
		}
	}
	eventually(t, "a new start", func() bool { return occurs(h, id, fmt.Sprintf(waiting, port)) == 4 }, func() string { return strings.Join(h.log(id), "\n") })
	ln.Close()
	h.waitState(id, running)
	h.waitLog(id, accepting)
}

// Another program may never give the port back.
func TestPortThatStaysTaken(t *testing.T) {
	const port = 22434
	h := start(t, t.TempDir(), "")
	defer h.finish()
	h.n.portPatience = 300 * time.Millisecond
	id := newID("occupied")
	sp := bedrockSpec(t, id, port)
	h.create(sp)
	pc, err := net.ListenPacket("udp4", fmt.Sprintf("127.0.0.1:%d", port)) // players need this one too
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	h.power(id, "start")
	h.waitState(id, crashed)
	if log := strings.Join(h.log(id), "\n"); !strings.Contains(log, fmt.Sprintf("sys: Port %d did not become free within", port)) ||
		!strings.Contains(log, "give the server another port.") || strings.Contains(log, "Server started") {
		t.Error(log)
	}

	sp.CrashRestart = true // nobody may be there to start it again
	h.must("PUT", "/v1/servers/"+id, sp)
	h.n.crash.delays = slices.Repeat([]time.Duration{50 * time.Millisecond}, 100)
	h.power(id, "start")
	h.waitLog(id, "sys: Restarting in 50ms (attempt 2 of 100).")
	pc.Close()
	h.waitState(id, running)
	h.waitLog(id, accepting)
}

func TestWarnsWhenNobodyCanJoin(t *testing.T) {
	const port = 22435
	dir := t.TempDir()
	h := start(t, dir, "")
	defer func() { h.finish() }()
	h.n.listenPatience = 300 * time.Millisecond
	id := newID("deaf")
	sp := bedrockSpec(t, id, port)
	sp.Template.Ports[0].MustBeFree = false // which is how it was
	h.create(sp)
	old := leaveConnection(t, port)
	events, cancel := h.n.events.subscribe()
	defer cancel()
	h.power(id, "start")
	h.waitState(id, running)
	h.waitLog(id, fmt.Sprintf(cannot, port))
	s, _ := h.n.server(id)
	if st := s.status(); st.State != running || st.ClosedPort != port {
		t.Errorf("%+v", st)
	}
	eventually(t, "the panel to hear it", func() bool {
		e := <-events
		return e.Type == "state" && e.Status.ClosedPort == port
	}, func() string { return "" })

	h.leave()
	h = start(t, dir, "")
	s, _ = h.n.server(id)
	if st := s.status(); st.ClosedPort != port {
		t.Errorf("forgotten by a new node: %+v", st)
	}
	time.Sleep(500 * time.Millisecond)
	if n := occurs(h, id, fmt.Sprintf(cannot, port)); n != 1 {
		t.Errorf("said %d times", n)
	}

	old.expire()
	h.say(id, "open")
	h.waitLog(id, fmt.Sprintf("sys: Port %d is open now, so players can join.", port))
	if st := s.status(); st.ClosedPort != 0 {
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
	time.Sleep(4 * time.Second)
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
	if taken(t.Context(), "tcp", port) {
		t.Error("the port is not free after a query")
	}
}
