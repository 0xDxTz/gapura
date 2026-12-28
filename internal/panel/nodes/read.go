package nodes

import (
	"context"
	"io"
	"net/http"
)

// Read returns the first limit bytes of what the node answers to a GET.
func (c *Client) Read(ctx context.Context, path string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://node"+path, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, c.offline(ctx, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, c.failure(res)
	}
	return io.ReadAll(io.LimitReader(res.Body, limit))
}
