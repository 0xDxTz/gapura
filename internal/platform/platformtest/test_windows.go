// Package platformtest hides from tests how systems differ.
package platformtest

import (
	"io/fs"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Mkfifo does nothing: a test that expects trouble with a FIFO gets it from a
// missing file as well.
func Mkfifo(string, uint32) error { return nil }

// Mode is what a file shows that was given this mode: Windows only knows
// whether it may be written.
func Mode(m fs.FileMode) fs.FileMode {
	switch {
	case m.IsDir() && m&0o200 == 0:
		return m.Type() | 0o555
	case m.IsDir():
		return m.Type() | 0o777
	case m&0o200 == 0:
		return m.Type() | 0o444
	}
	return m.Type() | 0o666
}

// Owner is who a file belongs to.
func Owner(fs.FileInfo) (uid, gid int) { return os.Getuid(), os.Getgid() }

// OpenFiles counts the open handles of this process.
func OpenFiles() int {
	var n uint32
	windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount").
		Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&n))) //nolint:errcheck // then it is 0 each time
	return int(n)
}

// Alive tells whether a process exists.
func Alive(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	r, _ := windows.WaitForSingleObject(h, 0)
	return r == uint32(windows.WAIT_TIMEOUT)
}

// Fifos tells whether Mkfifo does anything.
const Fifos = false

// Links tells whether links and holes show in what a file occupies.
const Links = false

// Noise is by how much OpenFiles changes for reasons of the system.
const Noise = 20
