package files

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/node/volume"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
)

// fetchFrom calls the handler with a fetcher that also trusts cdn, which is a
// loopback server the real one would never connect to.
func (s *server) fetchFrom(cdn *httptest.Server, req nodeapi.FetchRequest) (int, string) {
	s.t.Helper()
	x := newFetcher()
	if cdn != nil {
		u, _ := url.Parse(cdn.URL)
		x.client, x.hosts = cdn.Client(), []string{u.Host}
	}
	f, err := volume.Open(s.Volume)
	must(s.t, err)
	defer f.Close()
	b, err := json.Marshal(req)
	must(s.t, err)
	w := httptest.NewRecorder()
	volume.Handle(func(w http.ResponseWriter, r *http.Request) error { return x.fetch(f, w, r) })(
		w, httptest.NewRequest("POST", "/", bytes.NewReader(b)))
	return w.Code, w.Body.String()
}

func TestFetch(t *testing.T) {
	jar := []byte(strings.Repeat("plugin ", 1000))
	other := httptest.NewTLSServer(http.NotFoundHandler())
	defer other.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/a.jar", func(w http.ResponseWriter, _ *http.Request) { w.Write(jar) }) //nolint:errcheck
	mux.HandleFunc("/endless", func(w http.ResponseWriter, _ *http.Request) {
		for range 100 {
			w.Write(jar) //nolint:errcheck
		}
	})
	mux.HandleFunc("/broken", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "7000")
		w.Write(jar[:100]) //nolint:errcheck
	})
	mux.Handle("/away", http.RedirectHandler(other.URL+"/a.jar", http.StatusFound))
	mux.Handle("/plain", http.RedirectHandler("http://cdn.modrinth.com/a.jar", http.StatusFound))
	mux.Handle("/moved", http.RedirectHandler("/a.jar", http.StatusFound))
	cdn := httptest.NewTLSServer(mux)
	defer cdn.Close()

	sum := sha512.Sum512(jar)
	good := nodeapi.FetchRequest{URL: cdn.URL + "/a.jar", SHA512: hex.EncodeToString(sum[:]), Path: "/plugins/a.jar", MaxBytes: int64(len(jar))}
	s := newServer(t)
	s.write("plugins/mine.jar", "by hand")

	with := func(change func(*nodeapi.FetchRequest)) nodeapi.FetchRequest {
		r := good
		change(&r)
		return r
	}
	for name, tt := range map[string]struct {
		req  nodeapi.FetchRequest
		code int
	}{
		"wrong sum":        {with(func(r *nodeapi.FetchRequest) { r.SHA512 = strings.Repeat("0", 128) }), 400},
		"no sum":           {with(func(r *nodeapi.FetchRequest) { r.SHA512 = "" }), 400},
		"no limit":         {with(func(r *nodeapi.FetchRequest) { r.MaxBytes = 0 }), 400},
		"too long":         {with(func(r *nodeapi.FetchRequest) { r.URL = cdn.URL + "/endless" }), 400},
		"cut off":          {with(func(r *nodeapi.FetchRequest) { r.URL = cdn.URL + "/broken" }), 502},
		"missing":          {with(func(r *nodeapi.FetchRequest) { r.URL = cdn.URL + "/nope" }), 502},
		"redirect away":    {with(func(r *nodeapi.FetchRequest) { r.URL = cdn.URL + "/away" }), 502},
		"redirect to http": {with(func(r *nodeapi.FetchRequest) { r.URL = cdn.URL + "/plain" }), 502},
		"http":             {with(func(r *nodeapi.FetchRequest) { r.URL = strings.Replace(r.URL, "https", "http", 1) }), 400},
		"other host":       {with(func(r *nodeapi.FetchRequest) { r.URL = "https://example.com/a.jar" }), 400},
		"user in the url":  {with(func(r *nodeapi.FetchRequest) { r.URL = strings.Replace(r.URL, "://", "://a@", 1) }), 400},
		"over a file":      {with(func(r *nodeapi.FetchRequest) { r.Path = "/plugins/mine.jar" }), 409},
	} {
		if code, body := s.fetchFrom(cdn, tt.req); code != tt.code {
			t.Errorf("%s: %d %s, want %d", name, code, body, tt.code)
		}
	}
	entries, err := os.ReadDir(s.path("plugins"))
	must(t, err)
	if len(entries) != 1 || s.read("plugins/mine.jar") != "by hand" {
		t.Fatalf("failed downloads left something behind: %v", entries)
	}

	if code, body := s.fetchFrom(cdn, with(func(r *nodeapi.FetchRequest) { r.URL = cdn.URL + "/moved" })); code != 200 || !strings.Contains(body, `"path":"/plugins/a.jar"`) {
		t.Fatalf("%d %s", code, body)
	}
	if s.read("plugins/a.jar") != string(jar) {
		t.Error("the content is wrong")
	}
	// The same name again needs Replace; with it the old file goes last.
	if code, _ := s.fetchFrom(cdn, good); code != 409 {
		t.Errorf("replaced without being asked: %d", code)
	}
	if code, body := s.fetchFrom(cdn, with(func(r *nodeapi.FetchRequest) { r.Replace = r.Path })); code != 200 {
		t.Errorf("same name: %d %s", code, body)
	}
	sum256 := sha256.Sum256(jar)
	if code, body := s.fetchFrom(cdn, with(func(r *nodeapi.FetchRequest) {
		r.SHA512, r.SHA256 = "", hex.EncodeToString(sum256[:])
		r.Path, r.Replace = "/plugins/b.jar", "/plugins/a.jar"
	})); code != 200 {
		t.Errorf("new name: %d %s", code, body)
	}
	if _, err := os.Stat(s.path("plugins/a.jar")); !os.IsNotExist(err) {
		t.Error("the old version is still there")
	}

	s.LimitBytes, s.UsedBytes = 10_000, 9_000
	if code, _ := s.fetchFrom(cdn, with(func(r *nodeapi.FetchRequest) { r.Path = "/plugins/c.jar" })); code != 403 {
		t.Errorf("ignored the disk limit: %d", code)
	}
}

func TestFetchNeverLeavesThePublicInternet(t *testing.T) {
	x := newFetcher()
	x.client.Timeout = 3 * time.Second
	private := httptest.NewTLSServer(http.NotFoundHandler())
	defer private.Close()
	u, _ := url.Parse(private.URL)
	x.hosts = []string{u.Host} // even if the list were wrong
	if _, err := x.get(t.Context(), private.URL); err == nil || !strings.Contains(err.Error(), "failed") {
		t.Errorf("connected to loopback: %v", err)
	}
}

func TestHash(t *testing.T) {
	s := newServer(t)
	s.write("plugins/a.jar", "abc")
	res, err := s.client.Post(s.url+"/hash", "application/json", strings.NewReader(`{"paths":["/plugins/a.jar","/plugins","/nope","/../../etc/passwd"]}`))
	must(t, err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	must(t, err)
	var out nodeapi.HashResponse
	must(t, json.Unmarshal(b, &out))
	want := sha512.Sum512([]byte("abc"))
	if len(out.SHA512) != 1 || out.SHA512["/plugins/a.jar"] != hex.EncodeToString(want[:]) {
		t.Errorf("%s", b)
	}
}
