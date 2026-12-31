//go:build unix

package node

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/0xDxTz/gapura/internal/node/shim"
)

// endFamily kills a shim with its game.
func endFamily() {
	for _, p := range append(shim.Descendants(os.Getpid()), os.Getpid()) {
		syscall.Kill(p, syscall.SIGKILL)
	}
}

func TestLockIsFreeAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	f, err := lockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockFile(path); err == nil {
		t.Fatal("locked twice")
	}
	// What a child has between fork and exec.
	child, err := unix.Dup(int(f.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(child)
	if err := unlockFile(f); err != nil {
		t.Fatal(err)
	}
	if f, err = lockFile(path); err != nil {
		t.Fatal(err)
	}
	f.Close()
}
