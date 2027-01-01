package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"

	"github.com/klauspost/compress/gzip"
	"github.com/klauspost/compress/zstd"

	"github.com/0xDxTz/gapura/internal/node/volume"
)

// maxZipIndex bounds the part of a zip that archive/zip loads into memory at
// once. It holds a few hundred thousand entries.
const maxZipIndex = 32 << 20

// maxEntries bounds how many files a small archive of empty ones can create.
const maxEntries = 500_000

// maxKept bounds the names that must be remembered until the end, of links and
// folders. Compressed, gigabytes of them fit into a small archive.
const maxKept = 64 << 20

// maxNesting leaves room above an extracted tree within volume.MaxDepth.
const maxNesting = volume.MaxDepth / 2

var errFormat = volume.Invalid("This is not an archive that can be extracted. Supported are zip, tar, tar.gz, tar.zst and tar.bz2.")

// extractor writes archive entries into an empty staging directory. Symlinks
// are made at the very end, so no entry can be written through one.
type extractor struct {
	ctx context.Context
	fs  *volume.FS
	// exact restores a backup we made: modes as they were, holes instead of
	// zeros. Otherwise the archive is from a stranger.
	exact bool
	// plain refuses links and makes no file executable.
	plain   bool
	links   []link
	dirs    []dirMeta
	entries int
	kept    int    // bytes in links and dirs
	last    string // parent directory of the previous entry; it exists
	buf     []byte
}

type link struct{ name, target string }

type dirMeta struct {
	name string
	perm fs.FileMode
	time time.Time
}

func newExtractor(ctx context.Context, stage *volume.FS, exact bool) *extractor {
	return &extractor{ctx: ctx, fs: stage, exact: exact, last: ".", buf: make([]byte, 256<<10)}
}

// Extract unpacks an archive uploaded by a user into the empty directory stage
// and returns the names of the symlinks it made, which may point anywhere.
func Extract(ctx context.Context, src *os.File, size int64, stage *volume.FS) ([]string, error) {
	x := newExtractor(ctx, stage, false)
	magic := make([]byte, 512)
	n, err := src.ReadAt(magic, 0)
	if err != nil && err != io.EOF {
		return nil, err
	}
	magic = magic[:n]
	has := func(s string) bool { return bytes.HasPrefix(magic, []byte(s)) }

	r := volume.Reader(ctx, io.NewSectionReader(src, 0, size))
	switch {
	case has("PK\x03\x04"), has("PK\x05\x06"):
		err = x.zip(src, size)
	case has("\x1f\x8b"):
		var zr *gzip.Reader
		if zr, err = gzip.NewReader(r); err == nil {
			err = x.tar(zr)
		}
	case has("\x28\xb5\x2f\xfd"):
		var zr *zstd.Decoder
		if zr, err = newZstd(r); err == nil {
			err = x.tar(zr)
			zr.Close()
		}
	case has("BZh"):
		err = x.tar(bzip2.NewReader(r))
	case len(magic) == 512:
		err = x.tar(r)
	default:
		err = errFormat
	}
	if err == nil {
		err = x.finish()
	}
	if err != nil {
		return nil, explain(err)
	}
	names := make([]string, len(x.links))
	for i, l := range x.links {
		names[i] = l.name
	}
	return names, nil
}

// Restore unpacks the zstd-compressed tar of a backup into the empty directory stage.
func Restore(ctx context.Context, r io.Reader, stage *volume.FS) error {
	zr, err := newZstd(volume.Reader(ctx, r))
	if err != nil {
		return err
	}
	defer zr.Close()
	x := newExtractor(ctx, stage, true)
	if err := x.tar(zr); err != nil {
		return err
	}
	return x.finish()
}

func newZstd(r io.Reader) (*zstd.Decoder, error) {
	return zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(128<<20))
}

// explain blames the archive for errors that come from its content.
func explain(err error) error {
	var known *volume.Error
	var path *fs.PathError
	var link *os.LinkError
	switch {
	case errors.As(err, &known), errors.As(err, &path), errors.As(err, &link),
		errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, zip.ErrAlgorithm):
		return volume.Invalid("This zip uses a compression method that is not supported. Pack it again with the normal (Deflate) method.")
	}
	return volume.Invalid("The archive is damaged: %v.", err)
}

func (x *extractor) tar(r io.Reader) error {
	tr := tar.NewReader(r)
	for first := true; ; first = false {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if first && errors.Is(err, tar.ErrHeader) {
			return errFormat
		}
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeReg, tar.TypeGNUSparse:
			err = x.file(hdr.Name, fs.FileMode(hdr.Mode), hdr.ModTime, tr)
		case tar.TypeDir:
			err = x.dir(hdr.Name, fs.FileMode(hdr.Mode), hdr.ModTime)
		case tar.TypeSymlink:
			err = x.symlink(hdr.Name, hdr.Linkname)
		case tar.TypeLink:
			err = x.hardlink(hdr.Name, hdr.Linkname)
		}
		// Devices and FIFOs have no place in a server directory.
		if err != nil {
			return err
		}
	}
}

// cappedReader fails once more than left bytes were read while left >= 0.
type cappedReader struct {
	r    io.ReaderAt
	left int64
}

func (c *cappedReader) ReadAt(p []byte, off int64) (int, error) {
	if c.left >= 0 {
		if c.left -= int64(len(p)); c.left < 0 {
			return 0, volume.Invalid("The zip holds too many files. Split it into smaller ones.")
		}
	}
	return c.r.ReadAt(p, off)
}

func (x *extractor) zip(src io.ReaderAt, size int64) error {
	capped := &cappedReader{src, maxZipIndex}
	zr, err := zip.NewReader(capped, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) { // names are checked below
		return err
	}
	capped.left = -1
	for _, f := range zr.File {
		if err := x.zipEntry(f); err != nil {
			return err
		}
	}
	return nil
}

func (x *extractor) zipEntry(f *zip.File) error {
	name := strings.ReplaceAll(f.Name, `\`, "/") // some Windows tools do that
	mode := f.Mode()
	if mode.IsDir() || strings.HasSuffix(name, "/") {
		return x.dir(name, mode, f.Modified)
	}
	if t := mode.Type(); t != 0 && t != fs.ModeSymlink {
		return nil
	}
	if f.Flags&1 != 0 {
		return volume.Invalid("This zip is password-protected and cannot be extracted here.")
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	if mode.Type() == fs.ModeSymlink {
		target, err := io.ReadAll(io.LimitReader(r, 4096))
		if err != nil {
			return err
		}
		return x.symlink(name, string(target))
	}
	return x.file(name, mode, f.Modified, volume.Reader(x.ctx, r))
}

// clean validates an entry name. "" means the archive's own root.
func clean(name string) (string, error) {
	if strings.IndexByte(name, 0) >= 0 || len(name) > 4096 {
		return "", volume.Invalid("The archive contains an invalid file name.")
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == ".." {
			return "", volume.Invalid("The archive contains an unsafe path: %s", strings.ToValidUTF8(name, "?"))
		}
	}
	name = path.Clean("/" + name)[1:]
	if err := volume.CheckName(name); err != nil && name != "" {
		return "", err
	}
	if strings.Count(name, "/") >= maxNesting {
		return "", volume.ErrTooDeep
	}
	return name, nil
}

// prepare validates name, makes its parents and removes an earlier entry with
// the same name: in a tar the last one counts.
func (x *extractor) prepare(name string) (string, error) {
	if err := x.ctx.Err(); err != nil {
		return "", err
	}
	name, err := clean(name)
	if err != nil {
		return "", err
	}
	if name == "" {
		return "", volume.Invalid("The archive contains an entry without a name.")
	}
	if x.entries++; x.entries > maxEntries && !x.exact {
		return "", volume.Invalid("The archive holds more than %d files. Split it into smaller ones.", maxEntries)
	}
	if err := x.fs.TakeEntry(); err != nil {
		return "", err
	}
	if dir := path.Dir(name); dir != x.last {
		if err := x.fs.MkdirAll(dir); err != nil {
			return "", err
		}
		x.last = dir
	}
	info, err := x.fs.Root.Lstat(name)
	if err == nil && !info.IsDir() {
		err = x.fs.Root.Remove(name)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return name, err
}

func (x *extractor) file(name string, mode fs.FileMode, modified time.Time, r io.Reader) error {
	name, err := x.prepare(name)
	if err != nil {
		return err
	}
	perm := mode.Perm()
	if !x.exact {
		// Only whether it is a program matters. Zips made on Windows have no
		// usable modes and a stranger's umask is not interesting.
		if perm = 0o644; mode&0o111 != 0 && !x.plain {
			perm = 0o755
		}
	}
	file, err := x.fs.Create(name, perm)
	if err != nil {
		return err
	}
	if x.exact {
		err = x.copySparse(file, r)
	} else {
		_, err = io.CopyBuffer(struct{ io.Writer }{x.fs.Writer(x.ctx, file)}, struct{ io.Reader }{r}, x.buf)
	}
	if err == nil && x.plain && !volume.FlushesAll {
		err = file.Sync()
	}
	if cerr := file.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return x.chtimes(name, modified)
}

// copySparse leaves holes for blocks of zeros. Databases in game servers map
// huge sparse files that would not fit on the disk when written out.
func (x *extractor) copySparse(file *os.File, r io.Reader) error {
	block := x.buf[:64<<10]
	var off int64
	for {
		n, err := io.ReadFull(r, block)
		if n > 0 && !allZero(block[:n]) {
			if err := x.fs.Take(int64(n)); err != nil {
				return err
			}
			if _, err := file.WriteAt(block[:n], off); err != nil {
				return err
			}
		}
		off += int64(n)
		if err == io.EOF || err == io.ErrUnexpectedEOF && errors.Is(errAfter(r), io.EOF) {
			return file.Truncate(off)
		}
		if err != nil {
			return err
		}
	}
}

// errAfter tells a short last block from a truncated archive, which
// io.ReadFull reports alike.
func errAfter(r io.Reader) error {
	_, err := r.Read(make([]byte, 1))
	return err
}

var zeros [64 << 10]byte

func allZero(p []byte) bool { return bytes.Equal(p, zeros[:len(p)]) }

func (x *extractor) dir(name string, mode fs.FileMode, modified time.Time) error {
	if n, err := clean(name); err != nil || n == "" {
		return err
	}
	name, err := x.prepare(name)
	if err != nil {
		return err
	}
	if err := x.fs.MkdirAll(name); err != nil {
		return err
	}
	perm := fs.FileMode(0o755)
	if x.exact {
		perm = mode.Perm()
	}
	x.dirs = append(x.dirs, dirMeta{name, perm, modified})
	return x.keep(len(name))
}

var errLink = volume.Invalid("The archive contains a link, and links are not allowed here.")

func (x *extractor) symlink(name, target string) error {
	if x.plain {
		return errLink
	}
	name, err := x.prepare(name)
	if err != nil {
		return err
	}
	if target == "" || strings.IndexByte(target, 0) >= 0 || len(target) > 4095 {
		return volume.Invalid("The archive contains an invalid link: %s", strings.ToValidUTF8(name, "?"))
	}
	x.links = append(x.links, link{name, target})
	return x.keep(len(name) + len(target))
}

func (x *extractor) keep(n int) error {
	if x.kept += n; x.kept > maxKept && !x.exact {
		return volume.Invalid("The archive holds too many links and folders. Split it into smaller ones.")
	}
	return nil
}

func (x *extractor) hardlink(name, target string) error {
	if x.plain {
		return errLink
	}
	target, err := clean(target)
	if err != nil {
		return err
	}
	if name, err = x.prepare(name); err != nil {
		return err
	}
	info, err := x.fs.Root.Lstat(target)
	if err != nil || !info.Mode().IsRegular() {
		return volume.Invalid("The archive contains a broken link: %s", strings.ToValidUTF8(name, "?"))
	}
	return x.fs.Root.Link(target, name)
}

// finish does what must wait until every file is in place.
func (x *extractor) finish() error {
	for _, l := range x.links {
		err := x.fs.Symlink(l.target, l.name)
		if errors.Is(err, fs.ErrExist) {
			// Only an earlier link may be replaced. A file or folder means that
			// the archive tried to write through the link.
			if info, serr := x.fs.Root.Lstat(l.name); serr != nil || info.Mode().Type() != fs.ModeSymlink {
				return volume.Invalid("The archive contains a link and something else with the same name: %s", strings.ToValidUTF8(l.name, "?"))
			}
			if err = x.fs.Root.Remove(l.name); err == nil {
				err = x.fs.Symlink(l.target, l.name)
			}
		}
		if err != nil {
			return err
		}
	}
	// Children first, since a parent may lose its write permission here.
	for i := len(x.dirs) - 1; i >= 0; i-- {
		d := x.dirs[i]
		if err := x.fs.Chmod(d.name, d.perm); err != nil {
			return err
		}
		if err := x.chtimes(d.name, d.time); err != nil {
			return err
		}
	}
	return nil
}

func (x *extractor) chtimes(name string, t time.Time) error {
	if t.IsZero() || t.Unix() <= 0 {
		return nil
	}
	return x.fs.Root.Chtimes(name, t, t)
}
