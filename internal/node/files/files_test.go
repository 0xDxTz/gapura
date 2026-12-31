package files

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/platform/platformtest"
)

type server struct {
	t *testing.T
	volume.Volume
	url    string
	client *http.Client
}

type volumes struct{ s *server }

func (v volumes) Volume(id string) (volume.Volume, error) {
	if id != "s1" {
		return volume.Volume{}, volume.ErrNotFound
	}
	return v.s.Volume, nil
}
func (v volumes) Lock(string, string) (func(), error) { return nil, errors.New("not used here") }

func newServer(t *testing.T) *server {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "volume")
	must(t, os.Mkdir(dir, 0o755))
	s := &server{t: t, Volume: volume.Volume{Dir: dir}, client: &http.Client{Timeout: 20 * time.Second}}
	mux := http.NewServeMux()
	Register(mux, volumes{s})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	s.url = ts.URL + "/v1/servers/s1/files"
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (s *server) path(name string) string { return filepath.Join(s.Dir, name) }

func (s *server) write(name, content string) {
	s.t.Helper()
	must(s.t, os.MkdirAll(filepath.Dir(s.path(name)), 0o755))
	must(s.t, os.WriteFile(s.path(name), []byte(content), 0o644))
}

func (s *server) read(name string) string {
	s.t.Helper()
	b, err := os.ReadFile(s.path(name))
	must(s.t, err)
	return string(b)
}

func (s *server) do(method, p string, body io.Reader, header ...string) (int, http.Header, []byte) {
	s.t.Helper()
	req, err := http.NewRequest(method, s.url+p, body)
	must(s.t, err)
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := s.client.Do(req)
	must(s.t, err)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, b
}

func (s *server) op(want string, op api.FileOp) api.Error {
	s.t.Helper()
	b, _ := json.Marshal(op)
	status, _, body := s.do("POST", "/ops", bytes.NewReader(b))
	var e api.Error
	if status != http.StatusNoContent {
		must(s.t, json.Unmarshal(body, &e))
	}
	if e.Code != want {
		s.t.Fatalf("%+v: got %d %+v, want code %q", op, status, e, want)
	}
	s.noTemp()
	return e
}

func (s *server) noTemp() {
	s.t.Helper()
	filepath.WalkDir(s.Dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && volume.IsTemp(d.Name()) {
			s.t.Errorf("left behind: %s", p)
		}
		return nil
	})
}

func content(p string) string { return "/content?path=" + url.QueryEscape(p) }

func TestList(t *testing.T) {
	s := newServer(t)
	s.write("b.txt", "hi")
	s.write("A.jar", "PK")
	s.write("noext", "plain text")
	s.write("noext2", "bin\x00ary")
	s.write("zdir/x", "")
	s.write(platformtest.Odd, "x")
	must(t, os.Symlink("b.txt", s.path("link")))
	must(t, os.Symlink("/etc/passwd", s.path("out")))
	must(t, platformtest.Mkfifo(s.path("pipe"), 0o644))
	must(t, os.WriteFile(s.path("big.txt"), make([]byte, maxEditable+1), 0o644))

	status, _, body := s.do("GET", "?path=/", nil)
	var l api.FileList
	must(t, json.Unmarshal(body, &l))
	if status != 200 || l.Path != "/" {
		t.Fatal(status, l.Path)
	}
	var got []string
	for _, e := range l.Entries {
		got = append(got, fmt.Sprint(e.Path, " ", e.Type, " ", e.Editable))
	}
	want := []string{"/zdir dir false", "/A.jar file false", "/b.txt file true", "/big.txt file false",
		"/link symlink true", "/noext file true", "/noext2 file false", "/odd\uFFFD file true", "/out symlink false"}
	if platformtest.Fifos {
		want = append(want, "/pipe file false")
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if l.Entries[2].Mode != fmt.Sprintf("0%o", platformtest.Mode(0o644)) || l.Entries[2].Size != 2 {
		t.Errorf("%+v", l.Entries[2])
	}

	for p, want := range map[string]int{"/nope": 404, "/b.txt": 400, "/pipe": 400, "/out": 400, "/../..": 200} {
		if p == "/pipe" && !platformtest.Fifos {
			continue
		}
		if status, _, body := s.do("GET", "?path="+url.QueryEscape(p), nil); status != want {
			t.Errorf("list %s = %d %s", p, status, body)
		}
	}
	s.op("", api.FileOp{Op: "delete", Paths: []string{"/odd\uFFFD"}})
	if _, err := os.Lstat(s.path(platformtest.Odd)); err == nil {
		t.Error("a name that is not UTF-8 cannot be deleted")
	}
}

func TestListIsBounded(t *testing.T) {
	s := newServer(t)
	for i := range maxEntries + 5 {
		s.write(strconv.Itoa(i), "")
	}
	_, _, body := s.do("GET", "", nil)
	var l api.FileList
	must(t, json.Unmarshal(body, &l))
	if len(l.Entries) != maxEntries || !l.Truncated {
		t.Error(len(l.Entries), l.Truncated)
	}
}

func TestUploadAndDownload(t *testing.T) {
	s := newServer(t)
	status, _, body := s.do("PUT", content("/new/dir/a.sh"), strings.NewReader("#!/bin/sh\n"))
	var e api.FileEntry
	must(t, json.Unmarshal(body, &e))
	if status != 200 || e.Path != "/new/dir/a.sh" || e.Size != 10 || !e.Editable || e.Mode != fmt.Sprintf("0%o", platformtest.Mode(0o644)) {
		t.Fatalf("%d %s", status, body)
	}
	must(t, os.Chmod(s.path("new/dir/a.sh"), 0o750))
	seen := strconv.FormatInt(e.Modified.UnixMilli(), 10)
	status, _, body = s.do("PUT", content("/new/dir/a.sh"), strings.NewReader("two"), "If-Unmodified-Since-Ms", seen)
	if status != 200 || s.read("new/dir/a.sh") != "two" {
		t.Fatalf("%d %s", status, body)
	}
	if info, _ := os.Stat(s.path("new/dir/a.sh")); info.Mode() != platformtest.Mode(0o750) {
		t.Errorf("mode = %v", info.Mode())
	}
	must(t, os.Chtimes(s.path("new/dir/a.sh"), time.Now(), time.Now().Add(time.Hour)))
	if status, _, _ := s.do("PUT", content("/new/dir/a.sh"), strings.NewReader("three"), "If-Unmodified-Since-Ms", seen); status != 409 {
		t.Errorf("conflict = %d", status)
	}
	if status, _, _ := s.do("PUT", content("/gone"), strings.NewReader("x"), "If-Unmodified-Since-Ms", seen); status != 409 {
		t.Errorf("deleted meanwhile = %d", status)
	}
	if s.read("new/dir/a.sh") != "two" {
		t.Error("a refused upload changed the file")
	}

	// Through a link the target changes, not the link.
	must(t, os.Symlink("new/dir/a.sh", s.path("link")))
	s.do("PUT", content("/link"), strings.NewReader("linked"))
	if s.read("new/dir/a.sh") != "linked" {
		t.Error("link was replaced")
	}

	status, h, body := s.do("GET", content("/new/dir/a.sh"), nil, "Range", "bytes=1-3")
	if status != 206 || string(body) != "ink" || h.Get("Content-Type") != "application/octet-stream" {
		t.Errorf("range: %d %q %v", status, body, h)
	}
	_, h, _ = s.do("GET", content("/new/dir/a.sh")+"&download=1", nil)
	if h.Get("Content-Disposition") != "attachment; filename=a.sh" {
		t.Error(h.Get("Content-Disposition"))
	}
	s.noTemp()
}

func TestAttacksOnContent(t *testing.T) {
	s := newServer(t)
	secret := filepath.Join(filepath.Dir(s.Dir), "secret")
	must(t, os.WriteFile(secret, []byte("SECRET"), 0o644))
	must(t, os.Symlink(secret, s.path("abs")))
	must(t, os.Symlink("../secret", s.path("rel")))
	must(t, os.Symlink("..", s.path("up")))
	must(t, os.Symlink("/dev/zero", s.path("zero")))
	must(t, platformtest.Mkfifo(s.path("fifo"), 0o644))
	for _, p := range []string{"/abs", "/rel", "/up/secret", "/zero", "/fifo", "/up"} {
		if p == "/fifo" && !platformtest.Fifos {
			continue
		}
		if status, _, body := s.do("GET", content(p), nil); status != 400 || bytes.Contains(body, []byte("SECRET")) {
			t.Errorf("GET %s = %d %s", p, status, body)
		}
		if status, _, _ := s.do("PUT", content(p), strings.NewReader("pwned")); status < 400 {
			t.Errorf("PUT %s = %d", p, status)
		}
	}
	if b, _ := os.ReadFile(secret); string(b) != "SECRET" {
		t.Errorf("secret is now %q", b)
	}
	if status, _, body := s.do("GET", "/../../s2/files", nil); status != 404 {
		t.Errorf("%d %s", status, body)
	}
	for _, id := range []string{"s2", "..%2f"} {
		s.url = strings.Replace(s.url, "s1", id, 1)
		if status, _, _ := s.do("GET", "", nil); status != 404 {
			t.Errorf("server %s = %d", id, status)
		}
	}
}

func TestUploadLimit(t *testing.T) {
	s := newServer(t)
	s.LimitBytes = 1 << 20
	s.write("old", strings.Repeat("x", 600<<10))
	big := bytes.Repeat([]byte("y"), 700<<10)
	for name, body := range map[string]io.Reader{"known": bytes.NewReader(big), "chunked": io.MultiReader(bytes.NewReader(big))} {
		status, _, msg := s.do("PUT", content("/f"), body)
		if status != 403 || !bytes.Contains(msg, []byte("disk limit")) {
			t.Errorf("%s: %d %s", name, status, msg)
		}
	}
	s.noTemp()
	if _, err := os.Stat(s.path("f")); err == nil {
		t.Error("file exists")
	}
	if e := s.op("quota_exceeded", api.FileOp{Op: "copy", Path: "/old", To: "/old2"}); e.Message == "" {
		t.Error("no message")
	}
	s.op("", api.FileOp{Op: "delete", Path: "/old"})
	if status, _, msg := s.do("PUT", content("/f"), bytes.NewReader(big)); status != 200 {
		t.Errorf("after making room: %d %s", status, msg)
	}
}

func TestFolderDownload(t *testing.T) {
	s := newServer(t)
	s.write("world/a", "1")
	s.write("world/sub/b", "2")
	must(t, os.Link(s.path("world/a"), s.path("world/c")))
	must(t, platformtest.Mkfifo(s.path("world/fifo"), 0o644))
	must(t, os.Symlink("/etc", s.path("world/etc")))
	must(t, os.Symlink("world", s.path("link")))
	for p, prefix := range map[string]string{"/world": "world/", "/": "world/", "/link": ""} {
		status, h, body := s.do("GET", content(p)+"&download=1", nil)
		if status != 200 || !strings.Contains(h.Get("Content-Disposition"), ".tar.gz") {
			t.Fatalf("%s: %d %v", p, status, h)
		}
		zr, err := gzip.NewReader(bytes.NewReader(body))
		must(t, err)
		tr := tar.NewReader(zr)
		got := map[string]byte{}
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			must(t, err)
			got[hdr.Name] = hdr.Typeflag
		}
		for name, typ := range map[string]byte{"sub/": tar.TypeDir, "sub/b": tar.TypeReg, "etc": tar.TypeSymlink} {
			if got[prefix+name] != typ {
				t.Errorf("%s: %q = %c in %v", p, prefix+name, got[prefix+name], got)
			}
		}
		if _, ok := got[prefix+"fifo"]; ok {
			t.Error("fifo was archived")
		}
	}
}

func TestSimpleOps(t *testing.T) {
	s := newServer(t)
	s.write("a/f", "1")
	s.op("", api.FileOp{Op: "mkdir", Path: "/x/y"})
	s.op("conflict", api.FileOp{Op: "mkdir", Path: "/x/y"})
	s.op("", api.FileOp{Op: "rename", Path: "/a/f", To: "/x/z/g"})
	s.write("a/f", "2")
	s.op("conflict", api.FileOp{Op: "rename", Path: "/a/f", To: "/x/z/g"})
	s.op("not_found", api.FileOp{Op: "rename", Path: "/nope", To: "/n"})
	s.op("invalid", api.FileOp{Op: "rename", Path: "/x", To: "/x/y/x"})
	s.op("invalid", api.FileOp{Op: "copy", Path: "/x", To: "/x/y/x"})
	s.op("invalid", api.FileOp{Op: "rename", Path: "/", To: "/q"})
	s.op("invalid", api.FileOp{Op: "delete", Paths: []string{"/a/f", "/"}})
	s.op("not_found", api.FileOp{Op: "delete", Paths: []string{"/a/f", "/nope"}})
	s.op("invalid", api.FileOp{Op: "delete"})
	s.op("invalid", api.FileOp{Op: "explode", Path: "/a"})
	s.op("invalid", api.FileOp{Op: "chmod", Path: "/a/f", Mode: "4755"})
	s.op("invalid", api.FileOp{Op: "chmod", Path: "/a/f", Mode: "rwx"})
	s.op("", api.FileOp{Op: "chmod", Path: "/a/f", Mode: "0700"})
	if info, _ := os.Stat(s.path("a/f")); info.Mode() != platformtest.Mode(0o700) {
		t.Error(info.Mode())
	}
	s.op("", api.FileOp{Op: "delete", Paths: []string{"/a", "/x/y"}})
	if _, err := os.Stat(s.path("a")); err == nil || s.read("x/z/g") != "1" {
		t.Error("delete or rename went wrong")
	}
}

func TestCopy(t *testing.T) {
	s := newServer(t)
	s.write("a/run.sh", "echo")
	must(t, os.Chmod(s.path("a/run.sh"), 0o755))
	s.write("a/ro/f", strings.Repeat("0123456789", 100_000))
	must(t, os.Chmod(s.path("a/ro"), 0o555))
	t.Cleanup(func() {
		for _, p := range []string{"a/ro", "b/ro", "a/copy/ro"} {
			os.Chmod(s.path(p), 0o755)
		}
	})
	must(t, os.Symlink("run.sh", s.path("a/link")))
	must(t, platformtest.Mkfifo(s.path("a/fifo"), 0o644))
	s.op("", api.FileOp{Op: "copy", Path: "/a", To: "/b"})
	if s.read("b/ro/f") != s.read("a/ro/f") || s.read("b/link") != "echo" {
		t.Error("content differs")
	}
	if info, _ := os.Stat(s.path("b/run.sh")); info.Mode() != platformtest.Mode(0o755) {
		t.Error(info.Mode())
	}
	if info, _ := os.Stat(s.path("b/ro")); info.Mode() != platformtest.Mode(os.ModeDir|0o555) {
		t.Error(info.Mode())
	}
	s.op("conflict", api.FileOp{Op: "copy", Path: "/a", To: "/b"})
	if platformtest.Fifos {
		s.op("invalid", api.FileOp{Op: "copy", Path: "/a/fifo", To: "/c"})
	}
	// Into itself through a link: must end.
	must(t, os.Symlink("a", s.path("alias")))
	s.op("", api.FileOp{Op: "copy", Path: "/a", To: "/alias/copy"})
	if s.read("a/copy/run.sh") != "echo" {
		t.Error("copy through a link")
	}
	if _, err := os.Lstat(s.path("a/copy/copy")); err == nil {
		t.Error("copied itself")
	}
}

func TestCompressAndExtract(t *testing.T) {
	s := newServer(t)
	s.write("p/mods/run.sh", "echo")
	s.write("p/mods/"+platformtest.Odd, "odd")
	must(t, os.Chmod(s.path("p/mods/run.sh"), 0o755))
	s.write("p/conf/a.yml", "a: 1")
	must(t, os.Symlink("run.sh", s.path("p/mods/link")))
	for _, ext := range []string{".zip", ".tar.gz", ".tgz"} {
		s.op("", api.FileOp{Op: "compress", Paths: []string{"/p/mods", "/p/conf/a.yml"}, To: "/out/x" + ext})
		s.op("conflict", api.FileOp{Op: "compress", Paths: []string{"/p/mods"}, To: "/out/x" + ext})
		s.op("", api.FileOp{Op: "extract", Path: "/out/x" + ext, To: "/res" + ext})
		if s.read("res"+ext+"/mods/link") != "echo" || s.read("res"+ext+"/conf/a.yml") != "a: 1" || s.read("res"+ext+"/mods/"+platformtest.Odd) != "odd" {
			t.Error(ext, "content differs")
		}
		if info, _ := os.Stat(s.path("res" + ext + "/mods/run.sh")); info.Mode() != platformtest.Mode(0o755) {
			t.Error(ext, info.Mode())
		}
	}
	s.op("invalid", api.FileOp{Op: "compress", Path: "/p", To: "/x.rar"})
	s.op("not_found", api.FileOp{Op: "compress", Path: "/nope", To: "/x.zip"})
	// The whole server, into itself.
	s.op("", api.FileOp{Op: "compress", Path: "/", To: "/all.zip"})
	if out, err := exec.Command("unzip", "-tq", s.path("all.zip")).CombinedOutput(); err != nil && !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("unzip: %s", out)
	}
}

type file struct {
	name, body string
	typ        byte
	mode       int64
}

func makeTar(files ...file) []byte {
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, f := range files {
		h := &tar.Header{Name: f.name, Typeflag: f.typ, Mode: f.mode, Size: int64(len(f.body))}
		if f.typ == tar.TypeSymlink || f.typ == tar.TypeLink {
			h.Linkname, h.Size = f.body, 0
		}
		if err := tw.WriteHeader(h); err != nil {
			panic(err)
		}
		if h.Size > 0 {
			io.WriteString(tw, f.body)
		}
	}
	tw.Close()
	return b.Bytes()
}

func makeZip(files ...file) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate}
		h.SetMode(os.FileMode(f.mode))
		if f.typ == tar.TypeSymlink {
			h.SetMode(os.ModeSymlink | 0o777)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			panic(err)
		}
		io.WriteString(w, f.body)
	}
	zw.Close()
	return b.Bytes()
}

func TestExtractFormats(t *testing.T) {
	s := newServer(t)
	plain := makeTar(file{"dir/a", "hello", tar.TypeReg, 0o755}, file{"dir/hard", "dir/a", tar.TypeLink, 0},
		file{"dir/a2", "old", tar.TypeReg, 0o644}, file{"dir/a2", "new", tar.TypeReg, 0o644})
	var z bytes.Buffer
	zw, _ := zstd.NewWriter(&z)
	zw.Write(plain)
	zw.Close()
	s.write("a.tar", string(plain))
	s.write("a.tar.zst", z.String())
	s.write("a.zip", string(makeZip(file{`dir\a`, "hello", tar.TypeReg, 0o755}, file{"dir/hard", "hello", 0, 0}, file{"dir/a2", "new", 0, 0})))
	for _, name := range []string{"a.tar", "a.tar.zst", "a.zip"} {
		s.op("", api.FileOp{Op: "extract", Path: "/" + name, To: "/" + name + ".d"})
		d := name + ".d/dir/"
		if s.read(d+"a") != "hello" || s.read(d+"hard") != "hello" || s.read(d+"a2") != "new" {
			t.Error(name, "content differs")
		}
	}
	s.write("junk", strings.Repeat("junk", 500))
	s.write("cut.zip", string(makeZip(file{"a", "b", 0, 0})[:40]))
	s.write("cut.tar", string(plain[:514]))
	for _, name := range []string{"junk", "cut.zip", "cut.tar"} {
		s.op("invalid", api.FileOp{Op: "extract", Path: "/" + name, To: "/no"})
	}
	if entries, _ := os.ReadDir(s.path("no")); len(entries) != 0 {
		t.Error("a damaged archive left", entries)
	}
}

func TestExtractMerges(t *testing.T) {
	s := newServer(t)
	s.write("real/world/keep", "keep")
	s.write("real/world/level", "old")
	must(t, os.Symlink("real/world", s.path("world")))
	s.write("a.zip", string(makeZip(file{"world/level", "new", 0, 0o644}, file{"world/r/n", "n", 0, 0o644}, file{"zfile", "x", 0, 0})))
	s.op("", api.FileOp{Op: "extract", Path: "/a.zip"})
	if s.read("real/world/level") != "new" || s.read("real/world/keep") != "keep" || s.read("real/world/r/n") != "n" {
		t.Error("merge went wrong")
	}
	// A conflict takes everything back.
	s.write("real/world/level", "mine")
	must(t, os.Remove(s.path("zfile")))
	must(t, os.Mkdir(s.path("zfile"), 0o755))
	s.op("conflict", api.FileOp{Op: "extract", Path: "/a.zip"})
	if s.read("real/world/level") != "mine" {
		t.Error("a failed extraction changed files")
	}
}

func TestExtractAttacks(t *testing.T) {
	outside := t.TempDir()
	for name, files := range map[string][]file{
		"slip":        {{"../../evil", "x", tar.TypeReg, 0o644}},
		"deep slip":   {{"a/../../evil", "x", tar.TypeReg, 0o644}},
		"abs link":    {{"l", outside, tar.TypeSymlink, 0}, {"l/evil", "x", tar.TypeReg, 0o644}},
		"abs link 2":  {{"l", outside, tar.TypeSymlink, 0}},
		"rel link":    {{"a/l", "../../..", tar.TypeSymlink, 0}},
		"link chain":  {{"d/x", "", tar.TypeReg, 0}, {"s", ".", tar.TypeSymlink, 0}, {"l", "s/s/../..", tar.TypeSymlink, 0}},
		"slash links": {{"b", "/etc", tar.TypeSymlink, 0}, {"a", "b/", tar.TypeSymlink, 0}},
	} {
		if name == "link chain" && runtime.GOOS == "windows" {
			continue // ".." goes back in the path there, not through the link, so this one stays inside
		}
		for kind, data := range map[string][]byte{"tar": makeTar(files...), "zip": makeZip(files...)} {
			s := newServer(t)
			s.write("evil.arc", string(data))
			t.Log(kind, name)
			s.op("invalid", api.FileOp{Op: "extract", Path: "/evil.arc"})
			if entries, _ := os.ReadDir(s.Dir); len(entries) != 1 {
				t.Errorf("%s %s: left %v", kind, name, entries)
			}
			if entries, _ := os.ReadDir(filepath.Dir(s.Dir)); len(entries) != 1 {
				t.Errorf("%s %s: escaped: %v", kind, name, entries)
			}
		}
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Error("escaped:", entries)
	}

	s := newServer(t)
	s.write("ok.tar", string(makeTar(
		file{"/abs/suid", "x", tar.TypeReg, 0o6755}, file{"dev", "", tar.TypeChar, 0o666}, file{"pipe", "", tar.TypeFifo, 0o666},
		file{"inner", "abs/suid", tar.TypeSymlink, 0})))
	s.op("", api.FileOp{Op: "extract", Path: "/ok.tar"})
	if info, err := os.Stat(s.path("abs/suid")); err != nil || info.Mode() != platformtest.Mode(0o755) {
		t.Errorf("%v %v", info, err)
	}
	for _, name := range []string{"dev", "pipe"} {
		if _, err := os.Lstat(s.path(name)); err == nil {
			t.Error(name, "was created")
		}
	}
}

// Links are made last, so their names wait in memory: here 100 MB from an
// archive of a few hundred kB.
func TestExtractRemembersOnlySoMuch(t *testing.T) {
	s := newServer(t)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	target := strings.Repeat("x", 4000)
	for i := range 25_000 {
		must(t, tw.WriteHeader(&tar.Header{Name: strconv.Itoa(i), Linkname: target, Typeflag: tar.TypeSymlink}))
	}
	must(t, tw.Close())
	must(t, gz.Close())
	s.write("links.tar.gz", buf.String())
	if e := s.op("invalid", api.FileOp{Op: "extract", Path: "/links.tar.gz"}); !strings.Contains(e.Message, "too many links") {
		t.Error(e.Message)
	}
	s.noTemp()
}

func TestExtractBomb(t *testing.T) {
	s := newServer(t)
	s.LimitBytes = 4 << 20
	s.write("bomb.zip", string(makeZip(file{"zeros", string(make([]byte, 64<<20)), 0, 0o644})))
	s.op("quota_exceeded", api.FileOp{Op: "extract", Path: "/bomb.zip"})
	deep := makeTar(file{strings.Repeat("d/", 1000) + "f", "", tar.TypeReg, 0o644})
	s.write("deep.tar", string(deep))
	s.op("invalid", api.FileOp{Op: "extract", Path: "/deep.tar"})
}

// Nothing in an archive, however broken, may end up outside the volume.
func FuzzExtract(f *testing.F) {
	f.Add(makeTar(file{"a/../../evil", "x", tar.TypeReg, 0o644}))
	f.Add(makeTar(file{"l", "..", tar.TypeSymlink, 0}, file{"l/evil", "x", tar.TypeReg, 0o644}, file{"h", "l/../x", tar.TypeLink, 0}))
	f.Add(makeZip(file{"a", "x", 0, 0o644}, file{"l", "../..", tar.TypeSymlink, 0}, file{`..\evil`, "x", 0, 0}))
	base := f.TempDir()
	f.Fuzz(func(t *testing.T, data []byte) {
		dir := filepath.Join(base, "volume")
		must(t, os.MkdirAll(dir, 0o755))
		defer os.RemoveAll(dir)
		must(t, os.WriteFile(filepath.Join(dir, "in"), data, 0o644))
		v, err := volume.Open(volume.Volume{Dir: dir, LimitBytes: 32 << 20})
		must(t, err)
		defer v.Close()
		err = extract(t.Context(), v, "in", "out")
		if entries, _ := os.ReadDir(base); len(entries) != 1 {
			t.Fatalf("escaped: %v", entries)
		}
		filepath.WalkDir(dir, func(p string, d os.DirEntry, werr error) error {
			if werr != nil {
				return nil
			}
			if info, err := d.Info(); err == nil && info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeDevice|os.ModeNamedPipe) != 0 {
				t.Errorf("%s has mode %v", p, info.Mode())
			}
			if d.Type() == os.ModeSymlink {
				rel, _ := filepath.Rel(dir, p)
				if _, serr := v.Root.Stat(rel); volume.Escapes(serr) {
					t.Errorf("%s leads outside", p)
				}
			}
			return nil
		})
		if err != nil {
			if entries, _ := os.ReadDir(filepath.Join(dir, "out")); len(entries) != 0 {
				t.Errorf("failed with %v but left %v", err, entries)
			}
		}
	})
}

// Everything the node creates must belong to the server's user. Only root may
// give files away, but anyone may give them to another of their own groups.
func TestOwnership(t *testing.T) {
	groups, _ := os.Getgroups() // Windows has none
	groups = slices.DeleteFunc(groups, func(g int) bool { return g == os.Getgid() })
	if len(groups) == 0 {
		t.Skip("needs a second group")
	}
	s := newServer(t)
	s.Chown, s.UID, s.GID = true, os.Getuid(), groups[0]
	must(t, os.Chown(s.Dir, s.UID, s.GID))
	s.do("PUT", content("/new/dir/f"), strings.NewReader("x"))
	s.op("", api.FileOp{Op: "mkdir", Path: "/m/n"})
	must(t, os.Symlink("f", s.path("new/dir/l")))
	must(t, os.Lchown(s.path("new/dir/l"), s.UID, s.GID))
	s.op("", api.FileOp{Op: "copy", Path: "/new", To: "/copy/new"})
	s.op("", api.FileOp{Op: "compress", Path: "/new", To: "/a/b.tar.gz"})
	s.op("", api.FileOp{Op: "extract", Path: "/a/b.tar.gz", To: "/out"})
	n := 0
	must(t, filepath.WalkDir(s.Dir, func(p string, d os.DirEntry, err error) error {
		must(t, err)
		info, err := d.Info()
		must(t, err)
		if uid, gid := platformtest.Owner(info); uid != s.UID || gid != s.GID {
			t.Errorf("%s belongs to %d:%d", p, uid, gid)
		}
		n++
		return nil
	}))
	if n != 19 {
		t.Errorf("%d entries", n)
	}
}

// The game swaps the destination folder for a link that leads outside while
// the node writes into it.
func TestWritesDuringSymlinkSwap(t *testing.T) {
	s := newServer(t)
	outside := t.TempDir()
	s.write("src/a", "a")
	s.write("src/d/b", "b")
	s.write("a.zip", string(makeZip(file{"x/y", "y", 0, 0o644}, file{"z", "z", 0, 0o644})))
	s.write("dst/keep", "")
	must(t, os.Symlink(outside, s.path("evil")))
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			os.Rename(s.path("dst"), s.path("away"))
			os.Rename(s.path("evil"), s.path("dst"))
			os.Rename(s.path("dst"), s.path("evil"))
			os.Rename(s.path("away"), s.path("dst"))
		}
	}()
	worked := 0
	for i := range 300 {
		if status, _, _ := s.do("PUT", content("/dst/up"), strings.NewReader("up")); status == 200 {
			worked++
		}
		for _, op := range []api.FileOp{
			{Op: "copy", Path: "/src", To: fmt.Sprintf("/dst/copy%d", i)}, {Op: "extract", Path: "/a.zip", To: "/dst"},
			{Op: "mkdir", Path: fmt.Sprintf("/dst/m%d/n", i)}, {Op: "compress", Path: "/src", To: fmt.Sprintf("/dst/c%d.zip", i)},
			{Op: "rename", Path: fmt.Sprintf("/dst/m%d", i), To: fmt.Sprintf("/dst/r%d", i)}, {Op: "delete", Path: fmt.Sprintf("/dst/r%d", i)},
		} {
			b, _ := json.Marshal(op)
			if status, _, body := s.do("POST", "/ops", bytes.NewReader(b)); status == 500 {
				t.Errorf("%+v: %s", op, body)
			}
		}
	}
	close(stop)
	<-done
	if worked == 0 {
		t.Error("no upload ever succeeded, so this tested nothing")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Error("written outside:", entries)
	}
}

// Copying, packing and downloading a folder work while the game deletes and
// recreates parts of it.
func TestReadsWhileFoldersVanish(t *testing.T) {
	s := newServer(t)
	region := strings.Repeat("region", 2000)
	for i := range 60 {
		s.write(fmt.Sprintf("world/%d/a/region", i), region)
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			d := s.path(fmt.Sprintf("world/%d", i%60))
			os.RemoveAll(d)
			os.MkdirAll(d+"/a", 0o755)
			os.WriteFile(d+"/a/region", []byte(region), 0o644)
		}
	}()
	for i := range 10 {
		s.op("", api.FileOp{Op: "copy", Path: "/world", To: fmt.Sprintf("/copy%d", i)})
		s.op("", api.FileOp{Op: "compress", Path: "/world", To: fmt.Sprintf("/%d.zip", i)})
		s.op("", api.FileOp{Op: "compress", Path: "/world", To: fmt.Sprintf("/%d.tar.gz", i)})
		s.op("", api.FileOp{Op: "extract", Path: fmt.Sprintf("/%d.tar.gz", i), To: fmt.Sprintf("/out%d", i)})
		status, _, body := s.do("GET", content("/world")+"&download=1", nil)
		zr, err := gzip.NewReader(bytes.NewReader(body))
		must(t, err)
		if _, err := io.Copy(io.Discard, zr); status != 200 || err != nil {
			t.Errorf("download: %d, %v", status, err)
		}
		if _, err := volume.Usage(t.Context(), s.Dir); err != nil {
			t.Error("usage:", err)
		}
	}
	close(stop)
	<-done
}
