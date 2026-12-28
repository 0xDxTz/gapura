package tunnel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"
)

// Path is where the panel accepts nodes.
const Path = "/api/node/tunnel"

// Options configure the node's end.
type Options struct {
	Panel     string // base URL of the panel, http(s)://
	Token     string
	Insecure  bool // allow plain http to a public address
	Handler   http.Handler
	Log       *slog.Logger
	UserAgent string
}

const maxBackoff = 30 * time.Second

// Run keeps a connection to the panel until ctx ends. It only returns early
// when the options can never work.
func Run(ctx context.Context, o Options) error {
	u, client, err := o.client()
	if err != nil {
		return err
	}
	backoff := time.Second
	for {
		start := time.Now()
		err := o.serveOnce(ctx, u, client)
		if ctx.Err() != nil {
			return nil
		}
		if time.Since(start) > time.Minute {
			backoff = time.Second
		}
		// Full jitter, so that nodes do not all come back at once after a panel restart.
		wait := backoff/2 + rand.N(backoff)
		o.Log.Warn("not connected to the panel", "err", err, "retry_in", wait.Round(time.Millisecond))
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func (o Options) client() (string, *http.Client, error) {
	u, err := url.Parse(strings.TrimRight(o.Panel, "/"))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", nil, fmt.Errorf("panel URL %q must look like https://panel.example.com", o.Panel)
	}
	if o.Token == "" {
		return "", nil, errors.New("a node token is required")
	}
	u.Path += Path
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	t := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         dialer.DialContext,
		TLSHandshakeTimeout: 15 * time.Second,
	}
	if u.Scheme == "http" && !o.Insecure {
		// Checked on the address actually dialled, whatever DNS says.
		t.Proxy = nil
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			if !private(ap.Addr()) {
				return fmt.Errorf("refusing to send the node token over plain http to %s; use https, or --insecure if you accept that others can read it", ap.Addr())
			}
			return nil
		}
	}
	return u.String(), &http.Client{
		Transport: t,
		// Following a redirect could hand the token to someone else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, nil
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10") // also Tailscale

func private(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || cgnat.Contains(a)
}

func (o Options) serveOnce(ctx context.Context, u string, client *http.Client) error {
	dialCtx, cancel := context.WithTimeout(ctx, deadAfter)
	defer cancel()
	ws, res, err := websocket.Dial(dialCtx, u, &websocket.DialOptions{
		HTTPClient: client,
		HTTPHeader: http.Header{"Authorization": {"Bearer " + o.Token}, "User-Agent": {o.UserAgent}},
	})
	if err != nil {
		if res != nil {
			switch {
			case res.StatusCode == http.StatusUnauthorized:
				return errors.New("the panel does not know this token; create a new one under Nodes")
			case res.StatusCode >= 300 && res.StatusCode < 400:
				return fmt.Errorf("the panel redirects to %s; use that address", res.Header.Get("Location"))
			}
		}
		return err
	}
	s, err := newSession(ws, yamux.Server)
	if err != nil {
		return err
	}
	defer s.Close()
	defer context.AfterFunc(ctx, func() { s.Close() })()
	o.Log.Info("connected to the panel", "url", o.Panel)
	srv := newServer(o.Handler)
	defer srv.Close()
	srv.Serve(s) //nolint:errcheck // reports only that the session ended
	return errors.New("connection to the panel lost")
}
