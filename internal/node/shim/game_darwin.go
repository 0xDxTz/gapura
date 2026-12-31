package shim

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const getTermios, setTermios = unix.TIOCGETA, unix.TIOCSETA

// gameFile names the game's process for whoever has to clean up after a shim
// that was killed: macOS does not end the children of a process with it.
const gameFile = "game.json"

type gameProcess struct {
	PID     int          `json:"pid"`
	Started unix.Timeval `json:"started"` // process ids are used again, this pair is not
}

// maxSocketPath is what fits into the address of a unix socket. Only Linux has
// a way around it.
const maxSocketPath = 103

// confinement is empty: macOS has no limits for a group of processes.
type confinement struct{}

func (g *game) confine() string { return "" }

func (g *game) ranOut() bool { return false }

// adopt does nothing. What the game leaves behind goes to launchd here, so it
// is found by its process group instead.
func adopt() {}

// start runs the game and returns a channel that delivers its wait status.
func (g *game) start() (<-chan syscall.WaitStatus, error) {
	KillLeftovers(g.conf.runDir)
	cmd := exec.Command(g.conf.Argv[0], g.conf.Argv[1:]...)
	cmd.Env, cmd.Dir = g.conf.Env, g.conf.Dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	input, theirs, err := g.connect(cmd)
	if err != nil {
		return nil, err
	}
	err = cmd.Start()
	for _, f := range theirs {
		f.Close()
	}
	if err != nil {
		for _, f := range g.outputs {
			f.Close()
		}
		return nil, fmt.Errorf("could not start %s: %w", filepath.Base(g.conf.Argv[0]), err)
	}
	pid := cmd.Process.Pid
	if p, err := unix.SysctlKinfoProc("kern.proc.pid", pid); err == nil {
		writeJSON(filepath.Join(g.conf.runDir, gameFile), gameProcess{pid, p.Proc.P_starttime})
	}
	g.converse(pid, input)
	exited := make(chan syscall.WaitStatus, 1)
	go func() {
		var ws syscall.WaitStatus
		for {
			if _, err := syscall.Wait4(pid, &ws, 0, nil); !errors.Is(err, syscall.EINTR) {
				break
			}
		}
		exited <- ws
	}()
	return exited, nil
}

// KillLeftovers ends a game whose shim is gone.
func KillLeftovers(runDir string) {
	var game gameProcess
	b, err := os.ReadFile(filepath.Join(runDir, gameFile))
	if err != nil || json.Unmarshal(b, &game) != nil || game.PID <= 1 {
		return
	}
	defer os.Remove(filepath.Join(runDir, gameFile))
	if p, err := unix.SysctlKinfoProc("kern.proc.pid", game.PID); err != nil || p.Proc.P_starttime != game.Started {
		return
	}
	for range 100 {
		pids := family(game.PID)
		if len(pids) == 0 {
			return
		}
		for _, pid := range pids {
			syscall.Kill(pid, syscall.SIGKILL)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// sandboxed is empty: there is no sandbox around the game.
func (g *game) sandboxed() map[int]bool { return nil }

// handles tells whether a process catches or ignores sig.
func handles(pid int, sig syscall.Signal) bool {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	return err == nil && (p.Proc.P_sigcatch|p.Proc.P_sigignore)&(1<<(sig-1)) != 0
}

// childPatience is how long a parent waits for the signal while its children
// do not react. Should macOS stop telling who handles what, it still arrives.
const childPatience = 5 * time.Second

// processes lists everything the game runs, except for what left both the
// process group and its parents behind.
func (g *game) processes() []int {
	if g.pid == 0 {
		return nil
	}
	return family(g.pid)
}

// family lists the living members of a process group, and their children.
func family(leader int) []int {
	table, _ := unix.SysctlKinfoProcSlice("kern.proc.all")
	return collect(table, func(p *unix.KinfoProc) bool { return int(p.Eproc.Pgid) == leader })
}

// Descendants lists the living children of pid, their children and so on.
func Descendants(pid int) []int {
	table, _ := unix.SysctlKinfoProcSlice("kern.proc.all")
	return collect(table, func(p *unix.KinfoProc) bool { return int(p.Eproc.Ppid) == pid })
}

const zombie = 5 // SZOMB

func collect(table []unix.KinfoProc, first func(*unix.KinfoProc) bool) []int {
	children := map[int][]*unix.KinfoProc{}
	var queue []*unix.KinfoProc
	for i := range table {
		p := &table[i]
		children[int(p.Eproc.Ppid)] = append(children[int(p.Eproc.Ppid)], p)
		if first(p) {
			queue = append(queue, p)
		}
	}
	var out []int
	seen := map[int]bool{}
	for ; len(queue) > 0; queue = queue[1:] {
		pid := int(queue[0].Proc.P_pid)
		if pid <= 1 || seen[pid] {
			continue
		}
		seen[pid] = true
		if queue[0].Proc.P_stat != zombie {
			out = append(out, pid)
		}
		queue = append(queue, children[pid]...)
	}
	return out
}

func isZombie(pid int) bool {
	_, state, ok := procStat(pid)
	return ok && state == 'Z'
}

// procStat reads parent and state of a process.
func procStat(pid int) (ppid int, state byte, ok bool) {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0, 0, false
	}
	state = 'R'
	if p.Proc.P_stat == zombie {
		state = 'Z'
	}
	return int(p.Eproc.Ppid), state, true
}
