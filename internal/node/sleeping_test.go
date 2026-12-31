package node

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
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

// fakeJava answers the status ping like Minecraft and takes orders on stdin.
// It binds without SO_REUSEADDR, so anything left on the port makes it crash.
const fakeJava = `
import json, os, socket, sys, threading, time
online, mute, slow = 0, False, False
def serve():
    while True:
        c, _ = s.accept()
        try:
            c.recv(4096)
            if not mute:
                body = json.dumps({"version": {"name": "Fake 1.21.8", "protocol": 772}, "players": {"max": 20, "online": online},
                    "description": {"text": "Fake world"}, "favicon": "data:image/png;base64,AAAA"}).encode()
                def varint(n):
                    out = b""
                    while n > 127: out += bytes([n & 127 | 128]); n >>= 7
                    return out + bytes([n])
                p = b"\0" + varint(len(body)) + body
                c.sendall(varint(len(p)) + p)
                c.settimeout(1); c.recv(1)
        except OSError: pass
        c.close()
s = socket.socket()
s.bind(("0.0.0.0", int(os.environ["PORT"])))
s.listen()
threading.Thread(target=serve, daemon=True).start()
print("Done (", flush=True)
for line in sys.stdin:
    w = line.split()
    if w[0] == "players": online = int(w[1])
    if w[0] == "mute": mute = True
    if w[0] == "slow": slow = True
    print("ok", line.strip(), flush=True)
    if w[0] == "stop":
        if slow: time.sleep(1.5)
        sys.exit(0)
`

func javaSpec(t *testing.T, id string, port int) nodeapi.ServerSpec {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("the fake Minecraft server needs python3")
	}
	if platform.Name == platform.Linux { // where the sandbox has its own idea of paths
		python = "python3"
	}
	sp := spec(id, "exec '"+filepath.ToSlash(python)+"' -I server.py")
	sp.Name, sp.SleepMinutes = "Our world", 1
	sp.Ports[0].Port = port
	sp.Template.Install.Script = "cat > server.py <<'END'" + fakeJava + "END\n"
	sp.Template.Query = &template.Query{Type: "minecraft", Port: "game"}
	return sp
}

// loginPackets are the handshake and login start of a current client.
func loginPackets(protocol int, name string) []byte {
	str := func(s string) []byte { return append(binary.AppendUvarint(nil, uint64(len(s))), s...) }
	pack := func(p ...[]byte) []byte {
		b := append([]byte{0}, bytes.Join(p, nil)...)
		return append(binary.AppendUvarint(nil, uint64(len(b))), b...)
	}
	hello := pack(binary.AppendUvarint(nil, uint64(protocol)), str("localhost"), []byte{0, 0, 2})
	return append(hello, pack(str(name), make([]byte, 16))...)
}

// idOf returns the id of a packet that begins with its length.
func idOf(p []byte) int {
	_, used := binary.Uvarint(p)
	if used < 1 || used >= len(p) {
		return -1
	}
	return int(p[used])
}

// What Minecraft 26.4.1 answered to loginPackets: go on, encrypted.
func TestIDOf(t *testing.T) {
	if id := idOf([]byte("\x3e\x01\x8d\x7d\x2a\x56")); id != 1 {
		t.Errorf("id is %d", id)
	}
}

// join does what a client does when its player clicks on the server, and
// returns the words it is sent away with.
func join(t *testing.T, port int, name string) string {
	t.Helper()
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	c.Write(loginPackets(772, name))
	b, _ := io.ReadAll(io.LimitReader(c, 200)) // the server waits for us to hang up
	_, text, _ := strings.Cut(string(b), `"text":"`)
	return strings.TrimSuffix(text, `"}`)
}

func listening(port int) bool {
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// doze puts a stopped server to sleep without the wait.
func (h *harness) doze(id string) {
	h.t.Helper()
	s, err := h.n.server(id)
	if err != nil {
		h.t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saved.Op != nil || !s.fallAsleep() {
		h.t.Fatalf("cannot sleep: %+v", s.saved)
	}
	s.save()
	s.publish()
}

func TestSleepsWhenEmptyAndWakesForAPlayer(t *testing.T) {
	onEveryDriver(t, func(t *testing.T, force string) {
		port := 22400
		if force == "process" {
			port = 22401
		}
		h := start(t, t.TempDir(), force)
		defer h.finish()
		id := newID("nap")
		sp := javaSpec(t, id, port)
		h.must("PUT", "/v1/servers/"+id, sp)
		h.must("POST", "/v1/servers/"+id+"/install", nodeapi.InstallRequest{StartAfter: true})
		if by := h.waitState(id, running).WokenBy; by != "" {
			t.Errorf("woken by %q", by)
		}
		h.say(id, "players 1")
		time.Sleep(4500 * time.Millisecond)
		h.waitState(id, running) // somebody is on
		v := h.view(id)
		h.say(id, "players 0")
		h.waitState(id, sleeping) // nobody watches the events: it works without a panel
		h.waitLog(id, "sys: Nobody was on for a minute. The server goes to sleep and wakes when somebody joins.")
		eventually(t, "the viewer", func() bool { return slices.Contains(v.states(), sleeping) }, func() string { return fmt.Sprint(v.states()) })
		if slices.Contains(v.states(), offline) {
			t.Errorf("states were %v", v.states())
		}

		for range 3 { // server lists and proxies ask all the time
			st, err := query.JavaStatus(t.Context(), port)
			if want := (query.Status{Version: "Fake 1.21.8", Protocol: 772, Max: 20, MOTD: "Fake world", Icon: "data:image/png;base64,AAAA"}); err != nil || st != want {
				t.Fatalf("looks like %+v, %v", st, err)
			}
		}
		h.waitState(id, sleeping)
		if got := join(t, port, "dxtz"); got != "Our world was asleep and is starting now. Please join again in about 10 seconds." {
			t.Errorf("told %q", got)
		}
		if by := h.waitState(id, running).WokenBy; by != "dxtz" { // it could bind, or it would have crashed
			t.Errorf("woken by %q", by)
		}
		h.waitLog(id, "sys: dxtz wants to join and woke the server (from 127.0.0.1).")

		// Nobody comes after all. The same visitor has to insist next time.
		h.waitState(id, sleeping)
		if got := join(t, port, "dxtz"); got != "Our world is asleep. Join once more to wake it up." {
			t.Errorf("told %q", got)
		}
		time.Sleep(300 * time.Millisecond)
		h.waitState(id, sleeping)
		join(t, port, "dxtz")
		h.waitState(id, running)
	})
}

func TestUnknownIsNotEmpty(t *testing.T) {
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("mute")
	h.create(javaSpec(t, id, 22402))
	h.power(id, "start")
	h.waitState(id, running)
	h.say(id, "mute")
	time.Sleep(9 * time.Second)
	h.waitState(id, running)
}

func TestSleepSurvivesNodeRestartAndReboot(t *testing.T) {
	const port = 22403
	dir := t.TempDir()
	h := start(t, dir, "")
	id := newID("deep")
	h.create(javaSpec(t, id, port))
	h.power(id, "start")
	h.waitState(id, running)
	h.waitState(id, sleeping)
	h.leave()
	if listening(port) {
		t.Error("the port is still taken")
	}
	state := h.n.path("servers", id, "state.json")
	var sv saved
	if err := readJSON(state, &sv); err != nil {
		t.Fatal(err)
	}
	sv.Boot = "another boot"
	writeJSONFile(state, sv)
	h = start(t, dir, "")
	defer h.finish()
	time.Sleep(200 * time.Millisecond)
	h.waitState(id, sleeping) // although auto_start is on
	if st, err := query.JavaStatus(t.Context(), port); err != nil || st.Version != "Fake 1.21.8" {
		t.Errorf("looks like %+v, %v", st, err)
	}
	s, _ := h.n.server(id)
	s.mu.Lock()
	doubt := s.saved.Doubt
	s.mu.Unlock()
	if doubt != "" { // it was started by hand
		t.Errorf("doubts %q", doubt)
	}
	join(t, port, "dxtz")
	h.waitState(id, running)
}

func TestSleepingServerIsManaged(t *testing.T) {
	const port = 22404
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("managed")
	sp := javaSpec(t, id, port)
	h.create(sp)
	path := "/v1/servers/" + id
	isOff := func(what string) {
		t.Helper()
		h.waitState(id, offline)
		if listening(port) {
			t.Errorf("%s: still listening", what)
		}
	}

	for _, action := range []string{"stop", "kill"} {
		h.doze(id)
		h.power(id, action)
		isOff(action)
	}
	if code, _ := h.call("POST", path+"/power", api.PowerRequest{Action: "stop"}); code != http.StatusConflict {
		t.Errorf("stop while offline: %d", code)
	}
	for _, action := range []string{"start", "restart"} {
		h.doze(id)
		h.power(id, action)
		h.waitState(id, running)
		h.power(id, "stop")
		isOff(action)
	}

	h.doze(id)
	if code, _ := h.call("POST", path+"/command", api.CommandRequest{Command: "x"}); code != http.StatusConflict {
		t.Errorf("command while asleep: %d", code)
	}
	if code, out := h.call("GET", path+"/files?path=/", nil); code != 200 || !strings.Contains(out, "server.py") {
		t.Errorf("files while asleep: %d %s", code, out)
	}
	events, cancel := h.n.events.subscribe()
	h.must("POST", path+"/backups", nodeapi.BackupRequest{BackupID: "b1"})
	waitFor := func(kind string) {
		t.Helper()
		for e := range events {
			if e.Type == kind {
				if !e.Backup.OK {
					t.Errorf("%s: %+v", kind, e.Backup)
				}
				return
			}
		}
	}
	waitFor("backup")
	h.must("POST", path+"/backups/b1/restore", nodeapi.RestoreRequest{Wipe: true})
	waitFor("restore")
	cancel()
	h.waitState(id, sleeping)

	release, err := h.n.Lock(id, "transfer")
	if err != nil {
		t.Fatal(err)
	}
	if got := join(t, port, "dxtz"); got != "Our world cannot start right now. Please try again later." {
		t.Errorf("told %q", got)
	}
	h.waitState(id, sleeping)
	release()

	sp.Ports[0].Port = port + 1
	sp.Name = "Elsewhere"
	h.must("PUT", path, sp)
	if listening(port) || !listening(port+1) {
		t.Error("did not follow the port")
	}
	if got := join(t, port+1, "dxtz"); !strings.HasPrefix(got, "Elsewhere was asleep") {
		t.Errorf("told %q", got)
	}
	h.waitState(id, running)
	h.power(id, "stop")
	h.waitState(id, offline)
	sp.Ports[0].Port = port

	h.must("PUT", path, sp)
	h.doze(id)
	sp.Suspended = true
	h.must("PUT", path, sp)
	isOff("suspended")
	sp.Suspended = false
	h.must("PUT", path, sp)
	isOff("no longer suspended")

	h.doze(id)
	sp.SleepMinutes = 0
	h.must("PUT", path, sp)
	h.waitState(id, running) // it only was off to sleep
	h.power(id, "stop")
	isOff("sleep turned off")

	sp.SleepMinutes = 5
	h.must("PUT", path, sp)
	h.doze(id)
	h.must("POST", path+"/install", nodeapi.InstallRequest{})
	isOff("installed again")
	h.doze(id)
	h.must("DELETE", path, nil)
	if listening(port) {
		t.Error("a deleted server still listens")
	}
}

// Whoever acts while the server is stopping for its sleep gets what they want.
func TestPowerWhileFallingAsleep(t *testing.T) {
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("doze")
	sp := javaSpec(t, id, 22406)
	sp.SleepMinutes = 1000
	h.create(sp)
	for action, want := range map[string]string{"stop": offline, "kill": offline, "start": running, "restart": running} {
		s, _ := h.n.server(id)
		if s.status().State != running {
			h.power(id, "start")
			h.waitState(id, running)
		}
		h.say(id, "slow")
		s.mu.Lock()
		s.saved.Op.Sleep = true
		s.halt("stop")
		s.mu.Unlock()
		h.power(id, action)
		if want == running {
			h.waitState(id, starting)
		}
		h.waitState(id, want)
		if slices.Contains(h.log(id), "sys: Not started again") {
			t.Error(action)
		}
	}
}

func TestPortTakenBySomethingElse(t *testing.T) {
	const port = 22407
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("taken")
	h.create(javaSpec(t, id, port))
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	h.doze(id)
	h.waitLog(id, fmt.Sprintf("sys: Players cannot wake the server: something else uses port %d.", port))
	ln.Close()
	h.power(id, "start")
	h.waitState(id, running)
}

// The whole round with the real server, for whoever accepts its EULA.
func TestRealMinecraftSleepsAndWakes(t *testing.T) {
	if os.Getenv("GAPURA_TEST_MINECRAFT_EULA") != "true" {
		t.Skip("set GAPURA_TEST_MINECRAFT_EULA=true to accept https://minecraft.net/eula and run a real server")
	}
	const port = 22410
	catalog, err := template.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(catalog, func(c template.Template) bool { return c.ID == "minecraft-vanilla" })
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("vanilla")
	sp := spec(id, catalog[i].Start)
	sp.Template = catalog[i]
	sp.Name, sp.SleepMinutes = "Real world", 1
	sp.Ports[0].Port = port
	sp.Limits = template.Limits{MemoryMB: 1000, CPUPercent: 200}
	sp.Variables = map[string]string{"EULA": "true"}
	h.must("PUT", "/v1/servers/"+id, sp)
	h.must("POST", "/v1/servers/"+id+"/install", nodeapi.InstallRequest{StartAfter: true})
	s, _ := h.n.server(id)
	reach := func(want string) {
		t.Helper()
		begin := time.Now()
		for s.status().State != want {
			if st := s.status().State; time.Since(begin) > 3*time.Minute || st == crashed || st == installFailed {
				t.Fatalf("%s instead of %s:\n%s", st, want, strings.Join(h.log(id), "\n"))
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Logf("%s after %s", want, time.Since(begin).Round(100*time.Millisecond))
	}
	reach(running)
	var awake query.Status
	eventually(t, "the first answer", func() bool { // it hangs up on pings until its first tick
		awake, err = query.JavaStatus(t.Context(), port)
		return err == nil
	}, func() string { return fmt.Sprint(err) })
	reach(sleeping)
	asleep, err := query.JavaStatus(t.Context(), port)
	if err != nil || asleep != awake {
		t.Errorf("awake it looked like %+v, asleep like %+v, %v", awake, asleep, err)
	}
	if got := join(t, port, "dxtz"); !strings.HasPrefix(got, "Real world was asleep and is starting now.") {
		t.Errorf("told %q", got)
	}
	reach(running)

	// The same login packets are good enough for the real server: it goes on
	// with the encryption instead of refusing them.
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	c.Write(loginPackets(awake.Protocol, "dxtz"))
	b := make([]byte, 64)
	n, err := c.Read(b)
	if id := idOf(b[:n]); err != nil || id != 1 { // 0 would be a refusal
		t.Errorf("the real server answered %x, %v", b[:n], err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t.Logf("version %s, protocol %d, last start %d s", awake.Version, awake.Protocol, s.saved.StartSeconds)
}
