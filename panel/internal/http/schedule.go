package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gofiber/fiber/v2"

	"github.com/0xDxTz/game-panel/panel/internal/events"
	"github.com/0xDxTz/game-panel/panel/internal/store"
)

// nodeHeartbeatFreshnessSeconds bounds how stale a node's last heartbeat can
// be for the scheduler to still consider it healthy.
const nodeHeartbeatFreshnessSeconds = 60

// scheduleServerHandler is the node-agnostic counterpart to
// createServerHandler: instead of the caller naming a node in the path, the
// panel picks the healthiest node with enough free capacity.
func scheduleServerHandler(s *store.Store, disp *events.Dispatcher) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var req createServerRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
		}
		if req.ID == "" || req.Name == "" || len(req.Command) == 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "id, name and command required"})
		}

		nodeID, address, token, err := s.PickSchedulableNode(nodeHeartbeatFreshnessSeconds)
		if err != nil {
			if err == store.ErrNoSchedulableNode {
				return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": err.Error()})
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}

		body, _ := json.Marshal(req)
		cmdJSON, _ := json.Marshal(req.Command)
		nodeIDStr := strconv.FormatInt(nodeID, 10)
		if err := s.SaveServerCatalog(nodeIDStr, req.ID, req.Name, string(cmdJSON), req.WorkDir, req.MemoryMB); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}

		c.Set("X-Scheduled-Node-Id", nodeIDStr)
		status, ferr := proxyToAgentAt(address, token, c, http.MethodPost, "/servers", body)
		if status < 300 {
			disp.Emit("server.created", fiber.Map{"node_id": nodeID, "server_id": req.ID, "name": req.Name, "scheduled": true})
		}
		return ferr
	}
}
