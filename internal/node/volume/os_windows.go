package volume

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/0xDxTz/gapura/internal/platform"
)

// There are no FIFOs in a directory here that could keep us waiting.
const (
	openDir  = 0
	openFile = 0
)

// badName refuses what Windows does not take as the name of one entry: other
// separators, drives and alternate data streams ("a:b"), devices such as CON or
// NUL.txt, and endings that it silently drops, so that "secret." would be
// another name for "secret". os.Root does not let any of them out of the
// volume either; this is so that what our own code compares is what it opens.
func badName(name string) bool {
	if name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `\:*?"<>|`) || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return true
	}
	for i := range len(name) {
		if name[i] < ' ' {
			return true
		}
	}
	return !filepath.IsLocal(name)
}

func notLink(err error) bool { return errors.Is(err, windows.ERROR_NOT_A_REPARSE_POINT) }

// foreign does not matter: a node here has no more rights than its games.
func (f *FS) foreign(fs.FileInfo) bool { return false }

// occupied does not know about holes and compression.
func occupied(info fs.FileInfo) int64 {
	if !info.Mode().IsRegular() {
		return 0
	}
	return info.Size()
}

// Linked never finds a second name, so each counts as a file of its own.
func Linked(fs.FileInfo) (FileID, bool) { return FileID{}, false }

// InUse tells that another program keeps us from a file.
func InUse(err error) bool { return platform.InUse(err) }

// beingDeleted recognises what may only mean that an entry is on its way out.
func beingDeleted(err error) bool { return errors.Is(err, fs.ErrPermission) || InUse(err) }

// errNotDir is what a file is called that should have been a directory. What Go
// calls ENOTDIR here is the error of a path that does not exist.
const errNotDir = windows.ERROR_DIRECTORY

// notADir: Windows does not find the way through something that is not a directory.
func notADir(root *os.Root, name string, err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		if info, serr := root.Stat(name); serr == nil && !info.IsDir() {
			return &fs.PathError{Op: "open", Path: name, Err: errNotDir}
		}
	}
	return err
}

func explainOS(p string, err error) *Error {
	is := func(target error) bool { return errors.Is(err, target) }
	switch {
	case InUse(err):
		return newErr(409, "conflict", err, "%s is in use by the game or another program. Stop the server and try again.", p)
	case is(windows.ERROR_DIR_NOT_EMPTY):
		return newErr(409, "conflict", err, "%s is not empty.", p)
	case is(windows.ERROR_PRIVILEGE_NOT_HELD):
		return newErr(403, "forbidden", err, "Windows does not let this account make links. Turn on Developer Mode in the Windows settings, then try again.")
	case is(windows.ERROR_DISK_FULL), is(windows.ERROR_HANDLE_DISK_FULL):
		return errDiskFull
	case is(windows.ERROR_INVALID_NAME), is(windows.ERROR_FILENAME_EXCED_RANGE):
		return newErr(400, "invalid", err, "Windows does not allow this name.")
	case is(windows.ERROR_CANT_RESOLVE_FILENAME):
		return newErr(400, "invalid", err, "%s is a link that never ends.", p)
	case is(windows.ERROR_DIRECTORY):
		return newErr(400, "invalid", err, "%s is not a folder, or lies inside something that is not one.", p)
	}
	return nil
}

func diskSpace(dir string) (s Space, err error) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return s, err
	}
	var available, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(path, &available, &total, &free); err != nil {
		return s, err
	}
	return Space{Total: int64(total), Free: int64(free), Available: int64(available)}, nil
}
