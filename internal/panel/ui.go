package panel

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"time"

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

// ui serves the build by path. Anything else is a page of the app, except
// /status/<slug>: that is for strangers and a small build of its own.
type ui map[string]asset

// newUI loads the built UI, compressing it once. In dev mode it forwards to Vite.
func newUI(dist fs.FS, dev bool) (http.Handler, error) {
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
	return u, err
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
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	h := w.Header()
	a, ok := u[r.URL.Path]
	switch {
	case ok && strings.HasPrefix(r.URL.Path, "/assets/"): // names contain a hash
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	case strings.HasPrefix(r.URL.Path, "/assets/"): // from another version; the page must not be mistaken for a script
		http.Error(w, "not found", http.StatusNotFound)
		return
	default:
		h.Set("Cache-Control", "no-cache")
	}
	if !ok {
		a, ok = u["/status.html"]
		if !ok || !strings.HasPrefix(r.URL.Path, "/status/") {
			a = u["/index.html"]
		}
	}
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
