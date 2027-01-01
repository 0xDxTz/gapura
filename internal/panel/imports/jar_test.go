package imports

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/0xDxTz/gapura/internal/panel/imports/importtest"
)

func TestGameVersion(t *testing.T) {
	pack := func(f func(*zip.Writer)) string {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		f(w)
		w.Close()
		return b.String()
	}
	add := func(w *zip.Writer, name, content string) {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(content))
	}
	for name, c := range map[string]struct{ jar, want string }{
		"vanilla": {importtest.Jar("version.json", `{"id": "26.3", "name": "26.3"}`), "26.3"},
		"old":     {importtest.Jar("patch.properties", "patch=x\r\nversion=1.8.8\r\n"), "1.8.8"},
		"both": {pack(func(w *zip.Writer) {
			add(w, "patch.properties", "version=1.8.8")
			add(w, "version.json", `{"id":"1.21.1"}`)
		}), "1.21.1"},
		"twice": {pack(func(w *zip.Writer) {
			add(w, "version.json", `{"id":"1.8.8"}`)
			add(w, "version.json", `{"id":"1.21.1"}`)
		}), ""},
		"snapshot": {importtest.Jar("version.json", `{"id": "25w14craftmine"}`), ""},
		"shell":    {importtest.Jar("version.json", `{"id": "1.21.1; rm -rf /"}`), ""},
		"number":   {importtest.Jar("version.json", `{"id": 26.3}`), ""},
		"huge":     {importtest.Jar("version.json", `{"id": "26.3", "x": "`+strings.Repeat("x", maxJarVersion)+`"}`), ""},
		"broken":   {importtest.Jar("version.json", `{"id": "26.3"}`)[:300], ""},
		"no jar":   {"the jar of the old panel", ""},
		"many files": {pack(func(w *zip.Writer) {
			add(w, "version.json", `{"id": "26.3"}`)
			for i := range 60_000 {
				w.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%0100d", i)})
			}
		}), ""},
	} {
		r := &counted{ReaderAt: strings.NewReader(c.jar)}
		if got := gameVersion(r, int64(len(c.jar))); got != c.want {
			t.Errorf("%s: %q instead of %q", name, got, c.want)
		}
		if r.bytes > maxJarRead || r.reads > maxJarRead/jarBlock+2 {
			t.Errorf("%s: read %d bytes in %d requests", name, r.bytes, r.reads)
		}
	}
}

type counted struct {
	*strings.Reader
	ReaderAt interface {
		ReadAt([]byte, int64) (int, error)
	}
	bytes, reads int
}

func (c *counted) ReadAt(b []byte, off int64) (int, error) {
	c.reads++
	c.bytes += len(b)
	return c.ReaderAt.ReadAt(b, off)
}

// Real ones, when there are any: JARS is a directory of them, named like
// paper-1.21.11.jar.
func TestGameVersionOfRealJars(t *testing.T) {
	jars, _ := filepath.Glob(filepath.Join(os.Getenv("JARS"), "*-*.jar"))
	if os.Getenv("JARS") == "" || len(jars) == 0 {
		t.Skip("set JARS to a directory of server jars")
	}
	for _, name := range jars {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		info, _ := f.Stat()
		want := regexp.MustCompile(`-([0-9.]+)\.jar$`).FindStringSubmatch(name)[1]
		if got := gameVersion(f, info.Size()); got != want {
			t.Errorf("%s: %q", name, got)
		}
		f.Close()
	}
}
