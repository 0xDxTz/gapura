// Package sftpd serves one server directory over an SFTP byte stream.
package sftpd

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/pkg/sftp"
	"golang.org/x/sys/unix"

	"github.com/0xDxTz/game-panel/internal/node/volume"
)

// maxHandles bounds the files and folders one session holds open.
const maxHandles = 256

// Serve speaks SFTP on rwc until the client leaves or ctx ends, then closes rwc.
func Serve(ctx context.Context, rwc io.ReadWriteCloser, v volume.Volume, readOnly bool) error {
	f, err := volume.Open(v)
	if err != nil {
		rwc.Close()
		return err
	}
	defer f.Close()
	s := &session{base: f, dir: v.Dir, readOnly: readOnly}
	srv := sftp.NewRequestServer(rwc, sftp.Handlers{FileGet: s, FilePut: s, FileCmd: s, FileList: s})
	stop := context.AfterFunc(ctx, func() { srv.Close() })
	defer stop()
	defer srv.Close()
	err = srv.Serve()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) {
		return nil
	}
	return err
}

// session implements the handlers of the sftp package. The package cleans
// every path except the target of a symlink, and calls all handlers except
// ReadAt and WriteAt one at a time.
type session struct {
	base     *volume.FS
	dir      string
	readOnly bool
	handles  atomic.Int32
}

var (
	_ sftp.OpenFileWriter       = (*session)(nil)
	_ sftp.PosixRenameFileCmder = (*session)(nil)
	_ sftp.StatVFSFileCmder     = (*session)(nil)
	_ sftp.LstatFileLister      = (*session)(nil)
	_ sftp.ReadlinkFileLister   = (*session)(nil)
)

// status is an error with a message for people and a code for programs.
type status struct {
	msg  string
	code error
}

func (s *status) Error() string { return s.msg }
func (s *status) Unwrap() error { return s.code }

var errReadOnly = &status{"You may only read files on this server.", sftp.ErrSSHFxPermissionDenied}

// explain gives err the wording of the file API and the matching SFTP code.
func explain(name string, err error) error {
	if err == nil {
		return nil
	}
	var code error = sftp.ErrSSHFxFailure
	switch {
	case errors.Is(err, fs.ErrNotExist):
		code = sftp.ErrSSHFxNoSuchFile
	case errors.Is(err, fs.ErrPermission), volume.Escapes(err):
		code = sftp.ErrSSHFxPermissionDenied
	}
	return &status{volume.Explain(name, err).Error(), code}
}

// with resolves p and runs fn on the volume as it is now: a restore may
// replace the directory while a session is open.
func (s *session) with(p string, fn func(f *volume.FS, name string) error) error {
	name, err := volume.Clean(p)
	if err != nil {
		return explain("", err)
	}
	f, err := s.base.Reopen()
	if err != nil {
		return explain("", err)
	}
	defer f.Close()
	return explain(name, fn(f, name))
}

func (s *session) acquire() error {
	if s.handles.Add(1) > maxHandles {
		s.handles.Add(-1)
		return &status{"Too many files are open in this session.", sftp.ErrSSHFxFailure}
	}
	return nil
}

func (s *session) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	h, err := s.open(r, os.O_RDONLY)
	if err != nil {
		return nil, err // not a nil *handle in an interface
	}
	return h, nil
}

func (s *session) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	h, err := s.open(r, os.O_WRONLY)
	if err != nil {
		return nil, err
	}
	return h, nil
}

func (s *session) OpenFile(r *sftp.Request) (sftp.WriterAtReaderAt, error) {
	h, err := s.open(r, os.O_RDWR)
	if err != nil {
		return nil, err
	}
	return h, nil
}

func (s *session) open(r *sftp.Request, access int) (*handle, error) {
	if access != os.O_RDONLY && s.readOnly {
		return nil, errReadOnly
	}
	if err := s.acquire(); err != nil {
		return nil, err
	}
	flags := r.Pflags()
	var h *handle
	err := s.with(r.Filepath, func(f *volume.FS, name string) error {
		file, created, err := openOrCreate(f, name, access, flags, createMode(r))
		if err != nil {
			return err
		}
		h = &handle{s: s, file: file}
		if flags.Trunc && !created && access != os.O_RDONLY {
			if err := file.Truncate(0); err != nil {
				file.Close()
				return err
			}
		}
		if flags.Append {
			info, err := file.Stat()
			if err != nil {
				file.Close()
				return err
			}
			h.appendAt = info.Size()
		}
		return nil
	})
	if err != nil {
		s.handles.Add(-1)
		return nil, err
	}
	return h, nil
}

func createMode(r *sftp.Request) fs.FileMode {
	if r.AttrFlags().Permissions {
		return r.Attributes().FileMode().Perm()
	}
	return 0o644
}

func openOrCreate(f *volume.FS, name string, access int, flags sftp.FileOpenFlags, perm fs.FileMode) (file *os.File, created bool, err error) {
	// A file can appear or vanish between the two attempts.
	for range 3 {
		if !flags.Creat || !flags.Excl {
			file, _, err = f.OpenFile(name, access)
			if !flags.Creat || !errors.Is(err, fs.ErrNotExist) {
				return file, false, err
			}
		}
		file, err = f.Create(name, perm)
		if err == nil || flags.Excl || !errors.Is(err, fs.ErrExist) {
			return file, err == nil, err
		}
	}
	return nil, false, err
}

// handle is an open file. The server calls ReadAt and WriteAt concurrently.
type handle struct {
	s        *session
	file     *os.File
	closed   sync.Once
	appendAt int64 // size of the file when it was opened for appending

	mu       sync.Mutex
	decided  bool
	relative bool
}

func (h *handle) ReadAt(p []byte, off int64) (int, error) {
	n, err := h.file.ReadAt(p, off)
	if err != nil && err != io.EOF {
		err = explain("", err)
	}
	return n, err
}

func (h *handle) WriteAt(p []byte, off int64) (int, error) {
	if off < 0 || off > math.MaxInt64-int64(len(p)) {
		return 0, &status{"Invalid position in the file.", sftp.ErrSSHFxFailure}
	}
	if err := h.s.base.Take(int64(len(p))); err != nil {
		return 0, explain("", err)
	}
	n, err := h.file.WriteAt(p, h.position(off))
	return n, explain("", err)
}

// position maps an offset of an append-only handle. Clients disagree whether
// it counts from the start of the file or from where appending began; since
// what exists may not be overwritten, the first offset tells.
func (h *handle) position(off int64) int64 {
	if h.appendAt == 0 {
		return off
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.decided {
		h.decided, h.relative = true, off < h.appendAt
	}
	if h.relative {
		return min(off, math.MaxInt64-h.appendAt) + h.appendAt
	}
	return max(off, h.appendAt)
}

func (h *handle) Close() (err error) {
	h.closed.Do(func() {
		h.s.handles.Add(-1)
		err = explain("", h.file.Close())
	})
	return err
}

func (s *session) Filecmd(r *sftp.Request) error {
	if s.readOnly {
		return errReadOnly
	}
	if r.Method == "Symlink" {
		return s.symlink(r.Filepath, r.Target)
	}
	return s.with(r.Filepath, func(f *volume.FS, name string) error {
		switch r.Method {
		case "Setstat":
			return setstat(f, name, r)
		case "Mkdir":
			return f.Mkdir(name, 0o755)
		}
		if name == "." {
			return volume.Invalid("This does not work on the server's directory itself.")
		}
		switch r.Method {
		case "Remove", "Rmdir":
			info, err := f.Root.Lstat(name)
			if err != nil {
				return err
			}
			if info.IsDir() != (r.Method == "Rmdir") {
				if info.IsDir() {
					return syscall.EISDIR
				}
				return syscall.ENOTDIR
			}
			return f.Root.Remove(name)
		case "Rename", "Link":
			to, err := volume.Clean(r.Target)
			if err != nil {
				return err
			}
			if r.Method == "Link" {
				return f.Root.Link(name, to)
			}
			if _, err := f.Root.Lstat(to); err == nil {
				return volume.Conflict("%s already exists.", volume.Display(to))
			}
			return f.Root.Rename(name, to)
		}
		return volume.Invalid("This operation is not supported.")
	})
}

func (s *session) PosixRename(r *sftp.Request) error {
	if s.readOnly {
		return errReadOnly
	}
	return s.with(r.Filepath, func(f *volume.FS, name string) error {
		to, err := volume.Clean(r.Target)
		if err != nil {
			return err
		}
		if name == "." || to == "." {
			return volume.Invalid("This does not work on the server's directory itself.")
		}
		return f.Root.Rename(name, to)
	})
}

// symlink allows links that stay inside the volume. The rest would be
// harmless to the node but dead for everybody else.
func (s *session) symlink(target, link string) error {
	return s.with(link, func(f *volume.FS, name string) error {
		if target == "" || strings.IndexByte(target, 0) >= 0 {
			return volume.Invalid("Invalid link target.")
		}
		if strings.HasPrefix(target, "/") { // "/" is the volume for an SFTP user
			clean, err := volume.Clean(target)
			if err != nil {
				return err
			}
			target = strings.Repeat("../", strings.Count(name, "/")) + clean
		}
		if err := f.Symlink(target, name); err != nil {
			return err
		}
		if _, err := f.Root.Stat(name); volume.Escapes(err) {
			f.Root.Remove(name)
			return err
		}
		return nil
	})
}

func setstat(f *volume.FS, name string, r *sftp.Request) error {
	flags, attrs := r.AttrFlags(), r.Attributes()
	if flags.Size {
		if attrs.Size > math.MaxInt64 {
			return volume.Invalid("Invalid file size.")
		}
		file, _, err := f.OpenFile(name, os.O_WRONLY)
		if err != nil {
			return err
		}
		err = file.Truncate(int64(attrs.Size))
		if err = errors.Join(err, file.Close()); err != nil {
			return err
		}
	}
	if flags.Permissions {
		if err := f.Chmod(name, attrs.FileMode()); err != nil {
			return err
		}
	}
	if flags.Acmodtime {
		if err := f.Root.Chtimes(name, attrs.AccessTime(), attrs.ModTime()); err != nil {
			return err
		}
	}
	// Owners are fixed. Clients that preserve attributes send them along with
	// the rest, so they are ignored and only refused when nothing else was asked.
	if flags.UidGid && !flags.Size && !flags.Permissions && !flags.Acmodtime {
		return fs.ErrPermission
	}
	return nil
}

func (s *session) StatVFS(r *sftp.Request) (*sftp.StatVFS, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(s.dir, &st); err != nil {
		return nil, explain("", err)
	}
	return &sftp.StatVFS{
		Bsize: uint64(st.Bsize), Frsize: uint64(st.Frsize), Blocks: st.Blocks, Bfree: st.Bfree, Bavail: st.Bavail,
		Files: st.Files, Ffree: st.Ffree, Favail: st.Ffree, Namemax: uint64(st.Namelen),
	}, nil
}

func (s *session) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	if r.Method == "Stat" {
		return s.stat(r.Filepath, false)
	}
	if err := s.acquire(); err != nil {
		return nil, err
	}
	l := &lister{s: s}
	err := s.with(r.Filepath, func(f *volume.FS, name string) (err error) {
		if l.root, err = volume.OpenDir(f.Root, name); err != nil {
			return err
		}
		if l.dir, err = l.root.Open("."); err != nil {
			l.root.Close()
		}
		return err
	})
	if err != nil {
		s.handles.Add(-1)
		return nil, err
	}
	return l, nil
}

func (s *session) Lstat(r *sftp.Request) (sftp.ListerAt, error) { return s.stat(r.Filepath, true) }

func (s *session) stat(p string, link bool) (sftp.ListerAt, error) {
	var info fs.FileInfo
	err := s.with(p, func(f *volume.FS, name string) (err error) {
		if link {
			info, err = f.Root.Lstat(name)
		} else {
			info, err = f.Root.Stat(name)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return one{info}, nil
}

func (s *session) Readlink(p string) (target string, err error) {
	err = s.with(p, func(f *volume.FS, name string) (err error) {
		target, err = f.Root.Readlink(name)
		return err
	})
	return target, err
}

type one struct{ info fs.FileInfo }

func (o one) ListAt(out []os.FileInfo, off int64) (int, error) {
	if off > 0 || len(out) == 0 {
		return 0, io.EOF
	}
	out[0] = named{o.info}
	return 1, io.EOF
}

// named strips directories, which os.Root leaves in the name.
type named struct{ fs.FileInfo }

func (n named) Name() string { return path.Base(n.FileInfo.Name()) }

// lister reads a folder piece by piece, so that one with a million files does
// not end up in memory. The server asks for consecutive pieces only.
type lister struct {
	s      *session
	root   *os.Root
	dir    *os.File
	closed sync.Once
}

func (l *lister) ListAt(out []os.FileInfo, _ int64) (int, error) {
	n := 0
	for n == 0 { // a piece of only vanished files is not the end
		entries, err := l.dir.ReadDir(len(out))
		for _, e := range entries {
			if info, err := l.root.Lstat(e.Name()); err == nil {
				out[n] = info
				n++
			}
		}
		if err == io.EOF {
			return n, io.EOF
		}
		if err != nil {
			return n, explain("", err)
		}
	}
	return n, nil
}

func (l *lister) Close() error {
	l.closed.Do(func() {
		l.s.handles.Add(-1)
		l.dir.Close()
		l.root.Close()
	})
	return nil
}
