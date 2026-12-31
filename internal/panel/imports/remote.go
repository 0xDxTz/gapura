package imports

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/0xDxTz/gapura/internal/brand"
	"github.com/0xDxTz/gapura/internal/netguard"
	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/version"
)

const (
	maxAnswer  = 8 << 20   // a page holds at most 100 things
	maxPlan    = 128 << 20 // all answers that one plan is made of
	apiTimeout = 45 * time.Second
	// The panels allow 256 requests a minute by default, per kind of key, and
	// their own people and tools need some of those too.
	defaultPace = 300 * time.Millisecond
	burst       = 80 // the first requests may be faster
	maxTries    = 6
	maxWait     = 2 * time.Minute // of one Retry-After
)

// remote talks to the old panel. It keeps a pace, waits when told to, and only
// ever changes one thing there: the temporary archive in files.go.
type remote struct {
	base      *url.URL
	keys      keys
	http      *http.Client
	pace      time.Duration
	mu        sync.Mutex
	next      time.Time
	sent      int
	trusted   map[string]bool // hosts that may have a private address
	public    bool            // the old panel was reached on a public address
	budget    int             // bytes of answers still accepted, when limited
	limited   bool
	allowance chan struct{} // requests at the same time
}

type keys struct {
	Application string `json:"application"`
	Client      string `json:"client"`
}

func newRemote(base *url.URL, k keys, pace time.Duration) *remote {
	r := &remote{base: base, keys: k, pace: pace, trusted: map[string]bool{}, allowance: make(chan struct{}, 4)}
	r.http = &http.Client{
		Transport: &http.Transport{
			// No Proxy: through one, the dialer would check the proxy's address.
			DialContext:         r.dial,
			ForceAttemptHTTP2:   true,
			TLSHandshakeTimeout: 15 * time.Second,
			IdleConnTimeout:     30 * time.Second,
			MaxIdleConnsPerHost: 4,
		},
		// Keys must not travel to wherever a redirect points.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return r
}

func (r *remote) close() { r.http.CloseIdleConnections() }

// trust lets a host have a private address: many people run the old panel at
// home or on the same machine. For any host but the panel's own that ends once
// the panel turns out to be on the internet: it names those hosts itself, and
// must not send this one around in a network that it cannot reach.
func (r *remote) trust(host string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.trusted[strings.ToLower(host)] = true
}

var isPrivate = netguard.IsPrivate // replaced in tests, which only have private addresses

var errLinkLocal = errors.New("the address is link-local")

func (r *remote) dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	own := strings.EqualFold(host, r.base.Hostname())
	trusted := own || r.trusted[strings.ToLower(host)] && !r.public
	r.mu.Unlock()
	d := net.Dialer{Timeout: 15 * time.Second, Control: netguard.Control}
	if trusted {
		d.Control = func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err == nil && ap.Addr().Unmap().IsLinkLocalUnicast() { // cloud metadata; no panel lives there
				err = errLinkLocal
			}
			return err
		}
	}
	conn, err := d.DialContext(ctx, network, address)
	if err == nil && own {
		if ap, perr := netip.ParseAddrPort(conn.RemoteAddr().String()); perr != nil || !isPrivate(ap.Addr()) {
			r.mu.Lock()
			r.public = true
			r.mu.Unlock()
		}
	}
	return conn, err
}

// accept takes n bytes from the budget, if there is one.
func (r *remote) accept(n int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.budget -= n
	return !r.limited || r.budget >= 0
}

// wait keeps the pace between two requests.
func (r *remote) wait(ctx context.Context) error {
	r.mu.Lock()
	now := time.Now()
	at := r.next
	if at.Before(now) {
		at = now
	}
	pace := r.pace
	if r.sent++; r.sent < burst {
		pace /= 4
	}
	r.next = at.Add(pace)
	r.mu.Unlock()
	return sleep(ctx, time.Until(at))
}

// slowDown makes every request wait, not only the one that was refused.
func (r *remote) slowDown(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if until := time.Now().Add(d); until.After(r.next) {
		r.next = until
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// remoteError is an answer other than 2xx, or none at all (Status 0). Its text
// is a sentence for people and never holds a key or a signed address.
type remoteError struct {
	Status  int
	Message string
}

func (e *remoteError) Error() string { return e.Message }

func status(err error) int {
	var e *remoteError
	if errors.As(err, &e) {
		return e.Status
	}
	return -1
}

const (
	application = "application"
	clientAPI   = "client"
)

// call sends one API request and decodes the answer into out, which may be nil.
// GETs are repeated when the old panel is busy; nothing else is, except after
// 429, which means that nothing has happened.
func (r *remote) call(ctx context.Context, method, kind, path string, in, out any) error {
	b, err := r.raw(ctx, method, kind, path, in, apiTimeout)
	if err != nil || out == nil {
		return err
	}
	if err := json.Unmarshal(b, out); err != nil {
		return &remoteError{0, "The old panel gave an answer that this version cannot read (/api/" + kind + "/" + noQuery(path) + ")."}
	}
	return nil
}

func noQuery(path string) string { p, _, _ := strings.Cut(path, "?"); return p }

func (r *remote) raw(ctx context.Context, method, kind, path string, in any, timeout time.Duration) ([]byte, error) {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return nil, err
		}
	}
	for try := 1; ; try++ {
		b, retry, err := r.once(ctx, method, kind, path, body, timeout)
		if err == nil || ctx.Err() != nil {
			return b, errors.Join(err, ctx.Err())
		}
		limited := status(err) == http.StatusTooManyRequests
		if try == maxTries || (!limited && (method != http.MethodGet || (status(err) != 0 && status(err) < 500) || try == 3)) {
			return nil, err
		}
		if retry == 0 {
			retry = time.Duration(try) * 2 * r.pace
		}
		if limited {
			r.slowDown(retry)
		} else if err := sleep(ctx, retry); err != nil {
			return nil, err
		}
	}
}

func (r *remote) once(ctx context.Context, method, kind, path string, body []byte, timeout time.Duration) (b []byte, retry time.Duration, err error) {
	select {
	case r.allowance <- struct{}{}:
		defer func() { <-r.allowance }()
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	}
	if err := r.wait(ctx); err != nil {
		return nil, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, r.base.String()+"/api/"+kind+"/"+path, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	key := r.keys.Application
	if kind == clientAPI {
		key = r.keys.Client
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", brand.Slug+"/"+version.Version)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := r.http.Do(req)
	if err != nil {
		return nil, 0, unreachable("The old panel at "+r.base.Host, err)
	}
	defer res.Body.Close()
	b, err = io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return nil, 0, unreachable("The old panel at "+r.base.Host, err)
	}
	if len(b) > maxAnswer {
		return nil, 0, &remoteError{res.StatusCode, "The old panel sent an answer that is too large."}
	}
	if !r.accept(len(b)) {
		return nil, 0, &remoteError{res.StatusCode, "The old panel has more to tell than this panel can take in."}
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return b, 0, nil
	}
	return nil, retryAfter(res.Header.Get("Retry-After")), r.refused(res, kind, path, b)
}

func retryAfter(v string) time.Duration {
	d := time.Duration(0)
	if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 {
		d = time.Duration(n) * time.Second
	} else if t, err := http.ParseTime(v); err == nil {
		d = time.Until(t)
	}
	return max(0, min(d, maxWait))
}

func (r *remote) refused(res *http.Response, kind, path string, body []byte) error {
	e := &remoteError{Status: res.StatusCode}
	var said struct {
		Errors []struct {
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	detail := ""
	if json.Unmarshal(body, &said) == nil && len(said.Errors) > 0 {
		detail = clip(said.Errors[0].Detail, 300)
	}
	switch code := res.StatusCode; {
	case code >= 300 && code < 400:
		to := "another address"
		if u, err := res.Location(); err == nil && u.Host != "" {
			to = u.Scheme + "://" + u.Host
		}
		e.Message = fmt.Sprintf("%s leads on to %s. Enter the address the panel really has.", r.base, to)
	case code == http.StatusUnauthorized:
		e.Message = fmt.Sprintf("The old panel does not accept the %s key. Create a new one there and try again.", kind)
	case code == http.StatusForbidden && strings.Contains(detail, "IP address"):
		e.Message = fmt.Sprintf("The %s key may not be used from this machine: %s", kind, detail)
	case code == http.StatusForbidden && kind == application:
		e.Message = fmt.Sprintf("The application key may not read %s. Give it read permission for everything and try again.", strings.Split(noQuery(path), "/")[0])
	case code == http.StatusForbidden:
		e.Message = "The old panel does not allow this with the client key."
		if detail != "" {
			e.Message += " It says: " + detail
		}
	case code == http.StatusTooManyRequests:
		e.Message = "The old panel keeps asking to slow down. Try again in a few minutes."
	default:
		e.Message = fmt.Sprintf("The old panel answered %s.", res.Status)
		if detail != "" {
			e.Message = "The old panel reports a problem: " + detail
		}
	}
	return e
}

// unreachable explains a failed connection without the address that was used,
// which may contain a token.
func unreachable(who string, err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	why := "could not be reached"
	var dns *net.DNSError
	switch {
	case errors.Is(err, netguard.ErrPrivate):
		why += ": its address is private. That is only allowed for the address you entered, and for the nodes of a panel that has a private address too"
	case errors.Is(err, errLinkLocal):
		why += ": its address is not one a panel can have"
	case errors.As(err, &dns):
		why += ": no such host"
	case errors.Is(err, platform.ErrRefused):
		why += ": nothing listens there"
	case errors.Is(err, context.DeadlineExceeded):
		why = "did not answer in time"
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF), errors.Is(err, platform.ErrReset):
		why = "closed the connection too early"
	case strings.Contains(err.Error(), "tls:"), strings.Contains(err.Error(), "x509:"):
		why += ": its certificate is not valid"
	}
	return &remoteError{0, who + " " + why + "."}
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "?")), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
