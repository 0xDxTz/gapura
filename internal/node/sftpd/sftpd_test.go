package sftpd

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/platform/platformtest"
)

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func connect(t testing.TB, v volume.Volume, readOnly bool) *sftp.Client {
	t.Helper()
	a, b := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- Serve(context.Background(), a, v, readOnly) }()
	c, err := sftp.NewClientPipe(b, b)
	must(t, err)
	t.Cleanup(func() {
		c.Close()
		b.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("Serve does not end")
		}
	})
	return c
}

func newVolume(t testing.TB) volume.Volume {
	dir := filepath.Join(t.TempDir(), "volume")
	must(t, os.Mkdir(dir, 0o755))
	return volume.Volume{Dir: dir}
}

func put(c *sftp.Client, name, content string, flags int) error {
	f, err := c.OpenFile(name, flags)
	if err != nil {
		return err
	}
	_, err = f.Write([]byte(content))
	return errors.Join(err, f.Close())
}

func get(t *testing.T, c *sftp.Client, name string) string {
	t.Helper()
	f, err := c.Open(name)
	must(t, err)
	defer f.Close()
	b, err := io.ReadAll(f)
	must(t, err)
	return string(b)
}

func TestSession(t *testing.T) {
	v := newVolume(t)
	c := connect(t, v, false)
	const create = os.O_WRONLY | os.O_CREATE
	must(t, c.MkdirAll("/a/b"))
	must(t, put(c, "/a/b/f", "hello world", create|os.O_TRUNC))
	must(t, put(c, "/a/b/f", "HELLO", create))
	if got := get(t, c, "a/b/f"); got != "HELLO world" {
		t.Errorf("overwrite: %q", got)
	}
	must(t, put(c, "/a/b/f", "!", os.O_WRONLY|os.O_APPEND))
	if got := get(t, c, "a/b/f"); got != "HELLO world!" {
		t.Errorf("append: %q", got)
	}
	must(t, put(c, "/a/b/f", "bye", create|os.O_TRUNC))
	if got := get(t, c, "a/b/f"); got != "bye" {
		t.Errorf("truncate: %q", got)
	}
	if err := put(c, "/a/b/f", "x", create|os.O_EXCL); err == nil {
		t.Error("exclusive create of an existing file succeeded")
	}
	rw, err := c.OpenFile("/a/b/rw", os.O_RDWR|os.O_CREATE)
	must(t, err)
	_, err = rw.WriteAt([]byte("abc"), 0)
	must(t, err)
	buf := make([]byte, 3)
	if _, err := rw.ReadAt(buf, 0); (err != nil && err != io.EOF) || string(buf) != "abc" {
		t.Error(err, buf)
	}
	must(t, rw.Close())

	when := time.Unix(1_600_000_000, 0)
	must(t, c.Chtimes("/a/b/f", when, when))
	must(t, c.Chmod("/a/b/f", 0o4750))
	must(t, c.Truncate("/a/b/f", 1))
	must(t, c.Chtimes("/a/b/f", when, when))
	info, err := c.Stat("/a/b/f")
	must(t, err)
	if info.Mode() != platformtest.Mode(0o750) || info.Size() != 1 || !info.ModTime().Equal(when) {
		t.Errorf("%v %d %v", info.Mode(), info.Size(), info.ModTime())
	}

	must(t, put(c, "/other", "other", create))
	if err := c.Rename("/a/b/f", "/other"); err == nil {
		t.Error("rename replaced a file")
	}
	must(t, c.PosixRename("/a/b/f", "/other"))
	if got := get(t, c, "/other"); got != "b" {
		t.Errorf("posix-rename: %q", got)
	}
	must(t, c.Rename("/other", "/moved"))
	if err := c.RemoveDirectory("/a"); err == nil {
		t.Error("removed a folder with content")
	}
	if err := c.Remove("/nope"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
	must(t, c.Remove("/a/b/rw"))
	must(t, c.RemoveDirectory("/a/b"))
	must(t, c.Link("/moved", "/hard"))
	if _, err := c.StatVFS("/"); err != nil {
		t.Error(err)
	}
	for i := range 250 {
		must(t, os.WriteFile(filepath.Join(v.Dir, "a", fmt.Sprint(i)), nil, 0o644))
	}
	if entries, err := c.ReadDir("/a"); err != nil || len(entries) != 250 {
		t.Error(len(entries), err)
	}
}

func TestLinksAndSpecialFiles(t *testing.T) {
	v := newVolume(t)
	secret := filepath.Join(filepath.Dir(v.Dir), "secret")
	must(t, os.WriteFile(secret, []byte("SECRET"), 0o644))
	must(t, os.Symlink(secret, filepath.Join(v.Dir, "abs")))
	must(t, os.Symlink("..", filepath.Join(v.Dir, "up")))
	must(t, platformtest.Mkfifo(filepath.Join(v.Dir, "fifo"), 0o644))
	must(t, os.MkdirAll(filepath.Join(v.Dir, "d/e"), 0o755))
	must(t, os.WriteFile(filepath.Join(v.Dir, "f"), []byte("fine"), 0o644))
	c := connect(t, v, false)
	for _, p := range []string{"/abs", "/up/secret", "/../secret", "/fifo", "../../../secret"} {
		if f, err := c.Open(p); err == nil {
			t.Errorf("opened %s", f.Name())
		}
		if err := put(c, p+"x", "x", os.O_WRONLY|os.O_CREATE); err == nil && strings.HasPrefix(p, "/up") {
			t.Errorf("wrote %s", p)
		}
	}
	for name, err := range map[string]error{
		"rename out": c.Rename("/f", "/up/f"), "list": func() error { _, err := c.ReadDir("/up"); return err }(),
		"link out": c.Symlink("../..", "/d/out"), "root": c.RemoveDirectory("/"),
	} {
		if err == nil {
			t.Errorf("%s succeeded", name)
		}
	}
	if err := c.Chmod("/abs", 0o777); err == nil && runtime.GOOS != "windows" { // where it changes the link itself
		t.Error("setstat succeeded")
	}
	if _, err := os.Lstat(filepath.Join(v.Dir, "d/out")); err == nil {
		t.Error("the refused link exists")
	}
	if target, err := c.ReadLink("/abs"); err != nil || target != filepath.ToSlash(secret) {
		t.Error(target, err)
	}
	must(t, c.Symlink("/f", "/d/e/in"))
	must(t, c.Symlink("../f", "/d/in"))
	if get(t, c, "/d/e/in") != "fine" || get(t, c, "/d/in") != "fine" {
		t.Error("links inside the volume do not work")
	}
	if info, err := os.Stat(secret); err != nil || info.Mode() != platformtest.Mode(0o644) {
		t.Error("the secret changed", err)
	}
}

func TestReadOnly(t *testing.T) {
	v := newVolume(t)
	must(t, os.WriteFile(filepath.Join(v.Dir, "f"), []byte("x"), 0o644))
	c := connect(t, v, true)
	if get(t, c, "/f") != "x" {
		t.Error("cannot read")
	}
	for name, err := range map[string]error{
		"write": put(c, "/f", "y", os.O_WRONLY), "read-write": put(c, "/f", "y", os.O_RDWR), "append": put(c, "/f", "y", os.O_APPEND|os.O_WRONLY),
		"create": put(c, "/g", "y", os.O_CREATE|os.O_WRONLY), "truncate": put(c, "/f", "", os.O_TRUNC), "remove": c.Remove("/f"),
		"mkdir": c.Mkdir("/d"), "rename": c.Rename("/f", "/g"), "posix-rename": c.PosixRename("/f", "/g"), "chmod": c.Chmod("/f", 0),
		"symlink": c.Symlink("f", "/l"), "link": c.Link("/f", "/l"),
	} {
		if !errors.Is(err, fs.ErrPermission) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLimits(t *testing.T) {
	v := newVolume(t)
	v.LimitBytes = 1 << 20
	c := connect(t, v, false)
	if err := put(c, "/big", strings.Repeat("x", 2<<20), os.O_WRONLY|os.O_CREATE); err == nil || !strings.Contains(err.Error(), "disk limit") {
		t.Errorf("write beyond the limit: %v", err)
	}
	must(t, c.Remove("/big"))
	time.Sleep(time.Second)
	must(t, put(c, "/small", "x", os.O_WRONLY|os.O_CREATE))
	var open []*sftp.File
	for {
		f, err := c.Open("/small")
		if err != nil {
			break
		}
		if open = append(open, f); len(open) > maxHandles {
			t.Fatal("no limit on open files")
		}
	}
	for _, f := range open {
		must(t, f.Close())
	}
	f, err := c.Open("/small")
	must(t, err)
	f.Close()
}

func TestVolumeReplacedDuringSession(t *testing.T) {
	v := newVolume(t)
	c := connect(t, v, false)
	must(t, os.Rename(v.Dir, v.Dir+"-old"))
	must(t, os.Mkdir(v.Dir, 0o755))
	must(t, put(c, "/f", "x", os.O_WRONLY|os.O_CREATE))
	if _, err := os.Stat(filepath.Join(v.Dir, "f")); err != nil {
		t.Error("written to the replaced directory:", err)
	}
}

func TestContextEndsSession(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, a, newVolume(t), false) }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve ignores ctx")
	}
}

// stdio lets the real OpenSSH client talk to Serve without an SSH server:
// sftp -D runs a command and speaks SFTP with it.
func TestMain(m *testing.M) {
	if dir := os.Getenv("SFTPD_TEST_DIR"); dir != "" {
		if err := Serve(context.Background(), stdio{}, volume.Volume{Dir: dir}, false); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdio) Close() error                { return os.Stdin.Close() }

func TestOpenSSHClient(t *testing.T) {
	client, err := exec.LookPath("sftp")
	if err != nil {
		t.Skip("the OpenSSH client is not installed")
	}
	v := newVolume(t)
	local := t.TempDir()
	big := make([]byte, 20<<20)
	rand.Read(big)
	must(t, os.WriteFile(filepath.Join(local, "big"), big, 0o755))
	must(t, os.WriteFile(filepath.Join(local, "part"), big[:5<<20], 0o644))
	must(t, os.MkdirAll(filepath.Join(local, "tree/sub"), 0o755))
	must(t, os.WriteFile(filepath.Join(local, "tree/sub/f"), []byte("f"), 0o644))

	script := `put -p big
put part resumed
reput big resumed
get big back
put -r tree
rename tree moved
mkdir d
symlink /moved/sub/f d/l
ln big hard
chmod 600 d/l
rm hard
df
ls -la
rmdir nope
`
	// A leading "-" lets the script go on after the one command meant to fail.
	script = strings.Replace(script, "rmdir nope", "-rmdir nope", 1)
	cmd := exec.Command(client, "-b", "-", "-D", os.Args[0])
	cmd.Dir = local
	cmd.Env = append(os.Environ(), "SFTPD_TEST_DIR="+v.Dir)
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, p := range []string{filepath.Join(v.Dir, "big"), filepath.Join(v.Dir, "resumed"), filepath.Join(local, "back")} {
		if b, err := os.ReadFile(p); err != nil || !bytes.Equal(b, big) {
			t.Errorf("%s differs: %d bytes, %v", p, len(b), err)
		}
	}
	if info, err := os.Stat(filepath.Join(v.Dir, "big")); err != nil || info.Mode() != platformtest.Mode(0o755) {
		t.Error(info.Mode(), err)
	}
	if b, err := os.ReadFile(filepath.Join(v.Dir, "moved/sub/f")); err != nil || string(b) != "f" {
		t.Error(err)
	}
	if t.Failed() {
		t.Logf("%s", out)
	}
}

func TestHostileClientInput(t *testing.T) {
	v := newVolume(t)
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			a, b := net.Pipe()
			go io.Copy(io.Discard, b)
			go func() {
				junk := make([]byte, 4096)
				rand.Read(junk)
				copy(junk, []byte{0, 0, 0, byte(i), byte(i)})
				b.Write(junk)
				b.Close()
			}()
			Serve(context.Background(), a, v, false)
		})
	}
	wg.Wait()
}

func BenchmarkTransfer(b *testing.B) {
	v := newVolume(b)
	c := connect(b, v, false)
	data := make([]byte, 64<<20)
	b.Run("put", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		for b.Loop() {
			f, err := c.Create("/f")
			must(b, err)
			_, err = f.ReadFromWithConcurrency(bytes.NewReader(data), 64)
			must(b, err)
			f.Close()
		}
	})
	b.Run("get", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		for b.Loop() {
			f, err := c.Open("/f")
			must(b, err)
			_, err = f.WriteTo(io.Discard)
			must(b, err)
			f.Close()
		}
	})
}
