package backup

import (
	"errors"
	"runtime"

	"golang.org/x/sys/unix"
)

// lowerPriority makes the calling goroutine yield CPU and disk to the games.
// The goroutine keeps its thread to itself, which ends with it, so nothing
// else inherits the priority.
func lowerPriority() {
	runtime.LockOSThread()
	const (
		ioprioWhoProcess = 1
		bestEffortLowest = 2<<13 | 7
	)
	// Failing to be nice is no reason to fail.
	unix.Setpriority(unix.PRIO_PROCESS, unix.Gettid(), 10)
	unix.Syscall(unix.SYS_IOPRIO_SET, ioprioWhoProcess, uintptr(unix.Gettid()), bestEffortLowest)
}

// swap exchanges two directories in one atomic step. It reports false when
// this file system cannot do that.
func swap(a, b string) (bool, error) {
	err := unix.Renameat2(unix.AT_FDCWD, a, unix.AT_FDCWD, b, unix.RENAME_EXCHANGE)
	if errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) {
		return false, nil
	}
	return err == nil, err
}
