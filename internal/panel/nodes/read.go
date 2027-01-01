package nodes

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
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

// ErrNoParts is the answer for an empty file and for a folder.
var ErrNoParts = errors.New("the node has no parts of this to read")

// Part fills b with what a file on the node holds from off on, and returns the
// size of the whole file.
func (c *Client) Part(ctx context.Context, path string, b []byte, off int64) (size int64, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://node"+path, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, off+int64(len(b))-1))
	res, err := c.http.Do(req)
	if err != nil {
		return 0, c.offline(ctx, err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return 0, c.failure(res)
	}
	_, total, _ := strings.Cut(res.Header.Get("Content-Range"), "/")
	if size, err = strconv.ParseInt(total, 10, 64); err != nil || res.StatusCode != http.StatusPartialContent {
		return 0, ErrNoParts
	}
	if _, err := io.ReadFull(res.Body, b); err != nil {
		return 0, c.offline(ctx, err)
	}
	return size, nil
}
