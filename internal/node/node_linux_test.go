package node

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/node/driver"
	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/template"
)

func dialShim(t *testing.T, runDir string) net.Conn {
	t.Helper()
	dir, err := os.Open(runDir)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	c, err := net.Dial("unix", fmt.Sprintf("/proc/self/fd/%d/shim.sock", dir.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// prepare lets all tests share what only has to be downloaded once.
func prepare(*Node) {}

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
