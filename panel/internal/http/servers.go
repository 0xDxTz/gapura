package http

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/0xDxTz/game-panel/panel/internal/store"
)

var agentClient = &http.Client{Timeout: 10 * time.Second}

type createServerRequest struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Command  []string          `json:"command"`
	WorkDir  string            `json:"workdir"`
	Env      map[string]string `json:"env,omitempty"`
	MemoryMB int               `json:"memory_mb,omitempty"`
}

// proxyToAgent forwards method+path to the node's agent API, using the
// node's stored token, and relays the agent's status code + body verbatim.
func proxyToAgent(s *store.Store, c *fiber.Ctx, method, path string, body []byte) error {
	nodeID := c.Params("id")
	address, token, err := s.GetNodeAgent(nodeID)
	if err != nil {
		if err == store.ErrNodeNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "node not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return proxyToAgentAt(address, token, c, method, path, body)
}

// proxyToAgentAt is proxyToAgent for callers that already resolved the
// target node (e.g. the scheduler, which picks a node instead of reading
// one from the path).
func proxyToAgentAt(address, token string, c *fiber.Ctx, method, path string, body []byte) error {
	url := fmt.Sprintf("http://%s%s", address, path)
	if rawQuery := string(c.Context().QueryArgs().QueryString()); rawQuery != "" {
		url += "?" + rawQuery
	}
	req, err := http.NewRequestWithContext(c.Context(), method, url, bytes.NewReader(body))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	req.Header.Set("X-Node-Token", token)
	ct := c.Get("Content-Type")
	if ct == "" {
		ct = "application/json"
	}
	req.Header.Set("Content-Type", ct)

	resp, err := agentClient.Do(req)
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"error": fmt.Sprintf("agent unreachable: %v", err)})
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"error": err.Error()})
	}
	c.Status(resp.StatusCode)
	if respCT := resp.Header.Get("Content-Type"); respCT != "" {
		c.Set("Content-Type", respCT)
	}
	return c.Send(respBody)
}

func createServerHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var req createServerRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
		}
		if req.ID == "" || req.Name == "" || len(req.Command) == 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "id, name and command required"})
		}

		body, _ := json.Marshal(req)
		nodeID := c.Params("id")

		cmdJSON, _ := json.Marshal(req.Command)
		if err := s.SaveServerCatalog(nodeID, req.ID, req.Name, string(cmdJSON), req.WorkDir, req.MemoryMB); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}

		return proxyToAgent(s, c, http.MethodPost, "/servers", body)
	}
}

func listServersHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return proxyToAgent(s, c, http.MethodGet, "/servers", nil)
	}
}

func getServerHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return proxyToAgent(s, c, http.MethodGet, "/servers/"+c.Params("serverId"), nil)
	}
}

func startServerHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return proxyToAgent(s, c, http.MethodPost, "/servers/"+c.Params("serverId")+"/start", nil)
	}
}

func stopServerHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return proxyToAgent(s, c, http.MethodPost, "/servers/"+c.Params("serverId")+"/stop", nil)
	}
}

func restartServerHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return proxyToAgent(s, c, http.MethodPost, "/servers/"+c.Params("serverId")+"/restart", nil)
	}
}
