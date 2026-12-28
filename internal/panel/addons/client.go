package addons

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"
	"unicode"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/netguard"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
)

const (
	requestTimeout = 20 * time.Second
	maxAnswer      = 24 << 20 // all versions of a popular mod are over 1 MB
	maxCached      = 300
	maxCachedBytes = 16 << 20 // of one source
	searchTTL      = time.Minute
	projectTTL     = 5 * time.Minute
)

// newHTTPClient connects only to public addresses and follows redirects only
// to the given hosts.
func newHTTPClient(hosts ...string) *http.Client {
	d := net.Dialer{Timeout: 10 * time.Second, Control: netguard.Control}
	return &http.Client{
		Timeout: requestTimeout,
		Transport: &http.Transport{ // no Proxy: the dialer would check the proxy's address
			DialContext:         d.DialContext,
			ForceAttemptHTTP2:   true,
			TLSHandshakeTimeout: 10 * time.Second,
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     time.Minute,
		},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 3 || !trusted(r.URL, hosts) {
				return errors.New("the redirect leads to a server that is not allowed")
			}
			return nil
		},
	}
}

func trusted(u *url.URL, hosts []string) bool {
	return u.Scheme == "https" && u.User == nil && slices.Contains(hosts, u.Host)
}

// client talks JSON to one source. Answers are kept for a short while, so that
// a person who clicks around does not use up the source's rate limit.
type client struct {
	title string // "Modrinth", for messages
	base  string
	agent string
	http  *http.Client

	mu      sync.Mutex
	cache   map[string]cached
	size    int       // of all bodies in it
	blocked time.Time // the source asked us to wait until then
}

type cached struct {
	body    []byte
	expires time.Time
}

var errNotFound = errors.New("not found at the source")

func (c *client) down(format string, a ...any) error {
	return &httpx.Error{Status: http.StatusBadGateway, Body: api.Error{Code: "internal", Message: c.title + " " + fmt.Sprintf(format, a...)}}
}

// call sends in as JSON, or a GET when it is nil, and decodes the answer.
func (c *client) call(ctx context.Context, path string, in, out any, ttl time.Duration) error {
	method, payload := http.MethodGet, []byte(nil)
	if in != nil {
		var err error
		if payload, err = json.Marshal(in); err != nil {
			return err
		}
		method = http.MethodPost
	}
	key := path + "\n" + string(payload)
	c.mu.Lock()
	hit, ok := c.cache[key]
	wait := time.Until(c.blocked)
	c.mu.Unlock()
	if ok && time.Now().Before(hit.expires) {
		return json.Unmarshal(hit.body, out)
	}
	if wait > 0 {
		return c.down("gets too many requests from this panel. Try again in %d seconds.", int(wait.Seconds())+1)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.agent)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.Warn("add-on source failed", "source", c.title, "err", err)
		return c.down("does not answer. Try again in a few minutes.")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return errNotFound
	case res.StatusCode == http.StatusTooManyRequests:
		wait := 60
		for _, h := range []string{"Retry-After", "X-Ratelimit-Reset"} {
			if n, err := strconv.Atoi(res.Header.Get(h)); err == nil && n > 0 {
				wait = min(n, 600)
				break
			}
		}
		c.mu.Lock()
		c.blocked = time.Now().Add(time.Duration(wait) * time.Second)
		c.mu.Unlock()
		return c.down("gets too many requests from this panel. Try again in %d seconds.", wait)
	case res.StatusCode != http.StatusOK:
		slog.Warn("add-on source failed", "source", c.title, "path", path, "status", res.Status)
		return c.down("has a problem right now (%s). Try again in a few minutes.", res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil || len(body) > maxAnswer {
		return c.down("sent an incomplete answer. Try again in a few minutes.")
	}
	if err := json.Unmarshal(body, out); err != nil {
		slog.Warn("add-on source sent an unexpected answer", "source", c.title, "path", path, "err", err)
		return c.down("sent an answer this panel does not understand.")
	}
	if ttl > 0 && len(body) < 2<<20 {
		c.mu.Lock()
		defer c.mu.Unlock()
		full := func() bool { return len(c.cache) >= maxCached || c.size+len(body) > maxCachedBytes }
		if full() {
			now := time.Now()
			for k, v := range c.cache {
				if now.After(v.expires) || full() { // then any will do
					delete(c.cache, k)
					c.size -= len(v.body)
				}
			}
		}
		if c.cache == nil {
			c.cache = map[string]cached{}
		}
		c.size += len(body) - len(c.cache[key].body) // somebody else may have asked at the same time
		c.cache[key] = cached{body, time.Now().Add(ttl)}
	}
	return nil
}

// tidy makes text from a source fit for one line: no control or invisible
// characters, and an end.
func tidy(s string, limit int) string {
	out := make([]rune, 0, min(len(s), limit))
	for _, r := range s {
		if len(out) == limit {
			break
		}
		if unicode.IsSpace(r) {
			r = ' '
		}
		if unicode.IsPrint(r) {
			out = append(out, r)
		}
	}
	return string(out)
}
