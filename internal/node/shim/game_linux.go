package shim

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const getTermios, setTermios = unix.TCGETS, unix.TCSETS

// confinement is what the shim knows about the resources of the game.
type confinement struct {
	cgroup string // own cgroup directory, "" when shared with others
	oom    int    // oom_kill counter before the start
}

// confine finds the cgroup when it holds nothing but this server.
func (g *game) confine() string {
	if g.conf.OwnCgroup {
		g.cgroup = ownCgroup()
	}
	return g.cgroup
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

// childPatience is how long a parent waits for the signal while its children do
// not react: until the server is killed, since /proc says for sure who handles it.
const childPatience = 24 * time.Hour

// adopt makes this process the parent of whatever the game leaves behind.
func adopt() { unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0) }

// start runs the game and returns a channel that delivers its wait status.
func (g *game) start() (<-chan syscall.WaitStatus, error) {
	g.oom = g.oomKills()
	argv := append([]string(nil), g.conf.Argv...)
	for i := range argv {
		if argv[i] == CgroupArg && g.cgroup != "" {
			argv[i] = g.cgroup
		}
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env, cmd.Dir = g.conf.Env, g.conf.Dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Pdeathsig: syscall.SIGKILL}
	if g.conf.UID != 0 {
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: uint32(g.conf.UID), Gid: uint32(g.conf.GID)}
	}
	input, theirs, err := g.connect(cmd)
	if err != nil {
		return nil, err
	}

	if g.conf.Bubblewrap {
		files, err := SandboxFiles(g.conf.Env)
		if err != nil {
			return nil, err
		}
		cmd.Env, cmd.ExtraFiles = []string{}, files
		theirs = append(theirs, files...)
	}

	started := make(chan error)
	exited := make(chan syscall.WaitStatus, 1)
	go func() {
		// The thread stays reserved for as long as the game lives: the kernel
		// ties "die with parent" to the creating thread, and the restrictions
		// below apply to this thread and what it starts, not to the shim.
		runtime.LockOSThread()
		dropCapabilities()
		if g.conf.ScopeSockets {
			scopeSockets()
		}
		restore := offerToOOMKiller()
		err := cmd.Start()
		restore()
		for _, f := range theirs {
			f.Close()
		}
		started <- err
		if err == nil {
			exited <- reap(cmd.Process.Pid)
		}
	}()
	if err := <-started; err != nil {
		for _, f := range g.outputs {
			f.Close()
		}
		return nil, fmt.Errorf("could not start %s: %w", filepath.Base(argv[0]), err)
	}
	g.converse(cmd.Process.Pid, input)
	return exited, nil
}

// offerToOOMKiller makes what is started until restore is called a more likely
// victim than the shim. The kernel picks the largest process of the cgroup, and
// for a game made of many small ones that would be us, the only one who can
// tell what happened and restart it. The value is inherited at the fork.
func offerToOOMKiller() (restore func()) {
	const file = "/proc/self/oom_score_adj"
	b, err := os.ReadFile(file)
	own, err2 := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || err2 != nil {
		return func() {}
	}
	theirs := 0
	if own >= 0 {
		theirs = min(own+200, 1000)
	}
	os.WriteFile(file, []byte(strconv.Itoa(theirs)), 0)
	return func() { os.WriteFile(file, b, 0) }
}

// dropCapabilities empties the capability bounding set of this thread. The
// root shim needs a few capabilities, games none.
func dropCapabilities() {
	if os.Geteuid() == 0 {
		for c := range uintptr(64) {
			unix.Prctl(unix.PR_CAPBSET_DROP, c, 0, 0, 0)
		}
	}
}

// scopeSockets cuts this thread and what it starts off abstract unix sockets
// it did not create. They live in the network namespace, which games share
// with the host, so no mount sandbox hides them; on a desktop that includes
// the user's X server. Needs Linux 6.12.
func scopeSockets() error {
	rules := unix.LandlockRulesetAttr{Scoped: unix.LANDLOCK_SCOPE_ABSTRACT_UNIX_SOCKET}
	size := unsafe.Offsetof(rules.Scoped) + unsafe.Sizeof(rules.Scoped)
	fd, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&rules)), size, 0)
	if errno != 0 {
		return errno
	}
	defer unix.Close(int(fd))
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return err
	}
	if _, _, errno := unix.RawSyscall(unix.SYS_LANDLOCK_RESTRICT_SELF, fd, 0, 0); errno != 0 {
		return errno
	}
	return nil
}

// RunScoped runs fn, which starts a process, under the restriction that
// Config.ScopeSockets selects. The driver uses it to find out if that works.
func RunScoped(fn func() ([]byte, error)) (out []byte, err error) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread() // never unlocked: the thread ends with the goroutine
		if err = scopeSockets(); err == nil {
			out, err = fn()
		}
	}()
	<-done
	return out, err
}

// reap waits for the game while collecting orphans it left to us.
func reap(pid int) syscall.WaitStatus {
	for {
		var ws syscall.WaitStatus
		got, err := syscall.Wait4(-1, &ws, 0, nil)
		if got == pid {
			return ws
		}
		if err != nil && !errors.Is(err, syscall.EINTR) {
			return ws
		}
	}
}

// sandboxed returns the bubblewrap processes around the game: our child and
// the init it runs in the new pid namespace.
func (g *game) sandboxed() map[int]bool {
	out := map[int]bool{}
	for _, pid := range g.processes() {
		ppid, _, ok := procStat(pid)
		comm, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
		if ok && string(comm) == "bwrap\n" && (pid == g.pid || ppid == g.pid) {
			out[pid] = true
		}
	}
	return out
}

// handles tells whether a process catches or ignores sig.
func handles(pid int, sig syscall.Signal) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return false
	}
	for line := range strings.Lines(string(b)) {
		name, mask, _ := strings.Cut(line, ":")
		if name == "SigCgt" || name == "SigIgn" {
			if m, err := strconv.ParseUint(strings.TrimSpace(mask), 16, 64); err == nil && m&(1<<(sig-1)) != 0 {
				return true
			}
		}
	}
	return false
}

// ranOut tells whether the game was killed because it needed too much memory.
func (g *game) ranOut() bool { return g.oomKills() > g.oom }

// oomKills reads how often the kernel killed something in our cgroup.
func (g *game) oomKills() int {
	if g.cgroup == "" {
		return 0
	}
	b, _ := os.ReadFile(g.cgroup + "/memory.events")
	for line := range strings.Lines(string(b)) {
		if v, ok := strings.CutPrefix(line, "oom_kill "); ok {
			n, _ := strconv.Atoi(strings.TrimSpace(v))
			return n
		}
	}
	return 0
}

// processes lists everything the game runs: all of our cgroup when it is ours
// alone, otherwise all of our descendants (we are their subreaper).
func (g *game) processes() []int {
	self := os.Getpid()
	if g.cgroup != "" {
		b, err := os.ReadFile(g.cgroup + "/cgroup.procs")
		if err == nil {
			var pids []int
			for f := range strings.FieldsSeq(string(b)) {
				if pid, err := strconv.Atoi(f); err == nil && pid != self && !isZombie(pid) {
					pids = append(pids, pid)
				}
			}
			return pids
		}
	}
	return Descendants(self)
}

func isZombie(pid int) bool {
	_, state, ok := procStat(pid)
	return ok && state == 'Z'
}

// procStat reads parent and state of a process.
func procStat(pid int) (ppid int, state byte, ok bool) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, 0, false
	}
	// "pid (comm) S ppid ...", where comm may contain spaces and parentheses.
	i := strings.LastIndexByte(string(b), ')')
	f := strings.Fields(string(b[i+1:]))
	if i < 0 || len(f) < 2 {
		return 0, 0, false
	}
	ppid, err = strconv.Atoi(f[1])
	return ppid, f[0][0], err == nil
}

// Descendants lists the living children of pid, their children and so on.
func Descendants(pid int) []int {
	entries, _ := os.ReadDir("/proc")
	children := map[int][]int{}
	dead := map[int]bool{}
	for _, e := range entries {
		p, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if ppid, state, ok := procStat(p); ok {
			children[ppid] = append(children[ppid], p)
			dead[p] = state == 'Z'
		}
	}
	var out []int
	for queue := children[pid]; len(queue) > 0; queue = queue[1:] {
		if p := queue[0]; !dead[p] {
			out = append(out, p)
		}
		queue = append(queue, children[queue[0]]...)
	}
	return out
}
