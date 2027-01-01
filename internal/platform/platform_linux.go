package platform

import (
	"os"
	"strings"
)

// Name is the system this program was built for.
const Name = Linux

// Rename is os.Rename.
func Rename(from, to string) error { return os.Rename(from, to) }

// Patiently runs a change to a file or directory, which Windows wants to be
// tried more than once.
func Patiently(change func() error) error { return change() }

// MkdirPrivate makes a directory that only its owner can look into.
func MkdirPrivate(dir string) error { return os.MkdirAll(dir, 0o700) }

// Release is what the system calls itself, and its kernel.
func Release() (name, kernel string) {
	name = "Linux"
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for line := range strings.Lines(string(b)) {
			if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
				name = strings.Trim(strings.TrimSpace(v), `"'`)
			}
		}
	}
	b, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	return name, strings.TrimSpace(string(b))
}
