package servers

import (
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
)

// filePath forwards only the query parameters the node knows. The node, not
// the panel, makes sure that a path stays inside the server.
func filePath(c call, suffix string, keys ...string) string {
	q := url.Values{}
	for _, k := range keys {
		if v := c.URL.Query().Get(k); v != "" {
			q.Set(k, v)
		}
	}
	return nodePath(c.srv.ID) + "/files" + suffix + "?" + q.Encode()
}

func (s *Service) proxy(w http.ResponseWriter, c call, path string, header http.Header, onOK func()) error {
	n, err := s.Nodes.Client(c.srv.NodeID, c.srv.NodeName)
	if err != nil {
		return err
	}
	return n.Proxy(w, c.Request, path, header, onOK)
}

func (s *Service) files(w http.ResponseWriter, c call) error {
	return s.proxy(w, c, filePath(c, "", "path"), nil, nil)
}

func (s *Service) readFile(w http.ResponseWriter, c call) error {
	return s.proxy(w, c, filePath(c, "/content", "path", "download"), nil, func() {
		if q := c.URL.Query(); q.Get("download") == "1" && c.Header.Get("Range") == "" {
			s.record1(c, "file.download", map[string]any{"path": q.Get("path")})
		}
	})
}

func (s *Service) writeFile(w http.ResponseWriter, c call) error {
	// Big files on slow lines take longer than the panel waits for other bodies.
	http.NewResponseController(w).SetReadDeadline(time.Time{}) //nolint:errcheck // where there is none, none was set
	return s.proxy(w, c, filePath(c, "/content", "path"), nil, func() {
		s.record1(c, "file.write", map[string]any{"path": c.URL.Query().Get("path")})
	})
}

var fileOps = []string{"mkdir", "rename", "copy", "delete", "compress", "extract", "chmod"}

func (s *Service) fileOp(w http.ResponseWriter, c call) error {
	var op api.FileOp
	if err := httpx.Decode(c.Request, &op); err != nil {
		return err
	}
	if !slices.Contains(fileOps, op.Op) {
		return httpx.Invalid("Unknown file operation.", map[string]string{"op": "Unknown operation."})
	}
	n, err := s.Nodes.Client(c.srv.NodeID, c.srv.NodeName)
	if err != nil {
		return err
	}
	// No timeout: compressing a large world takes as long as it takes. It ends
	// with the request.
	if err := n.Do(c.Context(), "POST", nodePath(c.srv.ID)+"/files/ops", op, nil); err != nil {
		return err
	}
	data := map[string]any{}
	for k, v := range map[string]string{"path": op.Path, "to": op.To, "mode": op.Mode} {
		if v != "" {
			data[k] = v
		}
	}
	if len(op.Paths) > 0 {
		data["paths"] = op.Paths
	}
	s.record1(c, "file."+op.Op, data)
	return httpx.NoContent(w)
}
