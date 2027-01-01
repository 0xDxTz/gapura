package files

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

type tarEntry struct {
	name, content, link string
}

func tgz(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.content)), Typeflag: tar.TypeReg}
		if e.link != "" {
			h.Typeflag, h.Linkname = tar.TypeSymlink, e.link
		}
		must(t, tw.WriteHeader(h))
		_, err := tw.Write([]byte(e.content))
		must(t, err)
	}
	must(t, tw.Close())
	must(t, zw.Close())
	return b.Bytes()
}

func (s *server) leftovers() []string {
	entries, err := os.ReadDir(s.Dir)
	must(s.t, err)
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".gapura-tmp-") {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestUnpack(t *testing.T) {
	s := newServer(t)
	s.write("server.jar", "installed here")
	s.write("plugins/kept.jar", "kept")
	body := tgz(t, tarEntry{name: "server.jar", content: "from there"}, tarEntry{name: "plugins/new.jar", content: "new"},
		tarEntry{name: "world/level.dat", content: "level"}, tarEntry{name: "maps/current", link: "/home/container/world"},
		tarEntry{name: "passwd", link: "/etc/passwd"}, tarEntry{name: "up", link: "../../x"})
	status, _, out := s.do("POST", "/unpack", bytes.NewReader(body))
	var res nodeapi.UnpackResult
	must(t, json.Unmarshal(out, &res))
	slices.Sort(res.DroppedLinks)
	if status != 200 || !slices.Equal(res.DroppedLinks, []string{"/passwd", "/up"}) {
		t.Fatalf("%d %s", status, out)
	}
	for name, want := range map[string]string{"server.jar": "from there", "plugins/kept.jar": "kept", "plugins/new.jar": "new", "maps/current/level.dat": "level"} {
		if got := s.read(name); got != want {
			t.Errorf("%s = %q", name, got)
		}
	}
	if target, _ := os.Readlink(s.path("maps/current")); filepath.ToSlash(target) != "../world" {
		t.Errorf("link = %q", target)
	}
	if _, err := os.Lstat(s.path("passwd")); err == nil {
		t.Error("a link out of the server is still there")
	}
	if left := s.leftovers(); len(left) > 0 {
		t.Errorf("left: %v", left)
	}
}

func TestUnpackRefuses(t *testing.T) {
	s := newServer(t)
	s.write("server.jar", "installed here")
	noise := make([]byte, 300<<10)
	rand.Read(noise)
	good := tgz(t, tarEntry{name: "server.jar", content: "from there"}, tarEntry{name: "noise", content: string(noise)})
	for name, body := range map[string][]byte{
		"cut off": good[:len(good)/2], "without its checksum": good[:len(good)-4], "not an archive": []byte("<html>not found</html>"), "empty": nil,
		"leads out": tgz(t, tarEntry{name: "../evil", content: "x"}),
	} {
		if status, _, out := s.do("POST", "/unpack", bytes.NewReader(body)); status != 400 {
			t.Errorf("%s: %d %s", name, status, out)
		}
		if got := s.read("server.jar"); got != "installed here" {
			t.Errorf("%s: something was changed", name)
		}
	}
	s.LimitBytes = 200 << 10
	if status, _, out := s.do("POST", "/unpack", bytes.NewReader(good)); status != 403 || !strings.Contains(string(out), "disk limit") {
		t.Errorf("over the disk limit: %d %s", status, out)
	}
	if left := s.leftovers(); len(left) > 0 {
		t.Errorf("left: %v", left)
	}
}

func TestPutWorld(t *testing.T) {
	s := newServer(t)
	s.write("server.jar", "installed here")
	refused := func(what string, body []byte, status int) {
		t.Helper()
		var e *volume.Error
		if err := PutWorld(t.Context(), s.Volume, bytes.NewReader(body)); !errors.As(err, &e) || e.Status != status {
			t.Errorf("%s: %v", what, err)
		}
		if _, err := os.Lstat(s.path("world_nether")); err == nil {
			t.Errorf("%s: a part of it is there", what)
		}
		if left := s.leftovers(); len(left) > 0 {
			t.Errorf("%s left %v", what, left)
		}
	}
	nether := tarEntry{name: "world_nether/level.dat", content: "nether"}
	good := tgz(t, nether, tarEntry{name: "world/level.dat", content: "level"})
	refused("a link", tgz(t, nether, tarEntry{name: "world/region", link: "../server.jar"}), 400)
	refused("a path out", tgz(t, nether, tarEntry{name: "world/../../x", content: "x"}), 400)
	refused("cut off", good[:len(good)-6], 400)
	s.LimitBytes = 8 << 10
	noise := make([]byte, 64<<10)
	rand.Read(noise)
	refused("more than the disk limit", tgz(t, nether, tarEntry{name: "world/noise", content: string(noise)}), 403)
	s.LimitBytes = 0
	s.write("world/level.dat", "somebody's")
	refused("a world in its place", good, 409)
	if got := s.read("world/level.dat"); got != "somebody's" {
		t.Errorf("the world that was there is now %q", got)
	}
	must(t, os.RemoveAll(s.path("world")))
	must(t, PutWorld(t.Context(), s.Volume, bytes.NewReader(good)))
	if s.read("world/level.dat") != "level" || s.read("world_nether/level.dat") != "nether" || s.read("server.jar") != "installed here" {
		t.Error("not what was sent")
	}
}
