//go:build unix

package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/storage/s3test"
	"github.com/0xDxTz/gapura/internal/template"
)

// These tests run the real commands as processes of their own: a panel and two
// nodes that are killed, frozen and restarted.

func TestMain(m *testing.M) {
	if os.Getenv("GAPURA_TEST_RUN") != "" || (len(os.Args) > 1 && os.Args[1] == "shim") {
		os.Exit(run(os.Args[1:]))
	}
	os.Exit(m.Run())
}

const panelAddr = "127.0.0.1:22000"

type world struct {
	*testing.T
	dir     string
	client  http.Client
	procs   map[string]*exec.Cmd
	tokens  map[string]string
	nodeIDs map[string]string
}

func newWorld(t *testing.T) *world {
	if testing.Short() {
		t.Skip("runs processes")
	}
	l, err := net.Listen("tcp", panelAddr)
	if err != nil {
		t.Skip("port in use: ", err)
	}
	l.Close()
	jar, _ := cookiejar.New(nil)
	w := &world{T: t, dir: t.TempDir(), procs: map[string]*exec.Cmd{}, tokens: map[string]string{}, nodeIDs: map[string]string{}, client: http.Client{Jar: jar, Timeout: time.Minute}}
	t.Cleanup(func() {
		for _, name := range []string{"panel", "a", "b", "relay", "command"} {
			w.kill(name)
			// With -race the processes run with it too, but only their logs tell.
			if b, _ := os.ReadFile(filepath.Join(w.dir, name+".log")); bytes.Contains(b, []byte("DATA RACE")) || bytes.Contains(b, []byte("panic:")) {
				t.Errorf("%s:\n%s", name, b)
			}
		}
	})
	code := w.startPanel()
	w.must(201, "POST", "/api/setup", api.SetupRequest{Token: code, Username: "root", Email: "root@example.com", Password: "only for this test"}, nil)
	for i, name := range []string{"a", "b"} {
		var join api.NodeJoin
		first := 22010 + 10*i
		w.must(201, "POST", "/api/nodes", api.CreateNodeRequest{Name: name, PublicHost: "127.0.0.1", PortStart: first, PortEnd: first + 9}, &join)
		w.tokens[name], w.nodeIDs[name] = join.Token, join.Node.ID
		w.startNode(name)
	}
	return w
}

func (w *world) spawn(name string, args ...string) io.Reader {
	w.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "GAPURA_TEST_RUN=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		w.Fatal(err)
	}
	log, err := os.OpenFile(filepath.Join(w.dir, name+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		w.Fatal(err)
	}
	defer log.Close()
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		w.Fatal(err)
	}
	w.procs[name] = cmd
	return out
}

func (w *world) startPanel() (code string) {
	w.Helper()
	out := bufio.NewScanner(w.spawn("panel", "serve", "--no-local-node", "--listen", panelAddr, "--sftp-listen", "", "--data", filepath.Join(w.dir, "panel")))
	setup := regexp.MustCompile(`Setup code: (\S+)`)
	found := make(chan string, 1)
	go func() {
		for out.Scan() {
			if m := setup.FindStringSubmatch(out.Text()); m != nil {
				found <- m[1]
			}
		}
	}()
	w.eventually("the panel answers", func() bool {
		res, err := http.Get("http://" + panelAddr + "/healthz")
		if err == nil {
			res.Body.Close()
		}
		return err == nil
	})
	select {
	case code = <-found:
	case <-time.After(300 * time.Millisecond): // there is an account already
	}
	return code
}

func (w *world) startNode(name string) {
	w.Helper()
	go io.Copy(io.Discard, w.spawn(name, "node", "--panel", "http://"+panelAddr, "--token", w.tokens[name], "--data", filepath.Join(w.dir, name), "--driver", "process"))
	w.online(name, true)
}

func (w *world) online(name string, want bool) {
	w.Helper()
	w.eventually(fmt.Sprintf("node %s online=%v", name, want), func() bool {
		var n api.Node
		w.must(200, "GET", "/api/nodes/"+w.nodeIDs[name], nil, &n)
		return n.Online == want
	})
}

func (w *world) kill(name string) {
	if cmd := w.procs[name]; cmd != nil {
		cmd.Process.Kill()
		cmd.Wait()
		delete(w.procs, name)
	}
}

func (w *world) signal(name string, s os.Signal) { w.procs[name].Process.Signal(s) }

func (w *world) eventually(what string, ok func() bool) {
	w.Helper()
	for deadline := time.Now().Add(50 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	for _, name := range []string{"panel", "a", "b", "relay", "command"} {
		b, _ := os.ReadFile(filepath.Join(w.dir, name+".log"))
		w.Logf("%s:\n%s", name, b[max(0, len(b)-3000):])
	}
	w.Fatalf("timed out waiting: %s", what)
}

func (w *world) do(method, path string, body any) (int, []byte) {
	w.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		r = bytes.NewReader(b)
	default:
		j, _ := json.Marshal(b)
		r = bytes.NewReader(j)
	}
	req, _ := http.NewRequest(method, "http://"+panelAddr+path, r)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	res, err := w.client.Do(req)
	if err != nil {
		w.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		w.Fatal(err)
	}
	return res.StatusCode, b
}

func (w *world) must(status int, method, path string, body, out any) string {
	w.Helper()
	got, b := w.do(method, path, body)
	if got != status {
		w.Fatalf("%s %s = %d %s, want %d", method, path, got, b, status)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			w.Fatal(err)
		}
	}
	return string(b)
}

type game struct {
	*world
	id string
}

func (w *world) create(name, node string) game {
	w.Helper()
	var d api.ServerDetail
	w.must(201, "POST", "/api/servers", api.CreateServerRequest{Name: name, TemplateID: "generic", NodeID: w.nodeIDs[node], Limits: template.Limits{MemoryMB: 128}}, &d)
	g := game{w, d.ID}
	g.state("offline")
	return g
}

func (g game) path() string { return "/api/servers/" + g.id }
func (g game) get() (d api.ServerDetail) {
	g.Helper()
	g.must(200, "GET", g.path(), nil, &d)
	return d
}

func (g game) state(want string) {
	g.Helper()
	g.eventually("state "+want, func() bool { d := g.get(); return d.State == want && d.Busy == "" })
}

func (g game) power(action, state string) {
	g.Helper()
	g.must(202, "POST", g.path()+"/power", api.PowerRequest{Action: action}, nil)
	g.state(state)
}

func (g game) put(name string, content []byte) {
	g.Helper()
	g.must(200, "PUT", g.path()+"/files/content?path="+name, content, nil)
}

func (g game) read(name string) string {
	g.Helper()
	return g.must(200, "GET", g.path()+"/files/content?path="+name, nil, nil)
}

func (g game) backup(location string) (b api.Backup) {
	g.Helper()
	g.must(201, "POST", g.path()+"/backups", api.CreateBackupRequest{Name: "in " + location, Location: location}, &b)
	g.eventually("backup", func() bool {
		var list []api.Backup
		g.must(200, "GET", g.path()+"/backups", nil, &list)
		b = list[slices.IndexFunc(list, func(x api.Backup) bool { return x.ID == b.ID })]
		return b.State != "running"
	})
	if b.State != "ready" || b.SizeBytes == 0 || b.SHA256 == "" {
		g.Fatalf("%+v", b)
	}
	return b
}

func (g game) move(node string) {
	g.Helper()
	g.must(202, "POST", g.path()+"/transfer", api.TransferRequest{NodeID: g.nodeIDs[node]}, nil)
}

// onDisk tells whether a node has anything of the server.
func (g game) onDisk(node string) bool {
	for _, d := range []string{"servers", "volumes", "backups", "run"} {
		if _, err := os.Stat(filepath.Join(g.dir, node, "node", d, g.id)); err == nil {
			return true
		}
	}
	return false
}

// holdCopy starts moving a server from a to b and leaves it in the middle of
// copying, with b frozen. b already is when the copying begins, so only what
// fits into the buffers on the way gets across, however fast the machine is.
func (g game) holdCopy() {
	g.Helper()
	copying := func() bool { t := g.get().Transfer; return t != nil && t.State == "copying" }
	g.move("b")
	g.eventually("b knows about it", func() bool { return g.onDisk("b") })
	for range 100 {
		g.signal("b", syscall.SIGSTOP)
		for range 20 {
			if copying() {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		g.signal("b", syscall.SIGCONT) // the panel still waited for an answer of b
		time.Sleep(10 * time.Millisecond)
	}
	g.Fatalf("not stopped while copying: %+v", g.get().Transfer)
}

// arrives waits for the end of a transfer that should work.
func (g game) arrives(node string) {
	g.Helper()
	var last api.Transfer
	defer func() {
		if g.Failed() {
			g.Logf("the transfer got to %+v", last)
		}
	}()
	for arrived := false; !arrived; { // a busy machine is slow, so only standing still is a failure
		g.eventually("arrives on "+node+" or gets further", func() bool {
			d, before := g.get(), last
			if d.Transfer != nil {
				if last = *d.Transfer; last.State == "failed" {
					g.Fatal(last.Error)
				}
			}
			arrived = d.NodeID == g.nodeIDs[node]
			return arrived || last != before
		})
	}
	g.state("offline")
}

// usable checks that the server works on node a as if nothing had happened.
func (g game) usable() {
	g.Helper()
	if d := g.get(); d.NodeID != g.nodeIDs["a"] || d.Ports[0].Port > 22019 {
		g.Fatalf("%+v", d.Server)
	}
	g.state("offline")
	g.put("after.txt", []byte("still here"))
	if g.read("after.txt") != "still here" {
		g.Error("cannot write files")
	}
	g.power("start", "running")
	g.power("stop", "offline")
}

func TestTransferAndBackupStorage(t *testing.T) {
	w := newWorld(t)
	s3 := s3test.New()
	defer s3.Close()

	small := w.create("Small", "a")
	small.put("start.sh", []byte("trap 'exit 0' INT\necho up on $PWD > out.txt\nwhile :; do sleep 0.1; done\n"))
	small.put("world/level.dat", []byte("level"))
	small.power("start", "running")
	if status, body := w.do("POST", small.path()+"/transfer", api.TransferRequest{NodeID: w.nodeIDs["b"]}); status != 409 || !strings.Contains(string(body), "Stop the server") {
		t.Errorf("moving a running server = %d %s", status, body)
	}
	small.power("stop", "offline")
	for _, bad := range []api.TransferRequest{{NodeID: "nope"}, {NodeID: w.nodeIDs["a"]}, {NodeID: w.nodeIDs["b"], Ports: map[string]int{"x": 1}}} {
		if status, _ := w.do("POST", small.path()+"/transfer", bad); status != 400 {
			t.Errorf("%+v = %d", bad, status)
		}
	}
	onNode := small.backup("node")

	// ---------- backups in the bucket ----------
	if small.get().BackupStorage != "" {
		t.Error("there is a storage already")
	}
	if status, _ := w.do("POST", small.path()+"/backups", api.CreateBackupRequest{Location: "s3"}); status != 409 {
		t.Errorf("backup without storage = %d", status)
	}
	storage := api.SaveBackupStorageRequest{Endpoint: s3.URL, Region: s3test.Region, Bucket: s3test.Bucket, Prefix: "gapura", PathStyle: true,
		AccessKey: s3test.Access, SecretKey: "wrong", Default: true}
	if status, body := w.do("PUT", "/api/backup-storage", storage); status != 400 || !strings.Contains(string(body), "secret key") {
		t.Errorf("wrong secret = %d %s", status, body)
	}
	storage.SecretKey = s3test.Secret
	w.must(204, "POST", "/api/backup-storage/test", storage, nil)
	if body := w.must(200, "PUT", "/api/backup-storage", storage, nil); strings.Contains(body, s3test.Secret) {
		t.Error("the secret is in the answer")
	}
	storage.SecretKey = ""
	w.must(200, "PUT", "/api/backup-storage", storage, nil)
	inBucket := small.backup("")
	key := "gapura/" + small.id + "/" + inBucket.ID + ".tar.zst"
	if small.get().BackupStorage != "s3" || inBucket.Location != "s3" || !slices.Equal(s3.Keys(), []string{key}) || s3.Uploads() != 0 {
		t.Errorf("%+v %v", inBucket, s3.Keys())
	}
	if got := w.must(200, "GET", small.path()+"/backups/"+inBucket.ID+"/download", nil, nil); got != string(s3.Object(key)) || got == "" {
		t.Error("the download differs from the object")
	}
	if status, _ := w.do("DELETE", "/api/backup-storage", nil); status != 409 {
		t.Errorf("removing a storage in use = %d", status)
	}
	small.put("world/level.dat", []byte("changed"))

	// ---------- a transfer that works ----------
	small.move("b")
	small.arrives("b")
	d := small.get()
	if d.Transfer != nil || d.Ports[0].Port < 22020 || d.Ports[0].Port > 22029 || !strings.HasSuffix(d.Address, fmt.Sprint(":", d.Ports[0].Port)) {
		t.Errorf("%+v %+v", d.Server, d.Transfer)
	}
	if small.read("world/level.dat") != "changed" {
		t.Error("the files did not arrive")
	}
	w.eventually("nothing left on a", func() bool { return !small.onDisk("a") })
	small.power("start", "running")
	if out := small.read("out.txt"); !strings.HasPrefix(out, "up on ") {
		t.Errorf("%q", out)
	}
	small.power("stop", "offline")
	for _, b := range []api.Backup{onNode, inBucket} { // both are good on the new node
		small.put("world/level.dat", []byte("newer"))
		w.must(202, "POST", small.path()+"/backups/"+b.ID+"/restore", api.RestoreBackupRequest{Wipe: true}, nil)
		w.eventually("restored from "+b.Location, func() bool { return small.get().Busy == "" && small.read("world/level.dat") == "level" })
	}
	w.must(204, "DELETE", small.path()+"/backups/"+inBucket.ID, nil, nil)
	w.eventually("object deleted", func() bool { return len(s3.Keys()) == 0 })
	small.backup("s3")
	w.must(204, "DELETE", small.path(), nil, nil)
	w.eventually("objects deleted with the server", func() bool { return len(s3.Keys()) == 0 && s3.Uploads() == 0 })
	w.must(204, "DELETE", "/api/backup-storage", nil, nil)

	// ---------- transfers that do not ----------
	big := w.create("Big", "a")
	noise := make([]byte, 24<<20) // two parts of an upload
	rand.Read(noise)
	big.put("noise", noise)
	noise = nil

	// ---------- the bucket and the panel fail during an upload ----------
	t.Log("panel dies during an upload")
	storage.SecretKey = s3test.Secret
	w.must(200, "PUT", "/api/backup-storage", storage, nil)
	gate, parts, hiccups := make(chan struct{}), new(atomic.Int32), new(atomic.Int32)
	hiccups.Store(1)
	s3.SetFail(func(rw http.ResponseWriter, r *http.Request) bool {
		q := r.URL.Query()
		if q.Has("partNumber") && parts.Add(1) == 2 {
			<-gate
		}
		if r.Method == "POST" && q.Has("uploadId") && hiccups.Add(-1) >= 0 { // the panel has to try again
			rw.WriteHeader(http.StatusServiceUnavailable)
			return true
		}
		return false
	})
	var up api.Backup
	w.must(201, "POST", big.path()+"/backups", api.CreateBackupRequest{Name: "interrupted"}, &up)
	w.eventually("uploading", func() bool { return parts.Load() == 2 })
	w.kill("panel")
	close(gate)
	w.eventually("the node is done", func() bool {
		_, err := os.Stat(filepath.Join(w.dir, "a/node/backups", big.id, up.ID+".tar.zst.uploaded"))
		return err == nil
	})
	w.startPanel()
	w.online("a", true)
	w.online("b", true)
	w.eventually("the backup is completed", func() bool {
		var list []api.Backup
		w.must(200, "GET", big.path()+"/backups", nil, &list)
		return len(list) == 1 && list[0].State == "ready"
	})
	key = "gapura/" + big.id + "/" + up.ID + ".tar.zst"
	if n := len(s3.Object(key)); n < 24<<20 || s3.Uploads() != 0 {
		t.Errorf("the object has %d bytes; %d unfinished uploads", n, s3.Uploads())
	}
	w.eventually("the node forgets it", func() bool {
		entries, _ := os.ReadDir(filepath.Join(w.dir, "a/node/backups", big.id))
		return len(entries) == 0
	})
	s3.Object(key)[10<<20] ^= 1
	big.put("only-now", []byte("x"))
	w.must(202, "POST", big.path()+"/backups/"+up.ID+"/restore", api.RestoreBackupRequest{Wipe: true}, nil)
	w.eventually("restore refused", func() bool {
		var page api.Page[api.Activity]
		w.must(200, "GET", big.path()+"/activity", nil, &page)
		return slices.ContainsFunc(page.Items, func(a api.Activity) bool { return a.Event == "backup.restore_failed" })
	})
	big.state("offline")
	if big.read("only-now") != "x" {
		t.Error("a damaged backup changed the files")
	}
	w.must(204, "DELETE", big.path()+"/backups/"+up.ID, nil, nil)
	w.eventually("object deleted", func() bool { return len(s3.Keys()) == 0 })
	w.must(204, "DELETE", "/api/backup-storage", nil, nil)

	t.Log("cancel")
	big.holdCopy()
	for path, body := range map[string]any{"/power": api.PowerRequest{Action: "start"}, "/files/ops": api.FileOp{Op: "mkdir", Path: "/x"}, "/backups": api.CreateBackupRequest{}} {
		if status, b := w.do("POST", big.path()+path, body); status != 409 {
			t.Errorf("%s during a transfer = %d %s", path, status, b)
		}
	}
	if status, _ := w.do("DELETE", big.path(), nil); status != 409 {
		t.Errorf("deleting during a transfer = %d", status)
	}
	time.AfterFunc(time.Second, func() { w.signal("b", syscall.SIGCONT) })
	w.must(204, "DELETE", big.path()+"/transfer", nil, nil)
	if d := big.get(); d.Transfer != nil {
		t.Errorf("%+v", d.Transfer)
	}
	big.usable()
	w.eventually("nothing left on b", func() bool { return !big.onDisk("b") })

	t.Log("target node dies")
	big.holdCopy()
	w.kill("b")
	w.eventually("failed", func() bool { t := big.get().Transfer; return t != nil && t.State == "failed" })
	if msg := big.get().Transfer.Error; !strings.Contains(msg, `"b"`) {
		t.Errorf("reason: %q", msg)
	}
	big.usable()
	w.startNode("b")
	w.eventually("nothing left on b", func() bool { return !big.onDisk("b") })
	w.must(204, "DELETE", big.path()+"/transfer", nil, nil)

	t.Log("panel dies")
	big.holdCopy()
	w.kill("panel")
	w.signal("b", syscall.SIGCONT)
	w.startPanel()
	if tr := big.get().Transfer; tr == nil || tr.State != "failed" || !strings.Contains(tr.Error, "restarted") {
		t.Errorf("%+v", tr)
	}
	w.online("a", true)
	w.online("b", true)
	big.usable()
	w.eventually("nothing left on b", func() bool { return !big.onDisk("b") })

	t.Log("source node dies")
	big.holdCopy()
	w.kill("a")
	w.signal("b", syscall.SIGCONT)
	w.eventually("failed", func() bool { t := big.get().Transfer; return t != nil && t.State == "failed" })
	w.startNode("a")
	big.usable()
	if _, err := os.Stat(filepath.Join(w.dir, "a/node/backups", big.id, "move.tar.zst")); err == nil {
		t.Error("the archive of the move is still there")
	}

	t.Log("and it still works")
	kept := big.backup("node") // after all that, with one that moves along twice
	big.move("b")
	big.arrives("b")
	w.eventually("nothing left on a", func() bool { return !big.onDisk("a") })
	w.eventually("moving back", func() bool {
		status, _ := w.do("POST", big.path()+"/transfer", api.TransferRequest{NodeID: w.nodeIDs["a"], Ports: map[string]int{"game": 22017}})
		return status == 202
	})
	big.arrives("a")
	big.usable()
	if port := big.get().Ports[0].Port; port != 22017 {
		t.Errorf("port %d instead of the one asked for", port)
	}
	if got := w.must(200, "GET", big.path()+"/backups/"+kept.ID+"/download", nil, nil); int64(len(got)) != kept.SizeBytes {
		t.Errorf("the backup has %d bytes after moving, had %d", len(got), kept.SizeBytes)
	}
}
