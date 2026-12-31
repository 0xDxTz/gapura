package volume

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/platform/platformtest"
)

func openTemp(t *testing.T, v Volume) *FS {
	t.Helper()
	if v.Dir == "" {
		v.Dir = filepath.Join(t.TempDir(), "volume")
		if err := os.Mkdir(v.Dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f, err := Open(v)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// within fails the test when fn hangs, as it would on a FIFO.
func within(t *testing.T, d time.Duration, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); fn() }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatal("hangs")
	}
}

// Go before 1.26.10 followed "a -> b/ -> /outside" out of an os.Root.
func TestRootHoldsTrailingSlashLinks(t *testing.T) {
	f := openTemp(t, Volume{})
	outside := t.TempDir()
	must(t, os.Symlink(outside, filepath.Join(f.vol.Dir, "b")))
	must(t, os.Symlink("b/", filepath.Join(f.vol.Dir, "a")))
	for _, name := range []string{"a", "b", "a/.", "b/"} {
		if _, err := f.Root.Stat(name); !Escapes(err) {
			t.Errorf("Stat(%q) = %v, want an escape error. The Go toolchain is too old.", name, err)
		}
		if _, err := OpenDir(f.Root, name); !Escapes(err) {
			t.Errorf("OpenDir(%q) = %v", name, err)
		}
	}
}

func TestSpecialFilesNeverBlock(t *testing.T) {
	if !platformtest.Fifos {
		t.Skip("no such files here")
	}
	f := openTemp(t, Volume{})
	must(t, platformtest.Mkfifo(filepath.Join(f.vol.Dir, "fifo"), 0o644))
	within(t, 5*time.Second, func() {
		for _, flag := range []int{os.O_RDONLY, os.O_WRONLY, os.O_RDWR} {
			if _, _, err := f.OpenFile("fifo", flag); err == nil || Explain("fifo", err).Status != 400 {
				t.Errorf("OpenFile(fifo, %d) = %v", flag, err)
			}
		}
		if _, err := OpenDir(f.Root, "fifo"); err == nil {
			t.Error("OpenDir(fifo) succeeded")
		}
		if err := f.ReadDir("fifo", nil); err == nil {
			t.Error("ReadDir(fifo) succeeded")
		}
		if _, err := Usage(context.Background(), f.vol.Dir); err != nil {
			t.Error(err)
		}
	})
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"": ".", "/": ".", "/a/b": "a/b", "../../etc": "etc", "/a/../../b/": "b", "a//./b": "a/b",
	} {
		if got, err := Clean(in); err != nil || got != want {
			t.Errorf("Clean(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"a\x00b", strings.Repeat("a/", 3000)} {
		if _, err := Clean(in); err == nil {
			t.Errorf("Clean(%.10q) succeeded", in)
		}
	}
}

func TestFindInvalidUTF8(t *testing.T) {
	if !strings.HasSuffix(platformtest.Odd, "\xff") {
		t.Skip("all names are UTF-8 here")
	}
	f := openTemp(t, Volume{})
	must(t, os.MkdirAll(filepath.Join(f.vol.Dir, "d\xff\xfe", "x"), 0o755))
	name, err := f.Find(Display("d\xff\xfe/x"))
	if err != nil || name != "d\xff\xfe/x" {
		t.Fatalf("Find = %q, %v", name, err)
	}
	must(t, os.Mkdir(filepath.Join(f.vol.Dir, "d\xfe\xff"), 0o755))
	if name, err := f.Find(Display("d\xff\xfe")); err == nil {
		t.Fatalf("ambiguous name resolved to %q", name)
	}
}

func TestFollow(t *testing.T) {
	f := openTemp(t, Volume{})
	must(t, f.MkdirAll("a/b"))
	must(t, f.Symlink("../target", "a/link"))
	must(t, f.Symlink("link", "a/link2"))
	must(t, f.Symlink("/etc/passwd", "abs"))
	must(t, f.Symlink("loop", "loop"))
	name, err := f.Follow("a/link2")
	must(t, err)
	must(t, f.Root.WriteFile(name, nil, 0o600))
	if _, err := f.Root.Lstat("target"); err != nil {
		t.Error("link was not followed to its target:", err)
	}
	for _, name := range []string{"abs", "loop"} {
		if got, err := f.Follow(name); err == nil {
			t.Errorf("Follow(%s) = %q", name, got)
		}
	}
}

// deep makes a chain of folders no path could name.
func deep(t *testing.T, dir string, levels int) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	must(t, err)
	for range levels {
		must(t, root.Mkdir("d", 0o755))
		next, err := OpenDir(root, "d")
		must(t, err)
		root.Close()
		root = next
	}
	must(t, root.WriteFile("file", []byte("x"), 0o400))
	root.Close()
}

func TestRemoveAll(t *testing.T) {
	f := openTemp(t, Volume{})
	outside := t.TempDir()
	must(t, os.WriteFile(filepath.Join(outside, "keep"), nil, 0o600))
	must(t, f.MkdirAll("x/deep"))
	levels := 3000
	if runtime.GOOS == "windows" { // where each level takes longer than the one before
		levels = 2 * MaxDepth
	}
	deep(t, filepath.Join(f.vol.Dir, "x/deep"), levels)
	must(t, os.Symlink(outside, filepath.Join(f.vol.Dir, "x/out")))
	must(t, platformtest.Mkfifo(filepath.Join(f.vol.Dir, "x/fifo"), 0))
	must(t, f.MkdirAll("x/readonly/dir"))
	must(t, os.Chmod(filepath.Join(f.vol.Dir, "x/readonly/dir"), 0))
	must(t, os.Chmod(filepath.Join(f.vol.Dir, "x/readonly"), 0o555))
	for i := range 1500 {
		must(t, f.Root.WriteFile(fmt.Sprintf("x/%d", i), nil, 0o600))
	}

	if err := f.Walk(context.Background(), "x", func(Entry) error { return nil }); !errors.Is(err, ErrTooDeep) && !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Walk of a deep tree = %v", err)
	}
	before := platformtest.OpenFiles()
	within(t, 30*time.Second, func() {
		if err := RemoveAll(context.Background(), f.Root, "x"); err != nil {
			t.Error(err)
		}
	})
	if n := platformtest.OpenFiles(); n > before+platformtest.Noise {
		t.Errorf("leaked %d descriptors", n-before)
	}
	if _, err := f.Root.Lstat("x"); !errors.Is(err, fs.ErrNotExist) {
		t.Error("x is still there")
	}
	if _, err := os.Stat(filepath.Join(outside, "keep")); err != nil {
		t.Error("followed a link:", err)
	}
	must(t, RemoveAll(context.Background(), f.Root, "x"))
	must(t, RemoveAll(context.Background(), f.Root, "no/such"))
}

func TestUsageAndLimit(t *testing.T) {
	const mib = 1 << 20
	v := Volume{LimitBytes: 8 * mib, UsedBytes: 0} // the measurement is outdated
	f := openTemp(t, v)
	must(t, f.Root.WriteFile("a", make([]byte, 5*mib), 0o644))
	if platformtest.Links {
		must(t, f.Root.Link("a", "b"))
		file, err := f.Create("sparse", 0o644)
		must(t, err)
		must(t, file.Truncate(1<<40))
		file.Close()
	}
	used, err := Usage(context.Background(), f.vol.Dir)
	must(t, err)
	if used < 5*mib || used > 6*mib {
		t.Errorf("usage = %d", used)
	}

	f2 := openTemp(t, Volume{Dir: f.vol.Dir, LimitBytes: 8 * mib, UsedBytes: 8 * mib})
	must(t, f2.Take(2*mib)) // measured again instead of trusting UsedBytes
	if err := f2.Take(7 * mib); Explain("", err).Body.Code != "quota_exceeded" {
		t.Errorf("Take beyond the limit = %v", err)
	}
}

func TestForeignHardLinks(t *testing.T) {
	if !platformtest.Links {
		t.Skip("there is only one user here")
	}
	f := openTemp(t, Volume{})
	must(t, f.Root.WriteFile("a", []byte("x"), 0o644))
	must(t, f.Root.Link("a", "b"))
	// As if the volume belonged to another user than the file.
	f.vol.Chown, f.vol.UID = true, os.Getuid()+1
	if _, _, err := f.OpenFile("b", os.O_RDONLY); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("OpenFile = %v", err)
	}
	if err := f.Chmod("b", 0o777); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Chmod = %v", err)
	}
}

// The game swaps a folder for a link to a secret outside as fast as it can
// while the node works through that name.
func TestSymlinkSwapRace(t *testing.T) {
	f := openTemp(t, Volume{})
	outside := t.TempDir()
	must(t, os.WriteFile(filepath.Join(outside, "file"), []byte("SECRET"), 0o600))
	must(t, f.MkdirAll("real/sub"))
	must(t, f.Root.WriteFile("real/file", []byte("public"), 0o644))
	must(t, f.Root.WriteFile("real/sub/file", []byte("public"), 0o644))
	must(t, os.Symlink(outside, filepath.Join(f.vol.Dir, "evil")))
	must(t, platformtest.Mkfifo(filepath.Join(f.vol.Dir, "fifo"), 0o644))

	var stop atomic.Bool
	swapped := make(chan struct{})
	go func() {
		defer close(swapped)
		p := func(n string) string { return filepath.Join(f.vol.Dir, n) }
		for i := 0; !stop.Load(); i++ {
			other := []string{"evil", "fifo"}[i%2]
			os.Rename(p("real"), p("away"))
			os.Rename(p(other), p("real"))
			os.Rename(p("real"), p(other))
			os.Rename(p("away"), p("real"))
		}
	}()
	within(t, 30*time.Second, func() {
		buf := make([]byte, 16)
		for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
			if file, _, err := f.OpenFile("real/file", os.O_RDONLY); err == nil {
				n, _ := file.Read(buf)
				file.Close()
				if string(buf[:n]) != "public" {
					t.Errorf("read %q", buf[:n])
					return
				}
			}
			if file, err := f.Create("real/new", 0o644); err == nil {
				file.Close()
			}
			f.Mkdir("real/dir", 0o755)
			f.Chmod("real/file", 0o600)
			f.Walk(context.Background(), ".", func(e Entry) error {
				if file, _, err := e.Open(); err == nil {
					n, _ := file.Read(buf)
					file.Close()
					if string(buf[:n]) == "SECRET" {
						return fmt.Errorf("read the secret through %s", e.Path)
					}
				}
				return nil
			})
			RemoveAll(context.Background(), f.Root, "real/dir")
			RemoveAll(context.Background(), f.Root, "real/new")
		}
	})
	stop.Store(true)
	<-swapped
	entries, err := os.ReadDir(outside)
	must(t, err)
	if len(entries) != 1 {
		t.Errorf("something was written outside: %v", entries)
	}
}

func FuzzPaths(f *testing.F) {
	for _, s := range []string{"a/b", "../x", "link/x", "/etc/passwd", "a/../../b", "\xff/\uFFFD", "link/../link/", "\\..\\x"} {
		f.Add(s)
	}
	base := f.TempDir()
	dir := filepath.Join(base, "volume")
	os.Mkdir(dir, 0o755)
	os.Symlink("..", filepath.Join(dir, "link"))
	os.Symlink("link/", filepath.Join(dir, "link2"))
	f.Fuzz(func(t *testing.T, p string) {
		v, err := Open(Volume{Dir: dir})
		must(t, err)
		defer v.Close()
		name, err := v.Find(p)
		if err != nil {
			return
		}
		if file, err := v.Create(name, 0o644); err == nil {
			file.Close()
			v.Root.Remove(name)
		}
		if v.Mkdir(name, 0o755) == nil {
			v.Root.Remove(name)
		}
		if target, err := v.Follow(name); err == nil {
			if file, err := v.Create(target, 0o644); err == nil {
				file.Close()
				v.Root.Remove(target)
			}
		}
		if entries, _ := os.ReadDir(base); len(entries) != 1 {
			t.Fatalf("%q led outside: %v", p, entries)
		}
	})
}

// A running game deletes folders at any moment of a walk.
func TestWalkSurvivesVanishingFolders(t *testing.T) {
	remove := func(t *testing.T, f *FS, name string) {
		t.Helper()
		must(t, os.RemoveAll(filepath.Join(f.vol.Dir, name)))
	}
	fill := func(t *testing.T, f *FS) {
		t.Helper()
		must(t, f.MkdirAll("dir/many"))
		for i := range 3000 { // more than one read of the directory
			must(t, f.Root.WriteFile(fmt.Sprintf("dir/many/%d", i), nil, 0o600))
		}
		must(t, f.MkdirAll("other"))
	}
	t.Run("before it is opened", func(t *testing.T) {
		f := openTemp(t, Volume{})
		fill(t, f)
		must(t, f.Walk(context.Background(), ".", func(e Entry) error {
			if e.Path == "dir/many" {
				remove(t, f, "dir")
			}
			return nil
		}))
	})
	t.Run("half read", func(t *testing.T) {
		f := openTemp(t, Volume{})
		fill(t, f)
		seen := 0
		must(t, f.Walk(context.Background(), ".", func(e Entry) error {
			if strings.HasPrefix(e.Path, "dir/many/") {
				if seen++; seen == 1 {
					remove(t, f, "dir")
				}
			}
			return nil
		}))
		if seen == 0 || seen == 3000 {
			t.Errorf("saw %d files, so the folder did not vanish half way", seen)
		}
	})
	t.Run("open but not read", func(t *testing.T) {
		f := openTemp(t, Volume{})
		fill(t, f)
		sub, err := OpenDir(f.Root, "dir")
		must(t, err)
		defer sub.Close()
		remove(t, f, "dir")
		must(t, readRoot(sub, func(fs.DirEntry) error { return nil }))
	})
	t.Run("errors of the callback are kept", func(t *testing.T) {
		f := openTemp(t, Volume{})
		fill(t, f)
		err := f.Walk(context.Background(), ".", func(e Entry) error {
			if e.Info.IsDir() {
				return nil
			}
			return fs.ErrNotExist // for example a destination that vanished
		})
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Walk = %v", err)
		}
	})
}
