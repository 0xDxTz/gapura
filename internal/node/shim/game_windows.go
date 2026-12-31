package shim

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")

// maxSocketPath is what fits into the address of a unix socket. Only Linux has
// a way around it.
const maxSocketPath = 107

// confinement is the job object that holds every process of the game, however
// far it forks. Windows ends them all when our handle to it closes, so they do
// not outlive a shim that was killed.
type confinement struct {
	job    windows.Handle
	hitMax atomic.Bool // the game was refused memory
}

func (g *game) confine() string { return "" }

func (g *game) ranOut() bool { return g.hitMax.Load() }

func adopt() {}

// JobName is how the node finds the job object of a shim.
func JobName(shimPID int) string { return fmt.Sprintf(`Global\gapura-shim-%d`, shimPID) }

func (g *game) makeJob() error {
	name, err := windows.UTF16PtrFromString(JobName(os.Getpid()))
	if err != nil {
		return err
	}
	if g.job, err = windows.CreateJobObject(nil, name); err != nil {
		return err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE |
		windows.JOB_OBJECT_LIMIT_DIE_ON_UNHANDLED_EXCEPTION // no window that asks somebody who is not there
	if g.conf.MemoryMB > 0 {
		limits.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_JOB_MEMORY
		limits.JobMemoryLimit = uintptr(jobMemory(g.conf.MemoryMB)) << 20
	}
	if _, err := windows.SetInformationJobObject(g.job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return err
	}
	if g.conf.CPUPercent > 0 {
		const enable, hardCap = 1, 4
		rate := struct{ flags, rate uint32 }{enable | hardCap, cpuRate(g.conf.CPUPercent, processors())}
		if _, err := windows.SetInformationJobObject(g.job, windows.JobObjectCpuRateControlInformation,
			uintptr(unsafe.Pointer(&rate)), uint32(unsafe.Sizeof(rate))); err != nil {
			g.hub.say("Windows does not limit the processor for this server: " + err.Error())
		}
	}
	return g.watchMemory()
}

// jobMemory is the limit for a server of so many MB. Linux counts the memory
// that is used and Windows what was promised, which for the same game is more.
func jobMemory(mb int) int { return mb + max(mb/4, 256) }

// cpuRate turns percent of one processor into what Windows wants: hundredths
// of a percent of the whole machine.
func cpuRate(percent, processors int) uint32 {
	return uint32(min(max(percent*100/processors, 1), 10_000))
}

func processors() int {
	const allGroups = 0xffff
	return max(int(windows.GetActiveProcessorCount(allGroups)), 1)
}

// afterRefusal is how long a game may go on that was refused memory. Most end
// by themselves and say why.
const afterRefusal = 5 * time.Second

// watchMemory learns from the job object when it refuses memory. Windows kills
// nobody then, and a program can hang when it cannot even get what it needs to
// end. So we do what Linux does at once.
func (g *game) watchMemory() error {
	port, err := windows.CreateIoCompletionPort(windows.InvalidHandle, 0, 0, 1)
	if err != nil {
		return err
	}
	link := struct{ key, port windows.Handle }{g.job, port}
	if _, err := windows.SetInformationJobObject(g.job, windows.JobObjectAssociateCompletionPortInformation,
		uintptr(unsafe.Pointer(&link)), uint32(unsafe.Sizeof(link))); err != nil {
		return err
	}
	go func() {
		const jobMemoryLimit = 10 // JOB_OBJECT_MSG_JOB_MEMORY_LIMIT
		for {
			var message uint32
			var key uintptr
			var data *windows.Overlapped
			if windows.GetQueuedCompletionStatus(port, &message, &key, &data, windows.INFINITE) != nil {
				return
			}
			if message == jobMemoryLimit && !g.hitMax.Swap(true) {
				time.AfterFunc(afterRefusal, g.killAll)
			}
		}
	}()
	return nil
}

// start runs the game and returns a channel that delivers its wait status.
func (g *game) start() (<-chan syscall.WaitStatus, error) {
	if err := g.makeJob(); err != nil {
		return nil, fmt.Errorf("could not set the limits of the server: %w", err)
	}
	// Whoever started us may have turned Ctrl+C off, and the game would inherit
	// that. It is how the game is asked to stop.
	kernel32.NewProc("SetConsoleCtrlHandler").Call(0, 0) //nolint:errcheck // then it is stopped the hard way

	cmd := exec.Command(g.conf.Argv[0], g.conf.Argv[1:]...)
	cmd.Env, cmd.Dir = g.conf.Env, g.conf.Dir
	// Suspended, or it could start others before it is in the job.
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_SUSPENDED}
	input, theirs, err := g.connectPipes(cmd)
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err == nil {
		if err = g.admit(cmd.Process.Pid); err != nil {
			cmd.Process.Kill()
			cmd.Process.Wait()
		}
	}
	for _, f := range theirs {
		f.Close()
	}
	if err != nil {
		for _, f := range g.outputs {
			f.Close()
		}
		return nil, fmt.Errorf("could not start %s: %w", filepath.Base(g.conf.Argv[0]), err)
	}
	g.converse(cmd.Process.Pid, input)
	exited := make(chan syscall.WaitStatus, 1)
	go func() {
		ws := syscall.WaitStatus{ExitCode: 1}
		if state, err := cmd.Process.Wait(); err == nil {
			ws = state.Sys().(syscall.WaitStatus)
		}
		exited <- ws
	}()
	return exited, nil
}

// admit puts a suspended process into the job and lets it run.
func (g *game) admit(pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(g.job, h); err != nil {
		return err
	}
	threads, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(threads)
	entry := windows.ThreadEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))
	resumed := false
	for err = windows.Thread32First(threads, &entry); err == nil; err = windows.Thread32Next(threads, &entry) {
		if entry.OwnerProcessID != uint32(pid) {
			continue
		}
		t, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		_, err = windows.ResumeThread(t)
		windows.CloseHandle(t)
		if err != nil {
			return err
		}
		resumed = true
	}
	if !resumed {
		return errors.New("its first thread was not found")
	}
	return nil
}

func signalNumber(string) syscall.Signal { return syscall.SIGINT }

func signalName(sig syscall.Signal) string {
	switch sig {
	case syscall.SIGINT:
		return "SIGINT"
	case syscall.SIGKILL:
		return "SIGKILL"
	}
	return ""
}

// signal presses Ctrl+C, the one wish to stop that Windows passes on. It
// reaches everybody on our hidden console; we ignore it ourselves.
func (g *game) signal(syscall.Signal) {
	if isShell(g.conf.Argv[0]) && g.signalScripts() {
		return
	}
	if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, 0); err != nil {
		g.hub.say("The server could not be asked to stop: " + err.Error())
	}
}

// signalScripts interrupts a game that is nothing but shell scripts, and reports
// whether it was one. Programs of MSYS2 only listen to Ctrl+C in a terminal, but
// have signals among themselves. A script that waits for a Windows program must
// not get any: it would take that along at once.
func (g *game) signalScripts() bool {
	tools := filepath.Dir(g.conf.Argv[0])
	sent := map[int]bool{}
	for range 40 { // one that has only just started does not take signals yet
		for _, pid := range JobProcesses(g.job) {
			image := program(pid)
			if image == "" || strings.EqualFold(filepath.Base(image), "conhost.exe") {
				continue // it just ended, or belongs to Windows
			}
			if !strings.EqualFold(filepath.Dir(image), tools) {
				return len(sent) > 0
			}
			if sent[pid] {
				continue
			}
			kill := exec.Command(filepath.Join(tools, "kill.exe"), "--winpid", "-INT", strconv.Itoa(pid))
			kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			sent[pid] = kill.Run() == nil
		}
		if sent[g.pid] || g.hub.snapshot().Exit != nil {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func isShell(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	return name == "sh.exe" || name == "bash.exe"
}

// program is the file a process runs.
func program(pid int) string {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(p)
	b := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(b))
	if windows.QueryFullProcessImageName(p, 0, &b[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(b[:n])
}

// killed is the exit code of what we end, as a shell would report it.
const killed = 128 + 9

// killAll ends every process of the game, however far it forked.
func (g *game) killAll() {
	for range 100 {
		if len(JobProcesses(g.job)) == 0 {
			return
		}
		windows.TerminateJobObject(g.job, killed)
		time.Sleep(20 * time.Millisecond)
	}
}

// JobProcesses lists the living processes in a job.
func JobProcesses(job windows.Handle) []int {
	var list struct {
		assigned, listed uint32
		ids              [4096]uintptr
	}
	err := windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList,
		uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil)
	if err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
		return nil
	}
	pids := make([]int, list.listed)
	for i := range pids {
		pids[i] = int(list.ids[i])
	}
	return pids
}

// timed gives reads of a pipe a deadline, which Windows does not have for the
// pipes that programs get as their output.
func timed(f *os.File) output {
	p := &pipe{file: f, chunks: make(chan []byte)}
	go func() {
		defer close(p.chunks)
		for {
			b := make([]byte, 16<<10)
			n, err := f.Read(b)
			if n > 0 {
				p.chunks <- b[:n]
			}
			if err != nil {
				return
			}
		}
	}()
	return p
}

type pipe struct {
	file     *os.File
	chunks   chan []byte
	rest     []byte
	deadline time.Time
}

func (p *pipe) SetReadDeadline(t time.Time) error { p.deadline = t; return nil }

func (p *pipe) Close() error { return p.file.Close() }

func (p *pipe) Read(b []byte) (int, error) {
	if len(p.rest) == 0 {
		var late <-chan time.Time
		if !p.deadline.IsZero() {
			t := time.NewTimer(time.Until(p.deadline))
			defer t.Stop()
			late = t.C
		}
		select {
		case chunk, ok := <-p.chunks:
			if !ok {
				return 0, os.ErrClosed
			}
			p.rest = chunk
		case <-late:
			return 0, os.ErrDeadlineExceeded
		}
	}
	n := copy(b, p.rest)
	p.rest = p.rest[n:]
	return n, nil
}
