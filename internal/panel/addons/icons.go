package addons

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
)

const (
	maxIcon     = 1 << 20
	maxIconMem  = 16 << 20
	macLen      = 16
	maxIconLink = 1000
)

// icons serves the pictures of projects from the panel's own address. The
// browser then needs no exception in the content policy, and the sources do not
// learn who looks. A key contains the address and a signature, so only pictures
// that the panel itself listed can be fetched.
type icons struct {
	http   *http.Client
	hosts  []string
	secret []byte // new with every start; pages that are open then just load again

	mu    sync.Mutex
	cache map[string]icon
	order []string // oldest first
	bytes int
	busy  chan struct{} // limits parallel downloads
}

type icon struct {
	kind string
	data []byte
}

func newIcons() *icons {
	hosts := []string{"cdn.modrinth.com", "hangarcdn.papermc.io"}
	secret := make([]byte, 32)
	rand.Read(secret) //nolint:errcheck // never fails since Go 1.24
	return &icons{http: newHTTPClient(hosts...), hosts: hosts, secret: secret, cache: map[string]icon{}, busy: make(chan struct{}, 8)}
}

func (i *icons) mac(address string) []byte {
	h := hmac.New(sha256.New, i.secret)
	h.Write([]byte(address))
	return h.Sum(nil)[:macLen]
}

// link returns the path on the panel, or "" for a picture it would not fetch.
func (i *icons) link(address string) string {
	u, err := url.Parse(address)
	if err != nil || len(address) > maxIconLink || !trusted(u, i.hosts) {
		return ""
	}
	return iconPath(base64.RawURLEncoding.EncodeToString(append(i.mac(address), address...)))
}

func (i *icons) serve(w http.ResponseWriter, r *http.Request) error {
	b, err := base64.RawURLEncoding.DecodeString(r.PathValue("key"))
	if err != nil || len(b) <= macLen || !hmac.Equal(b[:macLen], i.mac(string(b[macLen:]))) {
		return errNoIcon
	}
	pic, err := i.get(r.Context(), string(b[macLen:]))
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", pic.kind)
	h.Set("Content-Length", strconv.Itoa(len(pic.data)))
	h.Set("Cache-Control", "private, max-age=86400")
	w.Write(pic.data) //nolint:errcheck // the browser left
	return nil
}

func (i *icons) get(ctx context.Context, address string) (icon, error) {
	i.mu.Lock()
	pic, ok := i.cache[address]
	i.mu.Unlock()
	if ok {
		return pic, nil
	}
	select {
	case i.busy <- struct{}{}:
		defer func() { <-i.busy }()
	case <-ctx.Done():
		return icon{}, ctx.Err()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return icon{}, err
	}
	req.Header.Set("User-Agent", newAgent())
	res, err := i.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return icon{}, ctx.Err()
		}
		slog.Debug("add-on picture failed", "err", err)
		return icon{}, errNoIcon
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxIcon+1))
	if err != nil || res.StatusCode != http.StatusOK || len(data) > maxIcon {
		return icon{}, errNoIcon
	}
	// By content, whatever the source calls it. SVG can contain scripts.
	pic = icon{http.DetectContentType(data), data}
	if !slices.Contains([]string{"image/png", "image/jpeg", "image/gif", "image/webp"}, pic.kind) {
		return icon{}, errNoIcon
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if _, ok := i.cache[address]; !ok {
		i.cache[address] = pic
		i.order = append(i.order, address)
		i.bytes += len(data)
	}
	for i.bytes > maxIconMem {
		i.bytes -= len(i.cache[i.order[0]].data)
		delete(i.cache, i.order[0])
		i.order = i.order[1:]
	}
	return pic, nil
}
