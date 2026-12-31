// Package archive reads and writes the archives of a volume: what a user packs
// and unpacks, folder downloads, and backups.
package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	kflate "github.com/klauspost/compress/flate"

	"github.com/0xDxTz/gapura/internal/node/volume"
)

// maxRead bounds the apparent size of what goes into one archive. Sparse files
// can claim exabytes while occupying nothing and would keep a core busy for years.
const maxRead = 4 << 40

// maxLockFile is the size of a file that may be nothing but a lock.
const maxLockFile = 64

// packer is what tar and zip have in common.
type packer struct {
	ctx   context.Context
	fs    *volume.FS
	base  string
	total int64
	buf   []byte
}

func newPacker(ctx context.Context, f *volume.FS, base string) packer {
	return packer{ctx: ctx, fs: f, base: base, buf: make([]byte, 256<<10)}
}

// walk visits what belongs in an archive, with names relative to base.
func (p *packer) walk(names []string, fn func(volume.Entry, string) error) error {
	for _, name := range names {
		err := p.fs.Walk(p.ctx, name, func(e volume.Entry) error {
			if volume.IsTemp(path.Base(e.Path)) {
				if e.Info.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			rel := e.Path
			if p.base != "." {
				rel = strings.TrimPrefix(rel, p.base+"/")
			}
			if err := fn(e, rel); err != nil && !volume.Gone(err) {
				var known *volume.Error
				if (errors.Is(err, fs.ErrPermission) || volume.InUse(err)) && !errors.As(err, &known) {
					return volume.Explain(e.Path, err)
				}
				return err
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// copy writes exactly size bytes of r. A file that shrinks or vanishes while
// it is read is filled up with zeros and one that grows is cut, because the
// size is already in the archive header.
func (p *packer) copy(w io.Writer, r io.Reader, size int64) error {
	if p.total += size; p.total > maxRead {
		return volume.Invalid("There is too much data to archive: more than %d TiB.", maxRead>>40)
	}
	// Hide ReadFrom and WriteTo, which would ignore the buffer.
	w = struct{ io.Writer }{w}
	r = volume.Reader(p.ctx, r)
	n, err := io.CopyBuffer(w, io.LimitReader(r, size), p.buf)
	// On Windows a game keeps others from reading its lock file, such as the
	// session.lock of a Minecraft world. What such a file says does not matter.
	locked := size <= maxLockFile && volume.InUse(err)
	if (err == nil || volume.Gone(err) || locked) && n < size {
		err = nil
		clear(p.buf)
		for n < size && err == nil {
			var m int
			m, err = w.Write(p.buf[:min(size-n, int64(len(p.buf)))])
			n += int64(m)
		}
	}
	return err
}

// Tar writes the trees at names, relative to base, as an uncompressed tar.
func Tar(ctx context.Context, f *volume.FS, base string, names []string, w io.Writer) error {
	p := newPacker(ctx, f, base)
	tw := tar.NewWriter(w)
	// Hard links are stored once. Otherwise a thousand names for one big file
	// would fill the backup disk.
	links := map[volume.FileID]string{}
	err := p.walk(names, func(e volume.Entry, rel string) error {
		hdr := &tar.Header{Name: rel, Mode: int64(e.Info.Mode().Perm()), ModTime: e.Info.ModTime()}
		switch e.Info.Mode().Type() {
		case fs.ModeDir:
			hdr.Typeflag = tar.TypeDir
			hdr.Name += "/"
			return tw.WriteHeader(hdr)
		case fs.ModeSymlink:
			target, err := e.Readlink()
			if err != nil {
				return skipInvalid(err)
			}
			hdr.Typeflag, hdr.Linkname = tar.TypeSymlink, target
			return tw.WriteHeader(hdr)
		case 0:
		default:
			return nil // sockets, FIFOs and devices belong to a running process
		}
		file, info, err := e.Open()
		if err != nil {
			return err
		}
		defer file.Close()
		hdr.Typeflag, hdr.Mode, hdr.ModTime = tar.TypeReg, int64(info.Mode().Perm()), info.ModTime()
		id, linked := volume.Linked(info)
		if first, seen := links[id]; linked && seen {
			hdr.Typeflag, hdr.Linkname = tar.TypeLink, first
			return tw.WriteHeader(hdr)
		}
		hdr.Size = info.Size()
		if err := tw.WriteHeader(hdr); err != nil {
			return fmt.Errorf("%s: %w", e.Path, err)
		}
		if linked {
			links[id] = rel
		}
		return p.copy(tw, file, hdr.Size)
	})
	if err != nil {
		return err
	}
	return tw.Close()
}

// skipInvalid hides EINVAL, which readlink returns for what is no longer a link.
func skipInvalid(err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return err
	}
	return nil
}

// Zip writes the trees at names, relative to base, as a zip archive.
func Zip(ctx context.Context, f *volume.FS, base string, names []string, w io.Writer) error {
	p := newPacker(ctx, f, base)
	zw := zip.NewWriter(w)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return kflate.NewWriter(w, flate.BestSpeed)
	})
	err := p.walk(names, func(e volume.Entry, rel string) error {
		add := func(info fs.FileInfo) (io.Writer, error) {
			hdr := &zip.FileHeader{Name: rel, Modified: info.ModTime()}
			hdr.SetMode(info.Mode().Type() | info.Mode().Perm())
			if info.IsDir() {
				hdr.Name += "/"
			} else {
				hdr.Method = zip.Deflate
			}
			return zw.CreateHeader(hdr)
		}
		switch e.Info.Mode().Type() {
		case fs.ModeDir:
			_, err := add(e.Info)
			return err
		case fs.ModeSymlink:
			target, err := e.Readlink()
			if err != nil {
				return skipInvalid(err)
			}
			out, err := add(e.Info)
			if err == nil {
				_, err = io.WriteString(out, target)
			}
			return err
		case 0:
		default:
			return nil
		}
		file, info, err := e.Open()
		if err != nil {
			return err
		}
		defer file.Close()
		out, err := add(info)
		if err != nil {
			return err
		}
		return p.copy(out, file, info.Size())
	})
	if err != nil {
		return err
	}
	return zw.Close()
}
