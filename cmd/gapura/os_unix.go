//go:build unix

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/0xDxTz/gapura/internal/brand"
)

const osUsage = ""

// osCommand runs a command that only this system has.
func osCommand([]string) (known bool, err error) { return false, nil }

// started is told when the panel is ready, and prepares for being stopped.
func started(*flags, string, string, func()) {}

func osFlags(*flags) {}

func defaultData() string {
	if home, err := os.UserHomeDir(); err == nil && os.Geteuid() != 0 {
		return filepath.Join(home, ".local", "share", brand.Slug)
	}
	return "/var/lib/" + brand.Slug
}

// checkOwner insists on being the same user as the panel: files that root
// leaves behind would lock it out.
func checkOwner(data string, info fs.FileInfo) error {
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("%s belongs to user id %d; run this command as that user (sudo -u '#%d' gapura …)", data, st.Uid, st.Uid)
	}
	return nil
}

// limitSocket makes unix sockets accessible to owner and group only. The mask
// counts for the whole process, but nothing else has started yet.
func limitSocket() (restore func()) {
	old := syscall.Umask(0o117)
	return func() { syscall.Umask(old) }
}
