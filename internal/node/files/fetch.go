package files

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/brand"
	"github.com/0xDxTz/game-panel/internal/netguard"
	"github.com/0xDxTz/game-panel/internal/node/volume"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
	"github.com/0xDxTz/game-panel/internal/version"
)

const (
	maxFetch     = 1 << 30
	fetchTimeout = 10 * time.Minute
	maxHashed    = 500 // files per request
)

// fetcher downloads add-ons. The panel names the address, but a node does not
// take its word for it: only the file servers of the add-on sources are allowed.
type fetcher struct {
	client *http.Client
	hosts  []string
}

func newFetcher() *fetcher {
	d := net.Dialer{Timeout: 15 * time.Second, Control: netguard.Control}
	return &fetcher{
		hosts: []string{"cdn.modrinth.com", "hangarcdn.papermc.io"},
		client: &http.Client{
			// No Proxy: through one, the dialer would check the proxy's address.
			Transport: &http.Transport{
				DialContext:           d.DialContext,
				ForceAttemptHTTP2:     true,
				TLSHandshakeTimeout:   15 * time.Second,
				ResponseHeaderTimeout: 30 * time.Second,
				IdleConnTimeout:       30 * time.Second,
			},
		},
	}
}

func (x *fetcher) allowed(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && slices.Contains(x.hosts, u.Host)
}

func (x *fetcher) get(ctx context.Context, address string) (*http.Response, error) {
	u, err := url.Parse(address)
	if err != nil || !x.allowed(u) {
		return nil, volume.Invalid("The node only downloads over https from %s.", strings.Join(x.hosts, " and "))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", brand.Slug+"/"+version.Version)
	c := *x.client
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !x.allowed(r.URL) {
			return errors.New("the redirect leads to a server that is not allowed")
		}
		return nil
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, unreachable(u, err)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, unreachable(u, errors.New("it answered "+res.Status))
	}
	return res, nil
}

func unreachable(u *url.URL, err error) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	slog.Warn("download failed", "host", u.Host, "err", err)
	return &volume.Error{Status: http.StatusBadGateway, Body: api.Error{Code: "internal",
		Message: fmt.Sprintf("The download from %s failed. Try again in a few minutes.", u.Host)}}
}

func (x *fetcher) fetch(f *volume.FS, w http.ResponseWriter, r *http.Request) error {
	var req nodeapi.FetchRequest
	if err := volume.Decode(w, r, &req); err != nil {
		return err
	}
	var sum hash.Hash
	want := req.SHA512
	if want != "" {
		sum = sha512.New()
	} else {
		sum, want = sha256.New(), req.SHA256
	}
	if len(want) != 2*sum.Size() {
		return volume.Invalid("A download needs the SHA-512 or SHA-256 sum of the file.")
	}
	if req.MaxBytes <= 0 || req.MaxBytes > maxFetch {
		return volume.Invalid("A download needs a size limit of at most %d MB.", maxFetch>>20)
	}
	name, err := f.Find(req.Path)
	if err != nil {
		return err
	}
	old := ""
	if req.Replace != "" {
		if old, err = f.Find(req.Replace); err != nil {
			return err
		}
	}
	if name == "." || old == "." {
		return volume.Invalid("This does not work on the server's directory itself.")
	}
	free := func() error {
		if old == name {
			_, err := checkTarget(f, name, name, "")
			return err
		}
		return vacant(f, name)
	}
	if err := free(); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(r.Context(), fetchTimeout)
	defer cancel()
	res, err := x.get(ctx, req.URL)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	tooBig := volume.Invalid("The file is larger than the %d bytes it should have.", req.MaxBytes)
	if res.ContentLength > req.MaxBytes {
		return tooBig
	}

	dir, _ := volume.Split(name)
	return staged(f, dir, func(tmp string) error {
		file, err := f.Create(tmp, 0o644)
		if err != nil {
			return volume.Explain(name, err)
		}
		defer file.Close()
		out := f.Writer(ctx, io.MultiWriter(file, sum))
		n, err := io.Copy(out, io.LimitReader(res.Body, req.MaxBytes+1))
		switch {
		case errors.As(err, new(*volume.Error)), errors.As(err, new(*fs.PathError)):
			return volume.Explain(name, err)
		case err != nil:
			return unreachable(res.Request.URL, err)
		case n > req.MaxBytes:
			return tooBig
		case !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), want):
			return volume.Invalid("The downloaded file is not the one that was published: its checksum differs. Nothing was changed.")
		}
		if err := file.Sync(); err != nil {
			return volume.Explain(name, err)
		}
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if err := free(); err != nil {
			return err
		}
		if err := f.Root.Rename(tmp, name); err != nil {
			return volume.Explain(name, err)
		}
		if old != "" && old != name {
			// The new file is in place; an old one that stays would be loaded too.
			if err := f.Root.Remove(old); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return volume.Explain(old, err)
			}
		}
		volume.JSON(w, http.StatusOK, describe(name, info))
		return nil
	})
}

// hashFiles tells which files these are, so that the panel can recognise
// add-ons that somebody uploaded by hand.
func hashFiles(f *volume.FS, w http.ResponseWriter, r *http.Request) error {
	var req nodeapi.HashRequest
	if err := volume.Decode(w, r, &req); err != nil {
		return err
	}
	if len(req.Paths) > maxHashed {
		return volume.Invalid("Ask for at most %d files at once.", maxHashed)
	}
	out := nodeapi.HashResponse{SHA512: map[string]string{}}
	for _, p := range req.Paths {
		name, err := f.Find(p)
		if err != nil {
			return err
		}
		sum, err := hashFile(r.Context(), f, name)
		if err != nil {
			if r.Context().Err() != nil {
				return r.Context().Err()
			}
			continue // vanished, or not a file: it is just not recognised
		}
		out.SHA512[p] = sum
	}
	volume.JSON(w, http.StatusOK, out)
	return nil
}

func hashFile(ctx context.Context, f *volume.FS, name string) (string, error) {
	file, info, err := f.OpenFile(name, syscall.O_RDONLY)
	if err != nil {
		return "", err
	}
	defer file.Close()
	if info.Size() > maxFetch {
		return "", errors.New("too large")
	}
	sum := sha512.New()
	if _, err := io.Copy(sum, io.LimitReader(volume.Reader(ctx, file), maxFetch)); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
