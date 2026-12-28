package panel

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestUI(t *testing.T) {
	h, err := newUI(fstest.MapFS{
		"dist/index.html":         {Data: []byte("the app")},
		"dist/status.html":        {Data: []byte("the public page")},
		"dist/assets/status-1.js": {Data: []byte("code")},
	}, false)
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
		{"/status/midgard", "the public page", "no-cache", 200},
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
	h, err := newUI(fstest.MapFS{"dist/index.html": {Data: []byte("the app")}}, false)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/status/midgard", nil))
	if w.Body.String() != "the app" {
		t.Errorf("got %q", w.Body)
	}
}
