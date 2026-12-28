package panel

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/0xDxTz/game-panel/internal/api"
)

// The page has to work for a stranger on another site, through every layer
// that otherwise keeps strangers and other sites out.
func TestPublicStatusForStrangers(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "Survival")
	get := func(path string, want int) (string, http.Header) {
		t.Helper()
		req, err := http.NewRequest("GET", e.srv.URL+"/api/public/status/"+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", "https://fans.example")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want {
			t.Fatalf("%s = %d %s, %v; want %d", path, resp.StatusCode, b, err, want)
		}
		return string(b), resp.Header
	}
	get("survival", 404)
	e.admin.must(200, "PATCH", "/api/servers/"+d.ID, api.UpdateServerRequest{PublicStatus: &api.PublicStatusSettings{Slug: "survival"}}, nil)
	body, h := get("survival", 200)
	if !strings.Contains(body, `"name":"Survival"`) || strings.Contains(body, d.ID) || strings.Contains(body, "root") || strings.Contains(body, d.NodeName) {
		t.Errorf("body %s", body)
	}
	if h.Get("Access-Control-Allow-Origin") != "*" || h.Get("Cache-Control") != "public, max-age=10" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers %v", h)
	}
	if svg, h := get("survival/badge.svg", 200); !strings.HasPrefix(svg, "<svg") || h.Get("Cross-Origin-Resource-Policy") != "cross-origin" {
		t.Errorf("badge %s %v", svg, h)
	}
	// Nothing else opens up to other sites.
	resp := e.admin.send("GET", "/api/servers", nil)
	resp.Body.Close()
	if resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Error("the private API allows other sites")
	}
}
