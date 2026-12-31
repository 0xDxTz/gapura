//go:build unix

package volume

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// How files and directories are opened: never waiting for the other end of a
// FIFO, and never becoming the owner of a terminal.
const (
	openDir  = syscall.O_DIRECTORY | syscall.O_NONBLOCK
	openFile = syscall.O_NONBLOCK | syscall.O_NOCTTY
)

// badName is for systems where a name can mean more than an entry of its
// directory. Here, "/" and the zero byte are all that is special.
func badName(string) bool { return false }

// notLink recognises what Readlink says about anything but a link.
func notLink(err error) bool { return errors.Is(err, syscall.EINVAL) }

// foreign spots a hard link to a file of somebody else. The node may be root
// and must not lend its rights to a game that linked such a file here.
func (f *FS) foreign(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && f.vol.Chown && st.Nlink > 1 && int(st.Uid) != f.vol.UID
}

// occupied is the disk space of one file, without the holes in it.
func occupied(info fs.FileInfo) int64 { return info.Sys().(*syscall.Stat_t).Blocks * 512 }

// Linked identifies a regular file that has more than one name.
func Linked(info fs.FileInfo) (FileID, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || st.Nlink < 2 {
		return FileID{}, false
	}
	return FileID{uint64(st.Dev), st.Ino}, true
}

// InUse tells that another program keeps us from a file, which only Windows does.
func InUse(error) bool { return false }

// beingDeleted recognises what may only mean that an entry is on its way out,
// which here it is not: a deleted entry is gone at once.
func beingDeleted(error) bool { return false }

// errNotDir is what a file is called that should have been a directory.
const errNotDir = syscall.ENOTDIR

// notADir helps where opening a file as a directory does not say what is wrong.
func notADir(_ *os.Root, _ string, err error) error { return err }

// explainOS adds what only some systems report.
func explainOS(_ string, err error) *Error {
	if errors.Is(err, syscall.EILSEQ) { // macOS wants UTF-8
		return newErr(400, "invalid", err, "This system does not allow this name.")
	}
	return nil
}

func diskSpace(dir string) (Space, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return Space{}, err
	}
	size := int64(st.Bsize)
	return Space{Total: int64(st.Blocks) * size, Free: int64(st.Bfree) * size, Available: int64(st.Bavail) * size,
		Files: int64(st.Files), FreeFiles: int64(st.Ffree)}, nil
}
