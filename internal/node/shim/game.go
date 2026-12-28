package shim

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

const (
	promptDelay        = 250 * time.Millisecond
	defaultStopTimeout = 30 * time.Second
	stdinQueue         = 64
)

type game struct {
	conf   Config
	hub    *hub
	cgroup string // own cgroup directory, "" when shared with others

	pid     int
	stdin   chan string
	readers sync.WaitGroup
	outputs []*os.File
	oom     int // oom_kill counter before the start

	mu     sync.Mutex
	reason string // why it is stopping
	killed bool
}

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
	g.pid = cmd.Process.Pid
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
	return exited, nil
}

// connect sets up stdio. theirs are the game's ends, closed after the start.
func (g *game) connect(cmd *exec.Cmd) (input *os.File, theirs []*os.File, err error) {
	if g.conf.Kind == KindInstall { // nothing can answer a question here
		null, err := os.Open(os.DevNull)
		if err != nil {
			return nil, nil, err
		}
		cmd.Stdin, theirs = null, append(theirs, null)
	} else if g.conf.TTY {
		master, tty, err := pty.Open()
		if err != nil {
			return nil, nil, err
		}
		pty.Setsize(tty, &pty.Winsize{Rows: 50, Cols: 250}) // wide: programs wrap at the edge
		if t, err := unix.IoctlGetTermios(int(tty.Fd()), unix.TCGETS); err == nil {
			t.Lflag &^= unix.ECHO // commands are already shown as "in" lines
			unix.IoctlSetTermios(int(tty.Fd()), unix.TCSETS, t)
		}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
		cmd.SysProcAttr.Setctty = true
		// pty leaves the master in blocking mode, where read deadlines (and so
		// prompts) do not work. A fresh handle in non-blocking mode has them.
		fd, err := unix.FcntlInt(master.Fd(), unix.F_DUPFD_CLOEXEC, 0)
		if err == nil {
			err = unix.SetNonblock(fd, true)
		}
		if err != nil {
			return nil, nil, err
		}
		master.Close()
		master = os.NewFile(uintptr(fd), "ptmx")
		g.outputs = []*os.File{master}
		return master, []*os.File{tty}, nil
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
		g.outputs, theirs = append(g.outputs, r), append(theirs, w)
	}
	return input, theirs, nil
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

func (g *game) read(stream string, f *os.File) {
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
	sig := unix.SignalNum(g.conf.Stop.Signal)
	if sig == 0 {
		sig = syscall.SIGTERM
	}
	go g.signal(sig)
}

// signal delivers the stop signal to whatever the start command launched, so
// that wrapper scripts need no special care. A process that has children and
// would simply die of the signal, like a shell waiting for the real server,
// is spared until the others are gone: its death would end the sandbox, or
// this shim's interest, while the server is still saving.
func (g *game) signal(sig syscall.Signal) {
	spared := g.sandboxed()
	pids := g.processes()
	parents := map[int]bool{}
	for _, pid := range pids {
		if ppid, _, ok := procStat(pid); ok {
			parents[ppid] = true
		}
	}
	var sent []int
	for _, pid := range pids {
		if !spared[pid] && (!parents[pid] || handles(pid, sig)) {
			syscall.Kill(pid, sig)
			sent = append(sent, pid)
		}
	}
	for g.hub.snapshot().Exit == nil {
		time.Sleep(50 * time.Millisecond)
		if slices.ContainsFunc(sent, func(pid int) bool { return syscall.Kill(pid, 0) == nil && !isZombie(pid) }) {
			continue
		}
		for _, pid := range g.processes() { // including what a restart loop just started
			if !spared[pid] {
				syscall.Kill(pid, sig)
			}
		}
		return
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

// killAll ends every process of the game, however far it forked.
func (g *game) killAll() {
	for range 100 {
		pids := g.processes()
		if len(pids) == 0 {
			return
		}
		for _, pid := range pids {
			syscall.Kill(pid, syscall.SIGKILL)
		}
		time.Sleep(20 * time.Millisecond)
	}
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
	if name := unix.SignalName(sig); name != "" {
		e.Signal = name
	}
	e.OutOfMemory = e.Code != 0 && !g.killed && g.oomKills() > g.oom
	return e
}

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
