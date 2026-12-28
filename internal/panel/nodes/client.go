package nodes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httputil"
	"strings"

	"github.com/coder/websocket"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/tunnel"
)

// Client talks to the HTTP API of one connected node.
type Client struct {
	name string
	http http.Client
	done <-chan struct{}
}

func newClient(name string, c *tunnel.Conn) *Client {
	return &Client{name: name, http: http.Client{Transport: c.Transport()}, done: c.Done()}
}

// Done is closed when the node disconnects.
func (c *Client) Done() <-chan struct{} { return c.done }

// Do sends one JSON request; in and out may be nil.
func (c *Client) Do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://node"+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return c.offline(ctx, err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return c.failure(res)
	}
	if out == nil {
		io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10)) //nolint:errcheck // lets the stream be reused
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(out); err != nil {
		return err
	}
	tidy(out)
	return nil
}

func (c *Client) offline(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	return errors.Join(httpx.NodeOffline(c.name), err)
}

// failure passes on what the node says, except that its 5xx become a 502: the
// panel itself is fine.
func (c *Client) failure(res *http.Response) error {
	var e api.Error
	if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&e) != nil || e.Code == "" {
		e = api.Error{Code: "internal", Message: "The node answered " + res.Status + "."}
	}
	cut(&e.Message, maxText)
	status := res.StatusCode
	if status >= 500 || status < 400 {
		status = http.StatusBadGateway
		e.Message = "Node " + c.name + ": " + e.Message
	}
	return &httpx.Error{Status: status, Body: e}
}

// Stat returns size and entity tag of a file on the node.
func (c *Client) Stat(ctx context.Context, path string) (size int64, tag string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, "http://node"+path, nil)
	if err != nil {
		return 0, "", err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, "", c.offline(ctx, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, "", c.failure(res)
	}
	return max(res.ContentLength, 0), tidySum(strings.Trim(res.Header.Get("ETag"), `"`)), nil
}

// Dial opens a WebSocket on the node.
func (c *Client) Dial(ctx context.Context, path string) (*websocket.Conn, error) {
	ws, res, err := websocket.Dial(ctx, "ws://node"+path, &websocket.DialOptions{HTTPClient: &c.http})
	if err != nil {
		if res != nil && res.StatusCode != http.StatusSwitchingProtocols {
			return nil, c.failure(res)
		}
		return nil, c.offline(ctx, err)
	}
	return ws, nil
}

// Response headers that may pass from a node to a browser. A node must not be
// able to set cookies or redirect somebody on the panel's origin.
var passHeaders = []string{"Content-Type", "Content-Length", "Content-Disposition", "Content-Range", "Accept-Ranges", "Last-Modified", "ETag"}

// finalOnly hides the reverse proxy's hook for informational (1xx) answers from
// the transport. The proxy passes them on with all their headers and then
// empties the header map, which would take the panel's own headers, the
// sandbox policy among them, off the answer that follows.
type finalOnly struct{ http.RoundTripper }

func (t finalOnly) RoundTrip(r *http.Request) (*http.Response, error) {
	return t.RoundTripper.RoundTrip(r.WithContext(noValues{r.Context()}))
}

// noValues still ends when its parent does.
type noValues struct{ context.Context }

func (noValues) Value(any) any { return nil }

// Proxy streams a request to the node and its answer back. path includes the
// query, header replaces headers of the answer, and onOK runs when the node
// accepted, before the answer is sent.
func (c *Client) Proxy(w http.ResponseWriter, r *http.Request, path string, header http.Header, onOK func()) error {
	var failed error
	p := httputil.ReverseProxy{
		Transport:     finalOnly{c.http.Transport},
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			in := pr.In.Header
			pr.Out.Header = http.Header{} // cookies and API keys stay here
			for _, h := range []string{"Content-Type", "Range", "If-Range", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since-Ms"} {
				if v := in.Get(h); v != "" {
					pr.Out.Header.Set(h, v)
				}
			}
			u, query, _ := strings.Cut(path, "?")
			pr.Out.URL.Scheme, pr.Out.URL.Host = "http", "node"
			pr.Out.URL.Path, pr.Out.URL.RawPath, pr.Out.URL.RawQuery = u, "", query
			pr.Out.Host = "node"
		},
		ModifyResponse: func(res *http.Response) error {
			// Below 200 is only "switching protocols", which would hand the
			// browser's connection to the node.
			if res.StatusCode < 200 || (res.StatusCode >= 300 && res.StatusCode != http.StatusNotModified) {
				return c.failure(res)
			}
			h := http.Header{}
			for _, k := range passHeaders {
				if v := res.Header.Values(k); len(v) > 0 {
					h[k] = v
				}
			}
			maps.Copy(h, header)
			res.Header = h
			if onOK != nil {
				onOK()
			}
			return nil
		},
		ErrorHandler: func(_ http.ResponseWriter, _ *http.Request, err error) {
			var e *httpx.Error
			if failed = err; !errors.As(err, &e) {
				failed = c.offline(r.Context(), err)
			}
		},
	}
	p.ServeHTTP(w, r)
	return failed
}
