package imports

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// The old panel names where to download from. That may be private only when an
// admin named the host, or the panel has a node of that name.
func TestPrivateAddresses(t *testing.T) {
	inside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("secret")) }))
	defer inside.Close()
	_, port, _ := strings.Cut(strings.TrimPrefix(inside.URL, "http://"), ":")
	r := newRemote(&url.URL{Scheme: "https", Host: "panel.example.com"}, keys{}, time.Millisecond)
	defer r.close()
	link := "http://localhost:" + port + "/download/file?token=very-secret-token"
	if _, err := r.download(t.Context(), link); err == nil || !strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "token") {
		t.Errorf("download from this machine: %v", err)
	}
	r.trust("LOCALHOST")
	res, err := r.download(t.Context(), link)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	r.trust("169.254.169.254")
	if _, err := r.download(t.Context(), "http://169.254.169.254/latest/meta-data"); err == nil || !strings.Contains(err.Error(), "not one a panel can have") {
		t.Errorf("metadata service: %v", err)
	}
	for _, bad := range []string{"", "file:///etc/passwd", "/download/file", "gopher://localhost/"} {
		if _, err := r.download(t.Context(), bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestRetryAfter(t *testing.T) {
	for v, want := range map[string]time.Duration{"3": 3 * time.Second, "": 0, "-5": 0, "soon": 0, "99999": maxWait} {
		if got := retryAfter(v); got != want {
			t.Errorf("%q = %s", v, got)
		}
	}
	if got := retryAfter(time.Now().Add(time.Minute).UTC().Format(http.TimeFormat)); got < 58*time.Second || got > time.Minute {
		t.Errorf("a date = %s", got)
	}
}

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{"panel.example.com": "https://panel.example.com", " https://Panel.example.com/admin/api?x=1#y ": "https://panel.example.com",
		"http://192.168.1.5:8080/": "http://192.168.1.5:8080", "https://user:pw@panel.example.com": "", "ssh://x": "", "": "", "https://": ""} {
		u, problem := address(in)
		if (want == "") != (problem != "") || (want != "" && u.String() != want) {
			t.Errorf("%q = %v %q", in, u, problem)
		}
	}
}
