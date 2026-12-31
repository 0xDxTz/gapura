//go:build unix

package shim

import (
	"os"
	"os/exec"
	"slices"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// timed returns f, whose reads can have a deadline as they are.
func timed(f *os.File) output { return f }

// connect sets up stdio. theirs are the game's ends, closed after the start.
func (g *game) connect(cmd *exec.Cmd) (input *os.File, theirs []*os.File, err error) {
	if g.conf.Kind == KindInstall || !g.conf.TTY {
		return g.connectPipes(cmd)
	}
	master, tty, err := pty.Open()
	if err != nil {
		return nil, nil, err
	}
	pty.Setsize(tty, &pty.Winsize{Rows: 50, Cols: 250}) // wide: programs wrap at the edge
	if t, err := unix.IoctlGetTermios(int(tty.Fd()), getTermios); err == nil {
		t.Lflag &^= unix.ECHO // commands are already shown as "in" lines
		unix.IoctlSetTermios(int(tty.Fd()), setTermios, t)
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
	g.outputs = []output{master}
	return master, []*os.File{tty}, nil
}

func signalNumber(name string) syscall.Signal {
	if sig := unix.SignalNum(name); sig != 0 {
		return sig
	}
	return syscall.SIGTERM
}

func signalName(sig syscall.Signal) string { return unix.SignalName(sig) }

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
	began := time.Now()
	for g.hub.snapshot().Exit == nil {
		time.Sleep(50 * time.Millisecond)
		if time.Since(began) < childPatience && slices.ContainsFunc(sent, func(pid int) bool { return syscall.Kill(pid, 0) == nil && !isZombie(pid) }) {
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
