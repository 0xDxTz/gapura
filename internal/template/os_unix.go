//go:build unix

package template

import (
	"os"
	"syscall"
)

// A game could leave a FIFO in place of its config and hang us forever.
const nonBlocking = syscall.O_NONBLOCK

func chownLike(chown func(uid, gid int) error, like os.FileInfo) error {
	st, ok := like.Sys().(*syscall.Stat_t)
	if !ok || os.Geteuid() != 0 {
		return nil // only root can give files away, and only root needs to
	}
	return chown(int(st.Uid), int(st.Gid))
}
