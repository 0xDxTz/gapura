// Package files is the node's HTTP file API.
//
// Changes that take a while (upload, copy, compress, extract) are prepared
// under a temporary name beside their destination and renamed into place, so
// a failed one leaves nothing behind and nobody sees a half-written file.
package files

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/klauspost/compress/gzip"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/node/volume/archive"
)

const (
	// maxEditable is the largest file the web editor is offered for.
	maxEditable = 2 << 20
	// maxEntries bounds the memory a folder with millions of files can take.
	maxEntries = 10_000
)

// Register adds the /v1/servers/{id}/files routes to mux.
func Register(mux *http.ServeMux, v volume.Volumes) {
	handle := func(pattern string, h func(*volume.FS, http.ResponseWriter, *http.Request) error) {
		mux.HandleFunc(pattern, volume.Handle(func(w http.ResponseWriter, r *http.Request) error {
			vol, err := v.Volume(r.PathValue("id"))
			if err != nil {
				return err
			}
			f, err := volume.Open(vol)
			if err != nil {
				return err
			}
			defer f.Close()
			return h(f, w, r)
		}))
	}
	handle("GET /v1/servers/{id}/files", list)
	handle("GET /v1/servers/{id}/files/content", download)
	handle("PUT /v1/servers/{id}/files/content", upload)
	handle("POST /v1/servers/{id}/files/ops", operate)
	handle("POST /v1/servers/{id}/files/fetch", newFetcher().fetch)
	handle("POST /v1/servers/{id}/files/hash", hashFiles)
	handle("POST /v1/servers/{id}/files/unpack", unpack)
	handle("POST /v1/servers/{id}/files/world", putWorld)
}

func list(f *volume.FS, w http.ResponseWriter, r *http.Request) error {
	name, err := f.Find(r.URL.Query().Get("path"))
	if err != nil {
		return err
	}
	dir, err := f.Sub(name)
	if err != nil {
		return volume.Explain(name, err)
	}
	defer dir.Close()
	out := api.FileList{Path: volume.Display(name), Entries: []api.FileEntry{}}
	err = dir.ReadDir(".", func(d fs.DirEntry) error {
		if err := r.Context().Err(); err != nil {
			return err
		}
		if len(out.Entries) == maxEntries {
			out.Truncated = true
			return fs.SkipAll
		}
		info, err := dir.Root.Lstat(d.Name())
		if err != nil {
			return nil // vanished
		}
		// Unfinished work is not shown, unless it is a leftover to clean up.
		if volume.IsTemp(d.Name()) && time.Since(info.ModTime()) < 24*time.Hour {
			return nil
		}
		e := describe(path.Join(name, d.Name()), info)
		switch info.Mode().Type() {
		case 0:
			e.Editable = editable(dir, d.Name(), info)
		case fs.ModeSymlink: // resolved from the volume, for links with ".."
			e.Editable = editable(f, path.Join(name, d.Name()), nil)
		}
		out.Entries = append(out.Entries, e)
		return nil
	})
	if err != nil && err != fs.SkipAll {
		return volume.Explain(name, err)
	}
	slices.SortFunc(out.Entries, func(a, b api.FileEntry) int {
		if (a.Type == "dir") != (b.Type == "dir") {
			if a.Type == "dir" {
				return -1
			}
			return 1
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	volume.JSON(w, http.StatusOK, out)
	return nil
}

func describe(name string, info fs.FileInfo) api.FileEntry {
	e := api.FileEntry{
		Name:     path.Base(volume.Display(name)),
		Path:     volume.Display(name),
		Type:     "file",
		Size:     info.Size(),
		Mode:     "0" + strconv.FormatUint(uint64(info.Mode().Perm()), 8),
		Modified: info.ModTime().UTC(),
	}
	for len(e.Mode) < 4 {
		e.Mode = "0" + e.Mode
	}
	switch info.Mode().Type() {
	case fs.ModeDir:
		e.Type, e.Size = "dir", 0
	case fs.ModeSymlink:
		e.Type = "symlink"
	}
	return e
}

// Most files are told by their extension; only the others are opened.
var (
	textExts = extSet("bat cfg cmd conf config csv env gitignore html ini java js json json5 jsonc list log lua " +
		"mcfunction mcmeta md properties ps1 py sh sk snbt sql toml ts txt vdf xml yaml yml")
	binaryExts = extSet("7z a bin bmp bsp bz2 class dat dat_old db dll dylib exe gif gz ico img jar jpeg jpg mca mcr " +
		"mp3 mp4 nbt o ogg pak pck pdf png rar schem schematic so sqlite sqlite3 tar tga tgz ttf vpk wasm wav webp " +
		"wld woff woff2 xz zip zst")
)

func extSet(list string) map[string]bool {
	m := map[string]bool{}
	for ext := range strings.FieldsSeq(list) {
		m["."+ext] = true
	}
	return m
}

// editable guesses whether the web editor can open a file. info may be nil.
func editable(f *volume.FS, name string, info fs.FileInfo) bool {
	ext := strings.ToLower(path.Ext(name))
	if info == nil {
		var err error
		if info, err = f.Root.Stat(name); err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	if info.Size() > maxEditable || binaryExts[ext] {
		return false
	}
	if info.Size() == 0 || textExts[ext] {
		return true
	}
	file, _, err := f.OpenFile(name, syscall.O_RDONLY)
	if err != nil {
		return false
	}
	defer file.Close()
	head := make([]byte, 512)
	n, err := file.Read(head)
	if err != nil && err != io.EOF {
		return false
	}
	return looksLikeText(head[:n])
}

func looksLikeText(head []byte) bool {
	for i := 0; i < len(head); {
		r, size := utf8.DecodeRune(head[i:])
		if r == 0 || r == utf8.RuneError && size == 1 && utf8.FullRune(head[i:]) {
			return false
		}
		i += size
	}
	return true
}

// Only pictures get their real type. Everything else could be a page that runs
// scripts on the panel's origin.
var pictures = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
}

func download(f *volume.FS, w http.ResponseWriter, r *http.Request) error {
	name, err := f.Find(r.URL.Query().Get("path"))
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "private, no-cache")

	file, info, err := f.OpenFile(name, syscall.O_RDONLY)
	if errors.Is(err, syscall.EISDIR) {
		return downloadDir(f, w, r, name)
	}
	if err != nil {
		return volume.Explain(name, err)
	}
	defer file.Close()
	h.Set("Content-Type", "application/octet-stream")
	if t := pictures[strings.ToLower(path.Ext(name))]; t != "" {
		h.Set("Content-Type", t)
	}
	if r.URL.Query().Get("download") == "1" {
		attach(h, path.Base(volume.Display(name)))
	}
	http.ServeContent(w, r, "", info.ModTime(), file)
	return nil
}

func attach(h http.Header, filename string) {
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
}

func downloadDir(f *volume.FS, w http.ResponseWriter, r *http.Request, name string) error {
	filename := path.Base(volume.Display(name))
	if name == "." {
		filename = "server"
	}
	attach(w.Header(), filename+".tar.gz")
	w.Header().Set("Content-Type", "application/gzip")
	if r.Method == http.MethodHead {
		return nil
	}
	base := path.Dir(name)
	if info, err := f.Root.Lstat(name); err == nil && !info.IsDir() { // a link to a folder
		sub, err := f.Sub(name)
		if err != nil {
			return volume.Explain(name, err)
		}
		defer sub.Close()
		f, base, name = sub, ".", "."
	}
	err := tarGz(r.Context(), f, base, []string{name}, w)
	if err == nil {
		return nil
	}
	if r.Context().Err() == nil {
		slog.Warn("folder download failed", "path", r.URL.Path, "folder", volume.Display(name), "err", err)
	}
	// The status is long sent. Only a broken connection tells the client that
	// the archive is incomplete.
	panic(http.ErrAbortHandler)
}

func tarGz(ctx context.Context, f *volume.FS, base string, names []string, w io.Writer) error {
	zw, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
	if err != nil {
		return err
	}
	if err := archive.Tar(ctx, f, base, names, zw); err != nil {
		return err
	}
	return zw.Close()
}

func upload(f *volume.FS, w http.ResponseWriter, r *http.Request) error {
	name, err := f.Find(r.URL.Query().Get("path"))
	if err != nil {
		return err
	}
	if name == "." {
		return volume.Invalid("Choose a file name to upload to.")
	}
	target, err := f.Follow(name)
	if err != nil {
		return volume.Explain(name, err)
	}
	perm, err := checkTarget(f, name, target, r.Header.Get("If-Unmodified-Since-Ms"))
	if err != nil {
		return err
	}
	dir, _ := volume.Split(target)
	if target == name {
		if err := f.MkdirAll(dir); err != nil {
			return volume.Explain(dir, err)
		}
	}
	tmp := volume.TempName(dir)
	file, err := f.Create(tmp, perm)
	if err != nil {
		return volume.Explain(name, err)
	}
	defer f.Root.Remove(tmp) // gone after the rename
	defer file.Close()

	out := f.Writer(r.Context(), file)
	if r.ContentLength > 0 { // refuse before receiving gigabytes
		if err := f.Take(r.ContentLength); err != nil {
			return err
		}
		out = struct{ io.Writer }{file} // paid for; the server cuts the body at that length
	}
	if _, err := io.CopyBuffer(out, struct{ io.Reader }{r.Body}, make([]byte, 256<<10)); err != nil {
		var pathErr *fs.PathError
		if !errors.As(err, &pathErr) && !errors.As(err, new(*volume.Error)) {
			return volume.Invalid("The upload was interrupted.")
		}
		return volume.Explain(name, err)
	}
	// Without this a power cut soon after saving can leave an empty config file.
	if err := file.Sync(); err != nil {
		return volume.Explain(name, err)
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if _, err := checkTarget(f, name, target, r.Header.Get("If-Unmodified-Since-Ms")); err != nil {
		return err
	}
	if err := f.Root.Rename(tmp, target); err != nil {
		return volume.Explain(name, err)
	}
	e := describe(name, info)
	e.Editable = editable(f, name, info)
	volume.JSON(w, http.StatusOK, e)
	return nil
}

// checkTarget returns the mode an upload to target should have. expect is the
// modification time the client last saw, or empty.
func checkTarget(f *volume.FS, name, target, expect string) (fs.FileMode, error) {
	info, err := f.Root.Lstat(target)
	missing := errors.Is(err, fs.ErrNotExist)
	switch {
	case err != nil && !missing:
		return 0, volume.Explain(name, err)
	case !missing && info.IsDir():
		return 0, volume.Conflict("%s is a folder.", volume.Display(name))
	case !missing && !info.Mode().IsRegular():
		return 0, volume.Explain(name, volume.ErrNotRegular)
	}
	if expect != "" {
		ms, err := strconv.ParseInt(expect, 10, 64)
		if err != nil {
			return 0, volume.Invalid("If-Unmodified-Since-Ms must be a time in milliseconds.")
		}
		if missing {
			return 0, volume.Conflict("%s was deleted in the meantime.", volume.Display(name))
		}
		if info.ModTime().UnixMilli() != ms {
			return 0, volume.Conflict("%s was changed in the meantime.", volume.Display(name))
		}
	}
	if missing {
		return 0o644, nil
	}
	return info.Mode().Perm(), nil
}

func operate(f *volume.FS, w http.ResponseWriter, r *http.Request) error {
	var op api.FileOp
	if err := volume.Decode(w, r, &op); err != nil {
		return err
	}
	if err := run(r.Context(), f, op); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func run(ctx context.Context, f *volume.FS, op api.FileOp) error {
	name, err := f.Find(op.Path)
	if err != nil {
		return err
	}
	needs := func(p string) error {
		if p == "." {
			return volume.Invalid("This does not work on the server's directory itself.")
		}
		return nil
	}
	switch op.Op {
	case "mkdir":
		return mkdir(f, name)
	case "rename", "copy":
		to, err := f.Find(op.To)
		if err != nil {
			return err
		}
		if err := errors.Join(needs(name), needs(to)); err != nil {
			return err
		}
		if op.Op == "copy" {
			return copyTo(ctx, f, name, to)
		}
		return rename(f, name, to)
	case "chmod":
		mode, err := strconv.ParseUint(op.Mode, 8, 32)
		if err != nil || mode > 0o777 {
			return volume.Invalid("The mode must be three octal digits, for example 644 or 755.")
		}
		if err := needs(name); err != nil {
			return err
		}
		if err := f.Chmod(name, fs.FileMode(mode)); err != nil {
			return volume.Explain(name, err)
		}
		return nil
	case "delete", "compress":
		names, err := findAll(f, op)
		if err != nil {
			return err
		}
		if op.Op == "compress" {
			return compress(ctx, f, names, op.To)
		}
		for _, name := range names {
			if err := needs(name); err != nil {
				return err
			}
		}
		for _, name := range names {
			if err := volume.RemoveAll(ctx, f.Root, name); err != nil {
				return volume.Explain(name, err)
			}
		}
		return nil
	case "extract":
		dir, _ := volume.Split(name)
		if op.To != "" {
			if dir, err = f.Find(op.To); err != nil {
				return err
			}
		}
		return extract(ctx, f, name, dir)
	}
	return volume.Invalid("Unknown file operation %q.", op.Op)
}

// findAll resolves the paths of an operation that takes several. All must
// exist before the first is touched.
func findAll(f *volume.FS, op api.FileOp) ([]string, error) {
	paths := op.Paths
	if len(paths) == 0 && op.Path != "" {
		paths = []string{op.Path}
	}
	if len(paths) == 0 {
		return nil, volume.Invalid("No files were selected.")
	}
	var names []string
	for _, p := range paths {
		name, err := f.Find(p)
		if err != nil {
			return nil, err
		}
		if _, err := f.Root.Lstat(name); err != nil {
			return nil, volume.Explain(name, err)
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, nil
}

func mkdir(f *volume.FS, name string) error {
	if err := vacant(f, name); err != nil {
		return err
	}
	if err := f.MkdirAll(name); err != nil {
		return volume.Explain(name, err)
	}
	return nil
}

// vacant makes sure that nothing is overwritten and that name's parent exists.
func vacant(f *volume.FS, name string) error {
	if _, err := f.Root.Lstat(name); err == nil {
		return volume.Conflict("%s already exists.", volume.Display(name))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return volume.Explain(name, err)
	}
	if err := f.MkdirAll(path.Dir(name)); err != nil {
		return volume.Explain(path.Dir(name), err)
	}
	return nil
}

func inside(name, dir string) bool { return dir == "." || strings.HasPrefix(name+"/", dir+"/") }

func rename(f *volume.FS, from, to string) error {
	if _, err := f.Root.Lstat(from); err != nil {
		return volume.Explain(from, err)
	}
	if from == to {
		return nil
	}
	if inside(to, from) {
		return volume.Invalid("A folder cannot be moved into itself.")
	}
	if err := vacant(f, to); err != nil {
		return err
	}
	err := f.Root.Rename(from, to)
	if errors.Is(err, syscall.EINVAL) { // into itself through a link
		return volume.Invalid("A folder cannot be moved into itself.")
	}
	if err != nil {
		return volume.Explain(from, err)
	}
	return nil
}

func copyTo(ctx context.Context, f *volume.FS, from, to string) error {
	if _, err := f.Root.Lstat(from); err != nil {
		return volume.Explain(from, err)
	}
	if inside(to, from) {
		return volume.Invalid("A folder cannot be copied into itself.")
	}
	if err := vacant(f, to); err != nil {
		return err
	}
	return staged(f, path.Dir(to), func(tmp string) error {
		if err := copyTree(ctx, f, from, tmp); err != nil {
			return volume.Explain(from, err)
		}
		if err := vacant(f, to); err != nil {
			return err
		}
		if err := f.Root.Rename(tmp, to); err != nil {
			return volume.Explain(to, err)
		}
		return nil
	})
}

// staged gives fn a temporary name in dir and removes whatever is left there.
func staged(f *volume.FS, dir string, fn func(tmp string) error) error {
	tmp := volume.TempName(dir)
	err := fn(tmp)
	if errors.Is(err, archive.ErrUndo) {
		slog.Error("previous files are kept in a temporary folder", "path", tmp, "err", err)
		return err
	}
	// Clean up even when the request was cancelled.
	if rerr := volume.RemoveAll(context.Background(), f.Root, tmp); rerr != nil {
		slog.Warn("could not remove temporary files", "path", tmp, "err", rerr)
	}
	return err
}

func copyTree(ctx context.Context, f *volume.FS, from, to string) error {
	var perms []func() error // of folders, last, since they may forbid writing
	err := f.Walk(ctx, from, func(e volume.Entry) error {
		// This skips the copy itself when a link led it into its own source.
		if volume.IsTemp(path.Base(e.Path)) && e.Path != from {
			if e.Info.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		dst := to + strings.TrimPrefix(e.Path, from)
		if err := f.TakeEntry(); err != nil {
			return err
		}
		switch e.Info.Mode().Type() {
		case fs.ModeDir:
			perms = append(perms, func() error { return f.Chmod(dst, e.Info.Mode()) })
			return f.Mkdir(dst, 0o755)
		case fs.ModeSymlink:
			target, err := e.Readlink()
			if err != nil {
				return nil // changed meanwhile
			}
			return f.Symlink(target, dst)
		case 0:
			return copyFile(ctx, f, e, dst)
		}
		if e.Path == from {
			return volume.ErrNotRegular
		}
		return nil // sockets, FIFOs and devices belong to a running process
	})
	for i := len(perms) - 1; i >= 0 && err == nil; i-- {
		err = perms[i]()
	}
	return err
}

func copyFile(ctx context.Context, f *volume.FS, e volume.Entry, dst string) error {
	src, info, err := e.Open()
	if err != nil {
		if volume.Gone(err) {
			return nil
		}
		return volume.Explain(e.Path, err)
	}
	defer src.Close()
	out, err := f.Create(dst, info.Mode())
	if err != nil {
		return err
	}
	defer out.Close()
	// In steps, to notice cancellation and the disk limit; each step lets the
	// kernel do the copying. The size at the start is the end, or a growing
	// log would never finish.
	const step = 16 << 20
	for left := info.Size(); left > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := min(left, step)
		if err := f.Take(n); err != nil {
			return err
		}
		copied, err := io.CopyN(out, src, n)
		if err == io.EOF {
			break // the file shrank
		}
		if err != nil {
			return err
		}
		left -= copied
	}
	return out.Close()
}

func compress(ctx context.Context, f *volume.FS, names []string, dest string) error {
	to, err := f.Find(dest)
	if err != nil {
		return err
	}
	var pack func(ctx context.Context, f *volume.FS, base string, names []string, w io.Writer) error
	switch lower := strings.ToLower(to); {
	case strings.HasSuffix(lower, ".zip"):
		pack = archive.Zip
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		pack = tarGz
	default:
		return volume.Invalid("The archive name must end in .zip or .tar.gz.")
	}
	if err := vacant(f, to); err != nil {
		return err
	}
	return staged(f, path.Dir(to), func(tmp string) error {
		file, err := f.Create(tmp, 0o644)
		if err != nil {
			return volume.Explain(to, err)
		}
		defer file.Close()
		if err := pack(ctx, f, commonDir(names), names, f.Writer(ctx, file)); err != nil {
			return volume.Explain("", err)
		}
		if err := file.Close(); err != nil {
			return volume.Explain(to, err)
		}
		if err := vacant(f, to); err != nil {
			return err
		}
		if err := f.Root.Rename(tmp, to); err != nil {
			return volume.Explain(to, err)
		}
		return nil
	})
}

// commonDir is the deepest folder that contains all names.
func commonDir(names []string) string {
	dir := path.Dir(names[0])
	for _, name := range names[1:] {
		for !inside(path.Dir(name), dir) {
			dir = path.Dir(dir)
		}
	}
	return dir
}

func extract(ctx context.Context, f *volume.FS, name, dir string) error {
	src, info, err := f.OpenFile(name, syscall.O_RDONLY)
	if err != nil {
		return volume.Explain(name, err)
	}
	defer src.Close()
	if err := f.MkdirAll(dir); err != nil {
		return volume.Explain(dir, err)
	}
	return staged(f, dir, func(tmp string) error {
		stage, old := tmp+"/new", tmp+"/old"
		for _, d := range []string{tmp, stage, old} {
			if err := f.Mkdir(d, 0o755); err != nil {
				return volume.Explain(dir, err)
			}
		}
		sub, err := f.Sub(stage)
		if err != nil {
			return volume.Explain(dir, err)
		}
		links, err := archive.Extract(ctx, src, info.Size(), sub)
		sub.Close()
		if err != nil {
			return err
		}
		undo, err := archive.Merge(f, stage, dir, old, false)
		if err != nil {
			return err
		}
		// Where a link leads depends on where it ended up, so this is checked
		// in place and by os.Root, which knows about links on the way.
		for _, link := range links {
			if _, err := f.Root.Stat(path.Join(dir, link)); volume.Escapes(err) {
				return errors.Join(volume.Invalid("The archive contains a link that leads outside the server's directory: %s", strings.ToValidUTF8(link, "?")), undo())
			}
		}
		return nil
	})
}
