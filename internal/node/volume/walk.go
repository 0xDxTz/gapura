package volume

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// MaxDepth bounds how many directories a walk holds open.
const MaxDepth = 256

// Entry is one step of a Walk.
type Entry struct {
	Path string // from the volume
	Info fs.FileInfo

	fs   *FS
	dir  *os.Root
	name string
}

// Open opens the entry as a regular file. Its FileInfo is newer than e.Info.
func (e Entry) Open() (*os.File, fs.FileInfo, error) {
	var h *os.File
	var info fs.FileInfo
	err := unless(e.replaced, func() (err error) {
		h, info, err = e.fs.openIn(e.dir, e.name, os.O_RDONLY)
		return err
	})
	return h, info, err
}

func (e Entry) Readlink() (string, error) {
	target, err := e.dir.Readlink(e.name)
	return filepath.ToSlash(target), err
}

// Walk calls fn for name and everything below it, directories before their
// content, in no particular order. The volume itself (".") is not reported.
// Symlinks are reported, never followed. Entries that vanish or change into
// something else meanwhile are skipped, since the game may be running. fn may
// return fs.SkipDir for a directory.
func (f *FS) Walk(ctx context.Context, name string, fn func(Entry) error) error {
	parent, base := path.Split(name)
	dir, err := OpenDir(f.Root, "./"+parent)
	if err != nil {
		return err
	}
	defer dir.Close()
	info, err := dir.Lstat(base)
	if err != nil {
		return err
	}
	e := Entry{name, info, f, dir, base}
	if name != "." {
		if err := fn(e); err != nil {
			if err == fs.SkipDir {
				return nil
			}
			return err
		}
	}
	if !info.IsDir() {
		return nil
	}
	return e.walk(ctx, fn, 0)
}

func (e Entry) walk(ctx context.Context, fn func(Entry) error, depth int) error {
	if depth >= MaxDepth {
		return ErrTooDeep
	}
	var sub *os.Root
	err := unless(e.replaced, func() (err error) {
		sub, err = openSame(e.dir, e.name, e.Info)
		return err
	})
	if gone(err) {
		return nil
	}
	if err != nil {
		return &fs.PathError{Op: "open", Path: e.Path, Err: errors.Unwrap(err)}
	}
	defer sub.Close()
	err = readRoot(sub, func(de fs.DirEntry) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var info fs.FileInfo
		err := unless(e.replaced, func() (err error) {
			info, err = sub.Lstat(de.Name())
			return err
		})
		if gone(err) {
			return nil
		}
		if err != nil {
			return err
		}
		c := Entry{path.Join(e.Path, de.Name()), info, e.fs, sub, de.Name()}
		if err := fn(c); err == fs.SkipDir {
			return nil
		} else if err != nil {
			return err
		}
		if info.IsDir() {
			return c.walk(ctx, fn, depth+1)
		}
		return nil
	})
	if beingDeleted(err) && e.replaced() {
		return nil // the folder itself, while we read it
	}
	return err
}

// unless runs op, which works with something that may be deleted meanwhile.
// Windows keeps what is deleted until its last user has let go of it, and calls
// that a lack of rights; replaced tells it from what really cannot be used.
func unless(replaced func() bool, op func() error) error {
	for try := 0; ; try++ {
		err := op()
		if !beingDeleted(err) {
			return err
		}
		if replaced() {
			return errChanged
		}
		if try == 5 {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// replaced tells whether something else, or nothing, now has the entry's name.
func (e Entry) replaced() bool {
	now, err := e.fs.Root.Lstat(e.Path)
	return errors.Is(err, fs.ErrNotExist) || err == nil && !os.SameFile(now, e.Info)
}

// readRoot calls fn for the entries of an open directory. A directory that is
// deleted meanwhile just ends there: the kernel reports ENOENT for reading one
// that no longer exists. Errors of fn are always returned, since the same code
// from there means something else.
func readRoot(dir *os.Root, fn func(fs.DirEntry) error) error {
	d, err := dir.Open(".")
	if gone(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer d.Close()
	var failed error
	err = readDir(d, func(e fs.DirEntry) error {
		failed = fn(e)
		return failed
	})
	if failed == nil && gone(err) {
		return nil
	}
	return err
}

var errChanged = errors.New("changed while being read")

// openSame opens the directory that info describes, not one swapped in since.
func openSame(parent *os.Root, name string, info fs.FileInfo) (*os.Root, error) {
	sub, err := OpenDir(parent, name)
	if err != nil {
		return nil, err
	}
	if now, err := sub.Stat("."); err != nil || !os.SameFile(now, info) {
		sub.Close()
		return nil, &fs.PathError{Op: "open", Path: name, Err: errChanged}
	}
	return sub, nil
}

// Gone reports that an entry seen a moment ago is no longer what it was.
func Gone(err error) bool { return gone(err) }

func gone(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, errChanged) || errors.Is(err, ErrNotRegular) ||
		errors.Is(err, syscall.ENOTDIR) || errors.Is(err, errNotDir) || errors.Is(err, syscall.EISDIR) || errors.Is(err, syscall.ELOOP) ||
		errors.Is(err, syscall.ENXIO) || errors.Is(err, syscall.ESTALE) || Escapes(err)
}

// Usage measures the disk space a volume occupies. Hard links count once and
// holes in sparse files do not count.
func Usage(ctx context.Context, dir string) (int64, error) {
	f, err := open(Volume{Dir: dir}, nil)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var total int64
	linked := map[FileID]bool{}
	err = f.Walk(ctx, ".", func(e Entry) error {
		if id, ok := Linked(e.Info); ok {
			if linked[id] {
				return nil
			}
			linked[id] = true
		}
		total += occupied(e.Info)
		return nil
	})
	return total, err
}

type FileID struct{ dev, ino uint64 }

// removeDepth is how many levels RemoveAll descends before it moves the rest
// of a tree up.
const removeDepth = 64

// RemoveAll deletes name and everything below it; a missing name is fine.
//
// Unlike os.RemoveAll it needs a fixed number of file descriptors however deep
// a hostile game nested its folders, and it gets past folders without write
// permission.
func RemoveAll(ctx context.Context, root *os.Root, name string) error {
	parent, base := path.Split(name)
	dir, err := OpenDir(root, "./"+parent)
	if gone(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	r := remover{ctx: ctx}
	patience := 20
	// More than one pass is needed when trees were moved up or when the game
	// keeps creating files; the bound ends a race the game could prolong.
	for range 1 << 16 {
		err = dir.Remove(base)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		info, serr := dir.Lstat(base)
		if serr != nil || !info.IsDir() {
			return err
		}
		sub, oerr := r.open(dir, base, info)
		if gone(oerr) {
			continue
		}
		if oerr != nil {
			return oerr
		}
		r.top = sub
		r.failed = nil
		r.removed = false
		eerr := r.empty(sub, "", 1)
		sub.Close()
		if eerr != nil {
			return eerr
		}
		if r.failed != nil && !r.removed {
			if patience--; patience < 0 || !beingDeleted(r.failed) {
				return r.failed
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	return err
}

type remover struct {
	ctx     context.Context
	top     *os.Root
	moved   int
	removed bool  // this pass made progress
	failed  error // first entry this pass could not remove
}

func (r *remover) open(parent *os.Root, name string, info fs.FileInfo) (*os.Root, error) {
	if info.Mode().Perm()&0o700 != 0o700 {
		parent.Chmod(name, 0o700) //nolint:errcheck // opening it tells
	}
	return openSame(parent, name, info)
}

func (r *remover) empty(dir *os.Root, rel string, depth int) error {
	return readRoot(dir, func(e fs.DirEntry) error {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		name := e.Name()
		err := dir.Remove(name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) && e.IsDir() {
			if depth == removeDepth {
				r.moved++
				dir.Chmod(name, 0o700) //nolint:errcheck // moving a directory needs write permission on it
				err = r.top.Rename(path.Join(rel, name), tempPrefix+strconv.Itoa(r.moved))
			} else if info, lerr := dir.Lstat(name); lerr == nil && info.IsDir() {
				sub, oerr := r.open(dir, name, info)
				if oerr != nil {
					err = oerr
				} else {
					eerr := r.empty(sub, path.Join(rel, name), depth+1)
					sub.Close()
					if eerr != nil {
						return eerr
					}
					err = dir.Remove(name)
				}
			}
		}
		if err == nil {
			r.removed = true
		} else if r.failed == nil && !gone(err) {
			r.failed = err
		}
		return nil
	})
}
