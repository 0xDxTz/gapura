package backup

import (
	"runtime"

	"golang.org/x/sys/windows"
)

// lowerPriority makes the calling goroutine yield CPU and disk to the games.
// The goroutine keeps its thread to itself, which ends with it, so nothing
// else inherits the priority.
func lowerPriority() {
	runtime.LockOSThread()
	const modeBackgroundBegin = 0x00010000
	windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadPriority").
		Call(uintptr(windows.CurrentThread()), modeBackgroundBegin) //nolint:errcheck // failing to be nice is no reason to fail
}

// swap would exchange two directories in one step, which Windows cannot.
func swap(string, string) (bool, error) { return false, nil }
