package panel

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/0xDxTz/game-panel/internal/api"
)

const statusHTML = "<head><title>Server status</title></head>"

func look(_ *http.Request, slug string) (api.PublicStatus, string, bool) {
	if slug != "midgard" {
		return api.PublicStatus{}, "", false
	}
	return api.PublicStatus{Name: `Mid"gard</title><script>`, Color: "#4a78b8"}, "Online, 3 of 10 players\nplay.example:2456", true
}

func TestUI(t *testing.T) {
	h, err := newUI(fstest.MapFS{
		"dist/index.html":         {Data: []byte("the app")},
		"dist/status.html":        {Data: []byte(statusHTML)},
		"dist/assets/status-1.js": {Data: []byte("code")},
	}, false, look)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path, body, cache string
		status            int
	}{
		{"/", "the app", "no-cache", 200},
		{"/servers/x/files", "the app", "no-cache", 200},
		{"/password?token=x", "the app", "no-cache", 200},
		{"/status/gone", statusHTML, "no-cache", 200},
		{"/status", "the app", "no-cache", 200},
		{"/servers/status/", "the app", "no-cache", 200},
		{"/assets/status-1.js", "code", "public, max-age=31536000, immutable", 200},
		{"/assets/old.js", "not found\n", "", 404},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, c.path, nil))
		if w.Code != c.status || w.Body.String() != c.body || w.Header().Get("Cache-Control") != c.cache {
			t.Errorf("%s: %d %q %q", c.path, w.Code, w.Body, w.Header().Get("Cache-Control"))
		}
		if csp := w.Header().Get("Content-Security-Policy"); c.status == 200 && !strings.Contains(csp, "script-src 'self';") {
			t.Errorf("%s: policy %q", c.path, csp)
		}
	}
}

// A binary with an older or partial build still answers.
func TestUIWithoutStatusPage(t *testing.T) {
	h, err := newUI(fstest.MapFS{"dist/index.html": {Data: []byte("the app")}}, false, look)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/status/midgard", nil))
	if w.Body.String() != "the app" {
		t.Errorf("got %q", w.Body)
	}
}

// Names come from people: they must stay text inside the preview.
func TestStatusPreview(t *testing.T) {
	h, err := newUI(fstest.MapFS{"dist/index.html": {Data: []byte("the app")}, "dist/status.html": {Data: []byte(statusHTML)}}, false, look)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/status/midgard", nil))
	body := w.Body.String()
	for _, want := range []string{
		"<title>Mid&#34;gard&lt;/title&gt;&lt;script&gt;</title>",
		`<meta property="og:description" content="Online, 3 of 10 players` + "\n" + `play.example:2456" />`,
		`<meta name="theme-color" content="#4a78b8" />`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in\n%s", want, body)
		}
	}
	if strings.Contains(body, "<script>") || w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("%v\n%s", w.Header(), body)
	}
}
