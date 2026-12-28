package nodes

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
)

// Send streams body to the node and decodes its JSON answer into out.
func (c *Client) Send(ctx context.Context, method, path string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, "http://node"+path, body)
	if err != nil {
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return c.offline(ctx, err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return c.failure(res)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(out); err != nil {
		return err
	}
	tidy(out)
	return nil
}
