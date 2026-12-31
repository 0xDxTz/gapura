package node

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/0xDxTz/gapura/internal/node/shim"
)

// procTable needs no reading of all processes: every game has a job object.
type procTable struct{}

func readProcTable() *procTable { return &procTable{} }

// usage tells what the game of a shim uses.
func (*procTable) usage(shimPID int) (u usage, ok bool) {
	name, err := windows.UTF16PtrFromString(shim.JobName(shimPID))
	if err != nil {
		return u, false
	}
	const jobObjectQuery = 4
	h, _, _ := kernel32.NewProc("OpenJobObjectW").Call(jobObjectQuery, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return u, false
	}
	job := windows.Handle(h)
	defer windows.CloseHandle(job)
	var times struct { // JOBOBJECT_BASIC_ACCOUNTING_INFORMATION
		user, kernel int64 // in units of 100 ns
		_            [2]int64
		_            [4]uint32
	}
	if err := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation,
		uintptr(unsafe.Pointer(&times)), uint32(unsafe.Sizeof(times)), nil); err != nil {
		return u, false
	}
	u.cpu = time.Duration(times.user+times.kernel) * 100
	for _, pid := range shim.JobProcesses(job) {
		u.processes++
		u.memory += workingSet(pid)
	}
	return u, true
}

func workingSet(pid int) int64 {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(p)
	var m struct { // PROCESS_MEMORY_COUNTERS
		size, faults  uint32
		peak, working uintptr
		_             [6]uintptr
	}
	m.size = uint32(unsafe.Sizeof(m))
	if ok, _, _ := kernel32.NewProc("K32GetProcessMemoryInfo").Call(uintptr(p), uintptr(unsafe.Pointer(&m)), uintptr(m.size)); ok == 0 {
		return 0
	}
	return int64(m.working)
}
