package platform

import (
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// Name is the system this program was built for.
const Name = MacOS

// Rename is os.Rename.
func Rename(from, to string) error { return os.Rename(from, to) }

// Patiently runs a change to a file or directory, which Windows wants to be
// tried more than once.
func Patiently(change func() error) error { return change() }

// MkdirPrivate makes a directory that only its owner can look into.
func MkdirPrivate(dir string) error { return os.MkdirAll(dir, 0o700) }

// Release is what the system calls itself, and its kernel.
func Release() (name, kernel string) {
	version, _ := unix.Sysctl("kern.osproductversion")
	kernel, _ = unix.Sysctl("kern.osrelease")
	return strings.TrimSpace("macOS " + version), kernel
}
