//go:build unix

// Package platformtest hides from tests how systems differ.
package platformtest

import (
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// Mkfifo makes a FIFO, where there is such a thing in a directory.
func Mkfifo(path string, mode uint32) error { return unix.Mkfifo(path, mode) }

// Mode is what a file shows that was given this mode.
func Mode(m fs.FileMode) fs.FileMode { return m }

// Owner is who a file belongs to.
func Owner(info fs.FileInfo) (uid, gid int) {
	st := info.Sys().(*syscall.Stat_t)
	return int(st.Uid), int(st.Gid)
}

// OpenFiles counts the open files of this process.
func OpenFiles() int {
	entries, _ := os.ReadDir("/dev/fd")
	return len(entries)
}

// Alive tells whether a process exists.
func Alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

// Fifos tells whether Mkfifo does anything.
const Fifos = true

// Links tells whether links and holes show in what a file occupies.
const Links = true

// Noise is by how much OpenFiles changes for reasons of the system.
const Noise = 0
