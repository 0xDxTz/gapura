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
		prioDarwinThread     = 3 // the calling thread
		prioDarwinBackground = 0x1000
	)
	unix.Setpriority(prioDarwinThread, 0, prioDarwinBackground) // failing to be nice is no reason to fail
}

// swap exchanges two directories in one atomic step. It reports false when
// this file system cannot do that.
func swap(a, b string) (bool, error) {
	err := unix.RenamexNp(a, b, unix.RENAME_SWAP)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EINVAL) {
		return false, nil
	}
	return err == nil, err
}
