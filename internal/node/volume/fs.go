package volume

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

// FS works on one volume. The game and its user act inside the directory at
// the same time and may be hostile, so:
//   - every path goes through os.Root, which no symlink can leave;
//   - files are opened non-blocking and checked afterwards, never before, so
//     a FIFO put in place of a file cannot hang the node;
//   - ownership and modes are changed on open descriptors, not names;
//   - directories are only opened with OpenDir, never with Root.OpenRoot,
//     which blocks on a FIFO.
//
// Names are relative to the volume and "." is the volume itself; see Clean.
type FS struct {
	Root   *os.Root
	vol    Volume
	budget *budget
}

func Open(v Volume) (*FS, error) {
	return open(v, newBudget(v))
}

func open(v Volume, b *budget) (*FS, error) {
	root, err := os.OpenRoot(v.Dir)
	if err != nil {
		return nil, err
	}
	return &FS{root, v, b}, nil
}

// Reopen opens the volume's current directory (a restore may have swapped it)
// and keeps counting against the same disk limit.
func (f *FS) Reopen() (*FS, error) { return open(f.vol, f.budget) }

// Sub is a view of a directory that cannot reach the rest of the volume.
func (f *FS) Sub(name string) (*FS, error) {
	root, err := OpenDir(f.Root, name)
	if err != nil {
		return nil, err
	}
	return &FS{root, f.vol, f.budget}, nil
}

func (f *FS) Close() error { return f.Root.Close() }

// OpenDir opens a directory without ever blocking: the "/." makes os.Root
// treat name as an intermediate component, opened with O_DIRECTORY.
func OpenDir(root *os.Root, name string) (*os.Root, error) {
	dir, err := root.OpenRoot(name + "/.")
	if err != nil {
		return nil, notADir(root, name, err)
	}
	return dir, nil
}

// Clean turns a path from a user into a name inside the volume.
func Clean(p string) (string, error) {
	if strings.IndexByte(p, 0) >= 0 {
		return "", Invalid("A path cannot contain a zero byte.")
	}
	if len(p) > 4096 {
		return "", Invalid("This path is too long.")
	}
	if p = path.Clean("/" + p)[1:]; p == "" {
		p = "."
	}
	return p, CheckName(p)
}

// CheckName refuses a cleaned name that this system would not take literally.
func CheckName(name string) error {
	for part := range strings.SplitSeq(name, "/") {
		if badName(part) {
			return Invalid("Windows does not allow the name %s.", strings.ToValidUTF8(part, "?"))
		}
	}
	return nil
}

// Display is how a name appears in JSON: "/"-rooted, with every byte that is
// not UTF-8 replaced. Find reverses it.
func Display(name string) string {
	if name == "." {
		return "/"
	}
	return "/" + string([]rune(name))
}

// Find is Clean for a path that came from Display. Games do create names that
// are not UTF-8 and JSON cannot carry them, so a replacement character that
// matches nothing literally stands for the one entry displayed that way.
func (f *FS) Find(p string) (string, error) {
	name, err := Clean(p)
	if err != nil || !strings.ContainsRune(name, '\uFFFD') {
		return name, err
	}
	if _, err := f.Root.Lstat(name); err == nil {
		return name, nil
	}
	found := "."
	for part := range strings.SplitSeq(name, "/") {
		next := path.Join(found, part)
		if _, err := f.Root.Lstat(next); err != nil && strings.ContainsRune(part, '\uFFFD') {
			match := ""
			err := f.ReadDir(found, func(e fs.DirEntry) error {
				if Display(e.Name()) != "/"+part {
					return nil
				}
				if match != "" {
					return Conflict("More than one entry looks like %s. Use SFTP to tell them apart.", Display(next))
				}
				match = e.Name()
				return nil
			})
			if err != nil {
				return "", err
			}
			if match != "" {
				next = path.Join(found, match)
			}
		}
		found = next
	}
	return found, nil
}

// ReadDir calls fn for the entries of a directory in no particular order,
// without holding them all in memory.
func (f *FS) ReadDir(name string, fn func(fs.DirEntry) error) error {
	d, err := f.Root.OpenFile(name, os.O_RDONLY|openDir, 0)
	if err != nil {
		return err
	}
	defer d.Close()
	return readDir(d, fn)
}

func readDir(d *os.File, fn func(fs.DirEntry) error) error {
	for {
		entries, err := d.ReadDir(512)
		for _, e := range entries {
			if err := fn(e); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) || (err == nil && len(entries) == 0) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// OpenFile opens an existing regular file with os.O_RDONLY, O_WRONLY or O_RDWR.
func (f *FS) OpenFile(name string, flag int) (*os.File, fs.FileInfo, error) {
	return f.openIn(f.Root, name, flag)
}

func (f *FS) openIn(dir *os.Root, name string, flag int) (*os.File, fs.FileInfo, error) {
	h, err := dir.OpenFile(name, flag|openFile, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := h.Stat()
	switch {
	case err != nil:
	case info.IsDir():
		err = &fs.PathError{Op: "open", Path: name, Err: syscall.EISDIR}
	case !info.Mode().IsRegular():
		err = &fs.PathError{Op: "open", Path: name, Err: ErrNotRegular}
	case f.foreign(info):
		err = &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	if err != nil {
		h.Close()
		return nil, nil, err
	}
	return h, info, nil
}

// Create makes a new file; it fails when the name is taken.
func (f *FS) Create(name string, perm fs.FileMode) (*os.File, error) {
	h, err := f.Root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	if f.vol.Chown {
		err = h.Chown(f.vol.UID, f.vol.GID)
	}
	if err == nil {
		err = h.Chmod(perm.Perm())
	}
	if err != nil {
		h.Close()
		f.Root.Remove(name)
		return nil, err
	}
	return h, nil
}

// Mkdir makes one directory; it fails when the name is taken.
func (f *FS) Mkdir(name string, perm fs.FileMode) error {
	if err := f.Root.Mkdir(name, 0o700); err != nil {
		return err
	}
	d, err := OpenDir(f.Root, name)
	if err != nil {
		return err
	}
	defer d.Close()
	if f.vol.Chown {
		if err := d.Chown(".", f.vol.UID, f.vol.GID); err != nil {
			return err
		}
	}
	return d.Chmod(".", perm.Perm())
}

// MkdirAll makes a directory and its missing parents.
func (f *FS) MkdirAll(name string) error {
	info, err := f.Root.Stat(name)
	if err == nil {
		if !info.IsDir() {
			return &fs.PathError{Op: "mkdir", Path: name, Err: syscall.ENOTDIR}
		}
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) || name == "." {
		return err
	}
	if err := f.MkdirAll(path.Dir(name)); err != nil {
		return err
	}
	err = f.Mkdir(name, 0o755)
	if errors.Is(err, fs.ErrExist) { // somebody was faster
		if info, serr := f.Root.Stat(name); serr == nil && info.IsDir() {
			return nil
		}
	}
	return err
}

// Symlink makes a symbolic link. Nothing on the node can follow it out of the
// volume, whatever its target.
func (f *FS) Symlink(target, name string) error {
	if err := f.Root.Symlink(filepath.FromSlash(target), name); err != nil {
		return err
	}
	if f.vol.Chown {
		return f.Root.Lchown(name, f.vol.UID, f.vol.GID)
	}
	return nil
}

// Chmod sets permission bits on a file or directory; setuid, setgid and sticky
// are always dropped.
func (f *FS) Chmod(name string, perm fs.FileMode) error {
	if f.vol.Chown {
		info, err := f.Root.Stat(name)
		if err != nil {
			return err
		}
		if !info.IsDir() && f.foreign(info) {
			return &fs.PathError{Op: "chmod", Path: name, Err: fs.ErrPermission}
		}
	}
	return f.Root.Chmod(name, perm.Perm())
}

// Readlink returns the target of a link, with slashes on every system.
func (f *FS) Readlink(name string) (string, error) {
	target, err := f.Root.Readlink(name)
	return filepath.ToSlash(target), err
}

const tempPrefix = ".gapura-tmp-"

// TempName is a fresh name in dir for work in progress. Temporary entries live
// next to their destination so that a rename finishes the job atomically.
func TempName(dir string) string {
	if dir == "." {
		return tempPrefix + rand.Text()
	}
	return dir + "/" + tempPrefix + rand.Text() // dir may contain "..", see Follow
}

// IsTemp reports whether a base name came from TempName.
func IsTemp(base string) bool { return strings.HasPrefix(base, tempPrefix) }

// Follow resolves name while it is a symlink, so that replacing a linked file
// replaces its content and not the link. The result may contain ".." and must
// be split with Split: only os.Root knows what ".." means after a link.
func (f *FS) Follow(name string) (string, error) {
	for range 40 {
		target, err := f.Readlink(name)
		if notLink(err) || errors.Is(err, fs.ErrNotExist) {
			return name, nil // not a link, or nothing there yet
		}
		if err != nil {
			return "", err
		}
		if filepath.VolumeName(target) != "" {
			return "", Invalid("%s leads outside the server's directory.", Display(name))
		}
		target = strings.TrimRight(target, "/")
		if dir, _ := Split(name); target != "" && target[0] != '/' && dir != "." {
			target = dir + "/" + target
		}
		if target == "" || target[0] == '/' {
			return "", Invalid("%s leads outside the server's directory.", Display(name))
		}
		name = target
	}
	return "", &fs.PathError{Op: "open", Path: name, Err: syscall.ELOOP}
}

// Split separates the parent directory from the last element.
func Split(name string) (dir, base string) {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[:i], name[i+1:]
	}
	return ".", name
}

// Take accounts for n bytes about to be written and fails when the disk limit
// or the node's disk cannot hold them.
func (f *FS) Take(n int64) error { return f.budget.take(n) }

// TakeEntry accounts for a new directory entry. The disk limit is about bytes,
// but a node can also run out of inodes.
func (f *FS) TakeEntry() error { return f.budget.disk.Take(4096) }

// Writer accounts for everything written to w and stops when ctx ends.
func (f *FS) Writer(ctx context.Context, w io.Writer) io.Writer {
	return writer{ctx, f.budget, w}
}

type writer struct {
	ctx context.Context
	b   *budget
	w   io.Writer
}

func (w writer) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if err := w.b.take(int64(len(p))); err != nil {
		return 0, err
	}
	return w.w.Write(p)
}

// Reader makes a long copy from r end with ctx.
func Reader(ctx context.Context, r io.Reader) io.Reader { return reader{ctx, r} }

type reader struct {
	ctx context.Context
	r   io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
