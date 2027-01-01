package backup

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

// bucket takes parts and serves them joined. The panel's own test talks to a
// real storage; this one breaks on purpose.
type bucket struct {
	*httptest.Server
	mu       sync.Mutex
	parts    [][]byte
	hiccups  atomic.Int32 // this many requests fail first
	cutAfter int          // bytes of a download before the connection breaks
	refuse   atomic.Bool
	requests atomic.Int32
}

func newBucket(t *testing.T) *bucket {
	b := &bucket{parts: make([][]byte, 100)}
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.requests.Add(1)
		if b.refuse.Load() {
			w.WriteHeader(403)
			io.WriteString(w, "<Error><Code>AccessDenied</Code><Message>Request has expired.</Message></Error>")
			return
		}
		if b.hiccups.Add(-1) >= 0 {
			w.WriteHeader(503)
			return
		}
		if r.Method == "PUT" {
			n, _ := strconv.Atoi(r.URL.Query().Get("part"))
			body, err := io.ReadAll(r.Body)
			if err != nil || r.ContentLength != int64(len(body)) {
				return
			}
			b.mu.Lock()
			b.parts[n] = body
			b.mu.Unlock()
			w.Header().Set("ETag", fmt.Sprintf("%q", fmt.Sprint("tag", n)))
			return
		}
		all := b.object()
		if b.cutAfter > 0 {
			w = &cutWriter{ResponseWriter: w, left: b.cutAfter}
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(all))
	}))
	t.Cleanup(b.Close)
	old := retryDelays
	retryDelays = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	t.Cleanup(func() { retryDelays = old })
	return b
}

type cutWriter struct {
	http.ResponseWriter
	left int
}

func (c *cutWriter) Write(p []byte) (int, error) {
	if len(p) > c.left {
		c.ResponseWriter.Write(p[:c.left])
		c.ResponseWriter.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
	c.left -= len(p)
	return c.ResponseWriter.Write(p)
}

func (b *bucket) object() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return bytes.Join(b.parts, nil)
}

func (b *bucket) target(parts int) *nodeapi.UploadTarget {
	t := &nodeapi.UploadTarget{PartSize: 5 << 20, Private: true}
	for i := range parts {
		t.URLs = append(t.URLs, fmt.Sprintf("%s/o?part=%d&X-Amz-Signature=secret", b.URL, i))
	}
	return t
}

func (e *env) upload(id string, t *nodeapi.UploadTarget) nodeapi.BackupResult {
	e.t.Helper()
	body, _ := json.Marshal(nodeapi.BackupRequest{BackupID: id, Upload: t})
	if w := e.do("POST", "s1/backups", string(body)); w.Code != 202 {
		e.t.Fatal(w.Code, w.Body)
	}
	return e.result("backup")
}

func (e *env) restoreURL(b *bucket, sum string, wipe bool) nodeapi.BackupResult {
	e.t.Helper()
	body, _ := json.Marshal(nodeapi.RestoreFromURLRequest{BackupID: "b1", URL: b.URL + "/o", SHA256: sum, Wipe: wipe, Private: true})
	if w := e.do("POST", "s1/restore", string(body)); w.Code != 202 {
		e.t.Fatal(w.Code, w.Body)
	}
	return e.result("restore")
}

func TestUploadAndRestoreFromStorage(t *testing.T) {
	e, b := newEnv(t), newBucket(t)
	e.fill()
	noise := make([]byte, 12<<20)
	rand.Read(noise)
	e.write("noise", string(noise))
	want := e.snapshot()
	b.hiccups.Store(2)
	res := e.upload("b1", b.target(10))
	if !res.OK || len(res.Parts) != 3 || res.Parts[2] != (nodeapi.UploadedPart{Number: 3, ETag: `"tag2"`}) {
		t.Fatalf("%+v", res)
	}
	object := b.object()
	if sum := sha256.Sum256(object); res.SizeBytes != int64(len(object)) || res.SHA256 != hex.EncodeToString(sum[:]) || len(b.parts[0]) != 5<<20 {
		t.Errorf("%+v does not describe the object of %d bytes", res, len(object))
	}
	// Nothing but the result stays here, until the panel has seen it.
	if entries, _ := os.ReadDir(filepath.Join(e.backups, "s1")); len(entries) != 1 {
		t.Error("on the node's disk:", entries)
	}
	if w := e.do("HEAD", "s1/backups/b1", ""); w.Code != 409 {
		t.Error(w.Code)
	}
	if again := e.result("backup"); again.SHA256 != res.SHA256 || len(again.Parts) != 3 {
		t.Errorf("%+v", again)
	}
	if w := e.do("DELETE", "s1/backups/b1", ""); w.Code != 204 {
		t.Error(w.Code, w.Body)
	}
	if w := e.do("HEAD", "s1/backups/b1", ""); w.Code != 404 {
		t.Error(w.Code)
	}

	// Restoring survives broken connections and refuses a damaged object.
	b.cutAfter = 5 << 20
	for _, wipe := range []bool{true, false} {
		e.write("world/level.dat", "changed")
		if res := e.restoreURL(b, res.SHA256, wipe); !res.OK || res.BackupID != "b1" {
			t.Fatalf("%+v", res)
		}
		if e.snapshot() != want {
			t.Error("the restored files differ")
		}
	}
	b.cutAfter = 0
	b.parts[1][100] ^= 1
	if got := e.restoreURL(b, res.SHA256, true); got.OK || !strings.Contains(got.Error, "damaged") || e.snapshot() != want {
		t.Errorf("%+v", got)
	}
}

func TestStorageFailures(t *testing.T) {
	e, b := newEnv(t), newBucket(t)
	noise := make([]byte, 11<<20)
	rand.Read(noise)
	e.write("noise", string(noise))
	want := e.snapshot()
	if res := e.upload("b1", b.target(2)); res.OK || !strings.Contains(res.Error, "grew too much") {
		t.Errorf("too few parts: %+v", res)
	}
	target := b.target(10)
	target.Private = false
	before := b.requests.Load()
	if res := e.upload("b0", target); res.OK || !strings.Contains(res.Error, "private address") || b.requests.Load() != before {
		t.Errorf("a private address nobody asked for: %+v", res)
	}
	b.hiccups.Store(1000)
	if res := e.upload("b2", b.target(10)); res.OK || !strings.Contains(res.Error, "Service Unavailable") {
		t.Errorf("storage down: %+v", res)
	}
	b.hiccups.Store(0)
	b.refuse.Store(true)
	before = b.requests.Load()
	res := e.upload("b3", b.target(10))
	if res.OK || !strings.Contains(res.Error, "expired") || b.requests.Load() != before+1 {
		t.Errorf("refused: %+v after %d requests", res, b.requests.Load()-before)
	}
	if res := e.restoreURL(b, strings.Repeat("0", 64), true); res.OK || !strings.Contains(res.Error, "expired") {
		t.Errorf("%+v", res)
	}
	b.Close()
	for _, res := range []nodeapi.BackupResult{e.upload("b4", b.target(10)), e.restoreURL(b, strings.Repeat("0", 64), false)} {
		if res.OK || !strings.Contains(res.Error, "could not be reached") || strings.Contains(res.Error, "secret") {
			t.Errorf("unreachable: %+v", res)
		}
	}
	if e.snapshot() != want {
		t.Error("files changed")
	}
	if entries, _ := os.ReadDir(filepath.Join(e.backups, "s1")); len(entries) != 0 {
		t.Error("left behind", entries)
	}
}

// movingEnv is an env that may also move.
type movingEnv struct {
	*env
	arrived atomic.Bool
	was     nodeapi.WorldState
}

func (e *movingEnv) MovingVolume(id string) (volume.Volume, error) { return e.env.Volume(id) }
func (e *movingEnv) MovedIn(_ string, was nodeapi.WorldState) error {
	e.was = was
	e.arrived.Store(true)
	return nil
}

func newMovingEnv(t *testing.T) *movingEnv {
	e := &movingEnv{env: newEnv(t)}
	e.svc = New(e.backups, e, func(ev nodeapi.Event) { e.events <- ev })
	mux := http.NewServeMux()
	e.svc.Register(mux)
	e.h = mux
	return e
}

func (e *env) send(method, path string, body io.Reader) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/v1/servers/"+path, body)
	r.Header.Set("Content-Type", archiveType)
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func TestMove(t *testing.T) {
	from, to := newMovingEnv(t), newMovingEnv(t)
	from.fill()
	want := from.snapshot()
	from.env.backup("b1")
	res := from.env.backup(nodeapi.MoveID)
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	read := func(id string) []byte {
		w := from.do("GET", "s1/backups/"+id, "")
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	archive, old := read(nodeapi.MoveID), read("b1")
	sum := sha256.Sum256(old)
	if w := to.send("PUT", "s1/backups/b1?sha256="+hex.EncodeToString(sum[:]), bytes.NewReader(old)); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	if w := to.send("PUT", "s1/backups/b2?sha256="+hex.EncodeToString(sum[:]), bytes.NewReader(old[1:])); w.Code != 400 {
		t.Error("a damaged backup was accepted:", w.Code)
	}
	if w := to.do("GET", "s1/backups/b1", ""); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), old) {
		t.Error("the backup did not arrive:", w.Code)
	}

	to.write("keep", "x")
	before := to.snapshot()
	broken := io.MultiReader(bytes.NewReader(archive[:len(archive)/2]), failing{})
	for name, body := range map[string]io.Reader{"cut off": broken, "short": bytes.NewReader(archive[:len(archive)-1])} {
		if w := to.send("POST", "s1/restore?sha256="+res.SHA256, body); w.Code < 400 || to.arrived.Load() || to.snapshot() != before {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if w := to.send("POST", "s1/restore?sha256="+res.SHA256+"&world=%7B%22import%22:%22i%22,%22started%22:true%7D", bytes.NewReader(archive)); w.Code != 204 || !to.arrived.Load() {
		t.Fatal(w.Code, w.Body)
	}
	if to.was != (nodeapi.WorldState{Import: "i", Started: true}) {
		t.Errorf("what the other node knew became %+v", to.was)
	}
	if got := to.snapshot(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}

	from.svc.EndMove("s1")
	if w := from.do("GET", "s1/backups/"+nodeapi.MoveID, ""); w.Code != 404 {
		t.Error("the archive is still there:", w.Code)
	}
	if w := from.do("GET", "s1/backups/b1", ""); w.Code != 200 {
		t.Error("a backup went with the archive:", w.Code)
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
