package backup

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/platform/platformtest"
)

type env struct {
	t       *testing.T
	vol     volume.Volume
	online  atomic.Bool
	locked  atomic.Bool
	events  chan nodeapi.Event
	backups string
	svc     *Service
	h       http.Handler
}

func (e *env) Volume(id string) (volume.Volume, error) {
	if id != "s1" {
		return volume.Volume{}, volume.ErrNotFound
	}
	return e.vol, nil
}

func (e *env) Lock(id, reason string) (func(), error) {
	if e.online.Load() || !e.locked.CompareAndSwap(false, true) {
		return nil, errors.New("The server must be stopped first.")
	}
	return func() { e.locked.Store(false) }, nil
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newEnv(t *testing.T) *env {
	base := t.TempDir()
	e := &env{t: t, vol: volume.Volume{Dir: filepath.Join(base, "volumes", "s1")}, events: make(chan nodeapi.Event, 10), backups: filepath.Join(base, "backups")}
	must(t, os.MkdirAll(e.vol.Dir, 0o750))
	e.svc = New(e.backups, e, func(ev nodeapi.Event) { e.events <- ev })
	mux := http.NewServeMux()
	e.svc.Register(mux)
	e.h = mux
	return e
}

func (e *env) path(name string) string { return filepath.Join(e.vol.Dir, name) }

func (e *env) write(name, content string) {
	e.t.Helper()
	must(e.t, os.MkdirAll(filepath.Dir(e.path(name)), 0o755))
	must(e.t, os.WriteFile(e.path(name), []byte(content), 0o644))
}

func (e *env) do(method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, httptest.NewRequest(method, "/v1/servers/"+path, strings.NewReader(body)))
	return w
}

func (e *env) result(kind string) nodeapi.BackupResult {
	e.t.Helper()
	select {
	case ev := <-e.events:
		if ev.Type != kind || ev.ServerID != "s1" || ev.Backup == nil {
			e.t.Fatalf("unexpected event %+v", ev)
		}
		return *ev.Backup
	case <-time.After(30 * time.Second):
		e.t.Fatal("no event")
		panic("")
	}
}

func (e *env) backup(id string) nodeapi.BackupResult {
	e.t.Helper()
	if w := e.do("POST", "s1/backups", `{"backup_id":"`+id+`"}`); w.Code != 202 {
		e.t.Fatal(w.Code, w.Body)
	}
	return e.result("backup")
}

func (e *env) restore(id string, wipe bool) nodeapi.BackupResult {
	e.t.Helper()
	if w := e.do("POST", "s1/backups/"+id+"/restore", fmt.Sprintf(`{"wipe":%v}`, wipe)); w.Code != 202 {
		e.t.Fatal(w.Code, w.Body)
	}
	res := e.result("restore")
	if e.locked.Load() {
		e.t.Error("still locked")
	}
	return res
}

// snapshot describes everything in the volume.
func (e *env) snapshot() string {
	e.t.Helper()
	var b strings.Builder
	must(e.t, filepath.WalkDir(e.vol.Dir, func(p string, d fs.DirEntry, err error) error {
		must(e.t, err)
		info, err := d.Info()
		must(e.t, err)
		rel, _ := filepath.Rel(e.vol.Dir, p)
		content := ""
		switch {
		case d.Type() == fs.ModeSymlink:
			content, _ = os.Readlink(p)
		case d.Type().IsRegular() && info.Size() < 1<<20:
			raw, err := os.ReadFile(p)
			must(e.t, err)
			content = string(raw)
		}
		size := info.Size()
		if d.IsDir() {
			size = 0
		}
		fmt.Fprintf(&b, "%q %v %d %q\n", rel, info.Mode(), size, content)
		return nil
	}))
	return b.String()
}

func (e *env) fill() {
	e.write("server.jar", "jar")
	e.write("world/level.dat", "level")
	e.write("world/"+platformtest.Odd, "odd")
	e.write("run.sh", "#!/bin/sh")
	must(e.t, os.Chmod(e.path("run.sh"), 0o750))
	must(e.t, os.Mkdir(e.path("empty"), 0o700))
	must(e.t, os.Link(e.path("server.jar"), e.path("hard.jar")))
	must(e.t, os.Symlink("world", e.path("link")))
	must(e.t, os.Symlink("/", e.path("wine-z")))
	sparse, err := os.Create(e.path("map.db"))
	must(e.t, err)
	size := int64(200 << 20)
	if runtime.GOOS == "windows" { // which really writes all of it
		size = 20 << 20
	}
	_, err = sparse.WriteAt([]byte("end"), size)
	must(e.t, err)
	must(e.t, sparse.Close())
}

func TestBackupAndRestore(t *testing.T) {
	for _, wipe := range []bool{true, false} {
		t.Run(fmt.Sprint("wipe=", wipe), func(t *testing.T) {
			e := newEnv(t)
			e.vol.LimitBytes = 4 << 20 // the sparse file only fits as a sparse file
			e.fill()
			want := e.snapshot()
			res := e.backup("b1")
			if !res.OK || res.BackupID != "b1" {
				t.Fatalf("%+v", res)
			}
			raw, err := os.ReadFile(filepath.Join(e.backups, "s1", "b1.tar.zst"))
			must(t, err)
			sum := sha256.Sum256(raw)
			if res.SizeBytes != int64(len(raw)) || res.SHA256 != hex.EncodeToString(sum[:]) {
				t.Errorf("%+v does not describe the file", res)
			}

			e.write("world/level.dat", "changed")
			must(t, os.Remove(e.path("run.sh")))
			must(t, os.Remove(e.path("server.jar")))
			e.write("server.jar/now a folder", "x")
			e.write("new.txt", "new")
			if res := e.restore("b1", wipe); !res.OK {
				t.Fatalf("%+v", res)
			}
			if _, err := os.Stat(e.path("new.txt")); (err == nil) == wipe {
				t.Error("new.txt:", err)
			}
			os.Remove(e.path("new.txt"))
			if got := e.snapshot(); got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
			if entries, _ := os.ReadDir(filepath.Dir(e.vol.Dir)); len(entries) != 1 {
				t.Error("left behind", entries)
			}
		})
	}
}

func TestReadableByStandardTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("its tar does not understand every name")
	}
	if _, err := exec.LookPath("zstd"); err != nil {
		t.Skip("zstd is not installed")
	}
	e := newEnv(t)
	e.fill()
	e.backup("b1")
	dir := filepath.Join(e.backups, "s1")
	check := exec.Command("sha256sum", "-c", "b1.tar.zst.sha256")
	check.Dir = dir
	if out, err := check.CombinedOutput(); err != nil {
		t.Errorf("sha256sum: %s", out)
	}
	out, err := exec.Command("tar", "--zstd", "-tf", filepath.Join(dir, "b1.tar.zst")).CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("world/level.dat")) {
		t.Errorf("tar: %s", out)
	}
}

// The game rewrites, truncates, deletes and replaces files during the backup.
func TestBackupWhileRunning(t *testing.T) {
	e := newEnv(t)
	secret := filepath.Join(filepath.Dir(e.backups), "secret")
	must(t, os.WriteFile(secret, []byte("SECRET"), 0o600))
	noise := make([]byte, 300<<10)
	rand.Read(noise)
	for i := range 200 {
		e.write(fmt.Sprintf("world/%d/region", i), string(noise))
	}
	var stop atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; !stop.Load(); i++ {
			d := e.path(fmt.Sprintf("world/%d", i%200))
			switch i % 5 {
			case 0:
				os.Truncate(d+"/region", 10)
			case 1:
				os.RemoveAll(d)
			case 2:
				os.Remove(d + "/region")
				platformtest.Mkfifo(d+"/region", 0o644)
			case 3:
				os.Remove(d + "/region")
				os.Symlink(secret, d+"/region")
			case 4:
				os.WriteFile(d+"/tmp", noise, 0o644)
				os.Rename(d+"/tmp", d+"/region")
			}
		}
	}()
	for i := range 5 {
		if res := e.backup(fmt.Sprint("b", i)); !res.OK {
			t.Errorf("%+v", res)
		}
	}
	stop.Store(true)
	<-done
	for i := range 5 {
		if res := e.restore(fmt.Sprint("b", i), true); !res.OK {
			t.Errorf("%+v", res)
		}
		filepath.WalkDir(e.vol.Dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if b, _ := os.ReadFile(p); string(b) == "SECRET" {
					t.Error("the secret is in the backup as", p)
				}
			}
			return nil
		})
	}
}

func TestDamagedBackupChangesNothing(t *testing.T) {
	e := newEnv(t)
	e.fill()
	noise := make([]byte, 1<<20)
	rand.Read(noise)
	e.write("noise", string(noise))
	e.backup("b1")
	file := filepath.Join(e.backups, "s1", "b1.tar.zst")
	good, err := os.ReadFile(file)
	must(t, err)
	want := e.snapshot()
	for name, bad := range map[string][]byte{
		"flipped":   append(append(bytes.Clone(good[:len(good)/2]), good[len(good)/2]^1), good[len(good)/2+1:]...),
		"truncated": good[:len(good)-100],
		"extended":  append(bytes.Clone(good), 0),
		"empty":     {},
	} {
		must(t, os.WriteFile(file, bad, 0o600))
		for _, wipe := range []bool{true, false} {
			if res := e.restore("b1", wipe); res.OK || !strings.Contains(res.Error, "damaged") {
				t.Errorf("%s: %+v", name, res)
			}
			if e.snapshot() != want {
				t.Errorf("%s: files changed", name)
			}
		}
	}
	if runtime.GOOS == "windows" {
		return // no folder is read-only there
	}
	// Failing half way through the merge, here because a folder cannot be
	// emptied, must also bring everything back.
	must(t, os.WriteFile(file, good, 0o600))
	e.write("world/level.dat", "current")
	must(t, os.Chmod(e.path("world"), 0o555))
	defer func() { os.Chmod(e.path("world"), 0o755) }()
	want = e.snapshot()
	if res := e.restore("b1", false); res.OK {
		t.Error("restore into a read-only folder succeeded")
	}
	if got := e.snapshot(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestRequests(t *testing.T) {
	e := newEnv(t)
	e.write("a", "a")
	res := e.backup("b1")
	expect := func(code int, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := e.do(method, path, body)
		if w.Code != code {
			t.Errorf("%s %s = %d %s, want %d", method, path, w.Code, w.Body, code)
		}
		if w.Code >= 400 && method != "HEAD" {
			var body struct{ Code, Message string }
			if json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Code == "" || body.Message == "" {
				t.Errorf("error without explanation: %s", w.Body)
			}
		}
		return w
	}
	expect(409, "POST", "s1/backups", `{"backup_id":"b1"}`)
	expect(404, "POST", "s2/backups", `{"backup_id":"b1"}`)
	expect(400, "POST", "s1/backups", `{"backup_id":"../b1"}`)
	expect(400, "POST", "s1/backups", `{`)
	expect(404, "GET", "s1/backups/b2", "")
	expect(400, "GET", "s1/backups/..%2f..%2fb2", "")
	expect(404, "POST", "s1/backups/b2/restore", `{}`)
	e.online.Store(true)
	expect(409, "POST", "s1/backups/b1/restore", `{}`)
	e.online.Store(false)

	w := expect(200, "GET", "s1/backups/b1", "")
	body, _ := io.ReadAll(w.Body)
	if int64(len(body)) != res.SizeBytes || w.Header().Get("Content-Length") != fmt.Sprint(res.SizeBytes) || w.Header().Get("ETag") != `"`+res.SHA256+`"` {
		t.Error(w.Header(), len(body))
	}
	expect(200, "HEAD", "s1/backups/b1", "")
	expect(204, "DELETE", "s1/backups/b1", "")
	expect(404, "DELETE", "s1/backups/b1", "")
	if entries, _ := os.ReadDir(filepath.Join(e.backups, "s1")); len(entries) != 0 {
		t.Error("left behind", entries)
	}
}

func TestOneAtATimeAndDeleteServer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a file with a hole of 2 TiB takes up 2 TiB there")
	}
	e := newEnv(t)
	// An endless source of work: a sparse file of 2 TiB.
	f, err := os.Create(e.path("huge"))
	must(t, err)
	must(t, f.Truncate(2<<40))
	f.Close()
	if w := e.do("POST", "s1/backups", `{"backup_id":"b1"}`); w.Code != 202 {
		t.Fatal(w.Body)
	}
	for _, r := range [][2]string{{"POST", "s1/backups"}, {"GET", "s1/backups/b1"}} {
		if w := e.do(r[0], r[1], `{"backup_id":"b2"}`); w.Code != 409 {
			t.Error(r, w.Code, w.Body)
		}
	}
	// Deleting it stops the work and makes room for the next one at once.
	if w := e.do("DELETE", "s1/backups/b1", ""); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	if res := e.result("backup"); res.OK || res.BackupID != "b1" {
		t.Error(res)
	}
	if w := e.do("POST", "s1/backups", `{"backup_id":"b2"}`); w.Code != 202 {
		t.Fatal(w.Body)
	}
	must(t, e.svc.DeleteServer("s1"))
	if res := e.result("backup"); res.OK {
		t.Error(res)
	}
	if _, err := os.Stat(filepath.Join(e.backups, "s1")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("backups are still there")
	}
	must(t, e.svc.DeleteServer("s1"))
	if e.svc.DeleteServer("..") == nil {
		t.Error("accepted ..")
	}
}

func TestLeftoversAreRemoved(t *testing.T) {
	e := newEnv(t)
	must(t, os.MkdirAll(filepath.Join(e.backups, "s1"), 0o700))
	p := filepath.Join(e.backups, "s1", "b9.tar.zst.partial")
	must(t, os.WriteFile(p, nil, 0o600))
	New(e.backups, e, nil)
	if _, err := os.Stat(p); err == nil {
		t.Error("unfinished backup is still there")
	}
}

// A node that is killed during a restore must say so when it is back, and not
// keep what it had unpacked.
func TestInterruptedRestoreIsReported(t *testing.T) {
	e := newEnv(t)
	e.write("world", "good")
	if r := e.backup("b1"); !r.OK {
		t.Fatal(r)
	}
	stage := filepath.Join(filepath.Dir(e.vol.Dir), ".restore-s1")
	restart := func() {
		t.Helper()
		e.svc = New(e.backups, e, func(ev nodeapi.Event) { e.events <- ev })
		mux := http.NewServeMux()
		e.svc.Register(mux)
		e.h = mux
		if r := e.result("restore"); r.OK || r.BackupID != "b1" || !strings.Contains(r.Error, "Restore the backup again") {
			t.Fatalf("%+v", r)
		}
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
			left, _ := filepath.Glob(stage + "*")
			if len(left) == 0 && !e.svc.busy("s1", "") {
				break
			}
			if time.Now().After(end) {
				t.Fatal("still there: ", left)
			}
		}
		if b, err := os.ReadFile(e.path("world")); err != nil || string(b) != "good" {
			t.Fatalf("%q %v", b, err)
		}
	}
	mark := filepath.Join(e.backups, "s1", restoringMark)
	half := func(dir string) {
		must(t, os.MkdirAll(dir, 0o700))
		must(t, os.WriteFile(filepath.Join(dir, "world"), []byte("ha"), 0o600))
	}

	half(stage)
	must(t, os.WriteFile(mark, []byte("b1"), 0o600))
	restart()

	// The same between the two renames of a file system that cannot exchange.
	half(stage)
	must(t, os.WriteFile(mark, []byte("b1"), 0o600))
	must(t, os.Rename(e.vol.Dir, stage+"-old"))
	restart()

	// A restore that ends leaves no mark, however it ends.
	for _, wipe := range []bool{true, false} {
		if r := e.restore("b1", wipe); !r.OK {
			t.Fatal(r)
		}
	}
	if _, err := os.Stat(mark); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	New(e.backups, e, func(ev nodeapi.Event) { t.Errorf("unexpected %+v", ev) })
}

func TestExchangeInTwoSteps(t *testing.T) {
	dir := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "live", "old"), 0o755))
	must(t, os.MkdirAll(filepath.Join(dir, "stage", "new"), 0o755))
	root, err := os.OpenRoot(dir)
	must(t, err)
	defer root.Close()
	must(t, exchange(root, "stage", "live"))
	for _, name := range []string{"live/new", "stage/old"} {
		if _, err := root.Stat(name); err != nil {
			t.Error(err)
		}
	}
}

func TestRestoreOwnership(t *testing.T) {
	groups, _ := os.Getgroups() // Windows has none
	gid := -1
	for _, g := range groups {
		if g != os.Getgid() {
			gid = g
		}
	}
	if gid < 0 {
		t.Skip("needs a second group")
	}
	e := newEnv(t)
	e.fill()
	e.backup("b1")
	e.vol.Chown, e.vol.UID, e.vol.GID = true, os.Getuid(), gid
	if res := e.restore("b1", true); !res.OK {
		t.Fatal(res)
	}
	must(t, filepath.WalkDir(e.vol.Dir, func(p string, d fs.DirEntry, err error) error {
		must(t, err)
		info, err := d.Info()
		must(t, err)
		if _, owner := platformtest.Owner(info); owner != gid {
			t.Errorf("%s belongs to group %d", p, owner)
		}
		return nil
	}))
}
