package nodes

import (
	"context"
	"io"
	"net/http"
	"sync"

	"github.com/0xDxTz/game-panel/internal/panel/httpx"
)

// CopyTo streams what one node answers on from as the body of a request to
// another node. Nothing is kept here but a small buffer. progress hears of
// every piece, and of the end with n = 0.
func (c *Client) CopyTo(ctx context.Context, from string, other *Client, method, to, contentType string, progress func(n int)) error {
	get, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://node"+from, nil)
	if err != nil {
		return err
	}
	src, err := c.http.Do(get)
	if err != nil {
		return c.offline(ctx, err)
	}
	defer src.Body.Close()
	if src.StatusCode != http.StatusOK {
		return c.failure(src)
	}
	body := &counted{r: src.Body, progress: progress}
	put, err := http.NewRequestWithContext(ctx, method, "http://node"+to, body)
	if err != nil {
		return err
	}
	put.ContentLength = src.ContentLength
	put.Header.Set("Content-Type", contentType)
	res, err := other.http.Do(put)
	if lost := body.failed(); lost != nil { // whatever the other node says, this is the reason
		if err == nil {
			res.Body.Close()
		}
		return c.offline(ctx, lost)
	}
	if err != nil {
		return other.offline(ctx, err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return other.failure(res)
	}
	return nil
}

// Name is how the node is called.
func (c *Client) Name() string { return c.name }

// Offline is the error to show when this node disconnected.
func (c *Client) Offline() error { return httpx.NodeOffline(c.name) }

type counted struct {
	r        io.Reader
	progress func(int)

	mu  sync.Mutex
	err error
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.progress(n)
	}
	if err == io.EOF {
		c.progress(0)
	} else if err != nil {
		c.mu.Lock()
		c.err = err
		c.mu.Unlock()
	}
	return n, err
}

func (c *counted) failed() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}
