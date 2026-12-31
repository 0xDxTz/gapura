package runtimes

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/platform/platformtest"
)

// inBundle is where Java is in an archive for macOS.
var inBundle = map[string]string{"darwin": "/Contents/Home"}[runtime.GOOS]

func archive(t *testing.T, entries ...tar.Header) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, h := range entries {
		body := ""
		if h.Typeflag == tar.TypeReg {
			body = "body of " + h.Name
			h.Size = int64(len(body))
		}
		if h.Mode == 0 {
			h.Mode = 0o755
		}
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// adoptium imitates the API and counts archive downloads.
func adoptium(t *testing.T, body []byte, checksum string) (*Store, *atomic.Int32) {
	t.Helper()
	var downloads atomic.Int32
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("GET /v3/assets/latest/{major}/hotspot", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("image_type") != "jdk" { // only the fallback exists
			fmt.Fprint(w, "[]")
			return
		}
		fmt.Fprintf(w, `[{"release_name":"jdk-21.0.9+1","binary":{"package":{"link":"%s/x.tar.gz","checksum":"%s"}}}]`, srv.URL, checksum)
	})
	mux.HandleFunc("GET /x.tar.gz", func(w http.ResponseWriter, r *http.Request) {
		downloads.Add(1)
		time.Sleep(50 * time.Millisecond)
		w.Write(body)
	})
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.adoptiumURL = srv.URL
	return s, &downloads
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func TestJavaIsDownloadedOnce(t *testing.T) {
	body := archive(t,
		tar.Header{Name: "jdk-21/", Typeflag: tar.TypeDir},
		tar.Header{Name: "jdk-21" + inBundle + "/bin/java", Typeflag: tar.TypeReg},
		tar.Header{Name: "jdk-21" + inBundle + "/lib/link", Typeflag: tar.TypeSymlink, Linkname: "../bin/java"})
	s, downloads := adoptium(t, body, sum(body))
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if name, err := s.Java(t.Context(), " 21 ", func(string) {}); err != nil || name != "java-21" {
				t.Error(name, err)
			}
		})
	}
	wg.Wait()
	if n := downloads.Load(); n != 1 {
		t.Errorf("%d downloads", n)
	}
	info, err := os.Stat(filepath.Join(s.dir, "java-21/lib/link"))
	if err != nil || info.Mode().Perm() != platformtest.Mode(0o755) {
		t.Error(info, err)
	}
	if left, _ := filepath.Glob(filepath.Join(s.dir, ".new-*")); len(left) != 0 {
		t.Error("left behind:", left)
	}
}

func TestBadDownloadsLeaveNothing(t *testing.T) {
	good := archive(t, tar.Header{Name: "jdk" + inBundle + "/bin/java", Typeflag: tar.TypeReg})
	outside := filepath.Join(t.TempDir(), "outside")
	os.Mkdir(outside, 0o755)
	escape := archive(t,
		tar.Header{Name: "jdk" + inBundle + "/out", Typeflag: tar.TypeSymlink, Linkname: outside},
		tar.Header{Name: "jdk" + inBundle + "/out/evil", Typeflag: tar.TypeReg})
	for name, tc := range map[string]struct {
		body []byte
		sum  string
		want string
	}{
		"checksum":     {good, strings.Repeat("0", 64), "checksum"},
		"no checksum":  {good, "", "no checksum"},
		"symlink walk": {escape, sum(escape), "escapes"},
		"not a gzip":   {[]byte("<html>sorry</html>"), sum([]byte("<html>sorry</html>")), "gzip"},
	} {
		s, _ := adoptium(t, tc.body, tc.sum)
		if _, err := s.Java(t.Context(), "17", func(string) {}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
		if left, _ := os.ReadDir(s.dir); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Error("the archive escaped")
	}
}

// Valve publishes no checksum, so the integrity of SteamCMD rests on TLS.
func TestRedirectsKeepTLS(t *testing.T) {
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	secure := httptest.NewTLSServer(http.RedirectHandler(plain.URL, http.StatusFound))
	defer secure.Close()
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.client.Transport = secure.Client().Transport
	if _, err := s.get(t.Context(), secure.URL); err == nil || !strings.Contains(err.Error(), "without TLS") {
		t.Errorf("followed: %v", err)
	}
}

func TestJavaVersionIsChecked(t *testing.T) {
	s, _ := adoptium(t, nil, "")
	for _, v := range []string{"", "../x", "21.0.1", "{{JAVA}}"} {
		if _, err := s.Java(context.Background(), v, func(string) {}); err == nil {
			t.Errorf("%q was accepted", v)
		}
	}
}
