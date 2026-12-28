package panel

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"html"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/brand"
)

// Everything the UI needs comes from the panel. Styles may be inline because
// components set style attributes; scripts may not.
const uiPolicy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; " +
	"font-src 'self'; connect-src 'self'; manifest-src 'self'; worker-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

type asset struct {
	body, gzip  []byte
	contentType string
	etag        string
}

// ui serves the build by path; anything else is a page of the app.
type ui map[string]asset

type preview func(r *http.Request, slug string) (p api.PublicStatus, text string, ok bool)

// statusPage serves /status/<slug>, a small build of its own for strangers. A
// chat that shows a preview of the link runs no scripts, so the name and the
// state are written into the page.
func (u ui) statusPage(look preview) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, ok := u["/status.html"]
		p, text, known := look(r, r.PathValue("slug"))
		if !ok || !known {
			u.serve(w, r, u.page("/status.html"), "no-cache")
			return
		}
		e := html.EscapeString
		head := "<title>" + e(p.Name) + "</title>\n" +
			`    <meta property="og:title" content="` + e(p.Name) + "\" />\n" +
			`    <meta property="og:description" content="` + e(text) + "\" />\n" +
			`    <meta property="og:site_name" content="` + brand.Name + "\" />\n" +
			`    <meta name="description" content="` + e(text) + `" />`
		if colorPattern.MatchString(p.Color) { // the stripe beside the preview
			head += "\n    <meta name=\"theme-color\" content=\"" + p.Color + "\" />"
		}
		body := bytes.Replace(page.body, []byte("<title>Server status</title>"), []byte(head), 1)
		u.serve(w, r, newAsset("status.html", body), "no-cache")
	}
}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// newUI loads the built UI, compressing it once. In dev mode it forwards to Vite.
func newUI(dist fs.FS, dev bool, look preview) (http.Handler, error) {
	if dev {
		vite := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: "localhost:5173"})
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Del("Content-Security-Policy") // hot reload uses inline scripts
			w.Header().Del("Cache-Control")
			vite.ServeHTTP(w, r)
		}), nil
	}
	u := ui{}
	root, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, err
	}
	err = fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return err
		}
		body, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		u["/"+name] = newAsset(name, body)
		return nil
	})
	if _, ok := u["/index.html"]; !ok {
		u["/index.html"] = newAsset("index.html", []byte(notBuilt))
	}
	mux := http.NewServeMux()
	mux.Handle("/", u)
	mux.Handle("/status/{slug}", u.statusPage(look))
	return mux, err
}

func newAsset(name string, body []byte) asset {
	sum := sha256.Sum256(body)
	a := asset{body: body, contentType: mime.TypeByExtension(path.Ext(name)), etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
	if path.Ext(name) == ".woff2" { // not in the table of every system
		a.contentType = "font/woff2"
	}
	if strings.HasPrefix(a.contentType, "text/") || strings.Contains(a.contentType, "javascript") ||
		strings.Contains(a.contentType, "json") || strings.Contains(a.contentType, "svg") {
		var buf bytes.Buffer
		z, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression) // the level is valid
		z.Write(body)                                           //nolint:errcheck // a buffer does not fail
		z.Close()                                               //nolint:errcheck
		if buf.Len() < len(body)*9/10 {
			a.gzip = buf.Bytes()
		}
	}
	return a
}

func (u ui) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a, ok := u[r.URL.Path]
	cache := "no-cache"
	if strings.HasPrefix(r.URL.Path, "/assets/") { // names contain a hash
		if !ok { // from another version; the page must not be mistaken for a script
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		cache = "public, max-age=31536000, immutable"
	}
	if !ok {
		a = u.page("/index.html")
	}
	u.serve(w, r, a, cache)
}

// page falls back to the app, for a build without that page.
func (u ui) page(name string) asset {
	if a, ok := u[name]; ok {
		return a
	}
	return u["/index.html"]
}

func (u ui) serve(w http.ResponseWriter, r *http.Request, a asset, cache string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", cache)
	h.Set("Content-Security-Policy", uiPolicy)
	h.Set("Content-Type", a.contentType)
	h.Set("ETag", a.etag)
	body := a.body
	if a.gzip != nil {
		h.Set("Vary", "Accept-Encoding")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			h.Set("Content-Encoding", "gzip")
			h.Set("ETag", strings.TrimSuffix(a.etag, `"`)+`-gz"`)
			body = a.gzip
		}
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

const notBuilt = `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>` + brand.Name + `</title><body style="font:16px/1.6 system-ui;max-width:36rem;margin:15vh auto;padding:0 1rem">
<h1>` + brand.Name + ` is running</h1><p>This binary was built without the web interface; the API works.
Run <code>make build</code> to include it, or <code>make dev</code> to work on it.</p></body></html>`
