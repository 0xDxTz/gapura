package http

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/gofiber/fiber/v2"

	"github.com/0xDxTz/game-panel/panel/internal/events"
	"github.com/0xDxTz/game-panel/panel/internal/store"
)

type Node struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Address         string `json:"address"`
	CapacityMB      int    `json:"capacity_mb,omitempty"`
	LastHeartbeatAt string `json:"last_heartbeat_at,omitempty"`
}

type registerNodeRequest struct {
	Name       string `json:"name"`
	Address    string `json:"address"`
	CapacityMB int    `json:"capacity_mb,omitempty"`
}

type registerNodeResponse struct {
	Node
	Token string `json:"token"`
}

func listNodesHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		rows, err := s.DB.Query(`SELECT id, name, address, capacity_mb, COALESCE(last_heartbeat_at, '') FROM nodes ORDER BY id`)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		defer rows.Close()

		nodes := []Node{}
		for rows.Next() {
			var n Node
			if err := rows.Scan(&n.ID, &n.Name, &n.Address, &n.CapacityMB, &n.LastHeartbeatAt); err != nil {
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
			}
			nodes = append(nodes, n)
		}
		return c.JSON(nodes)
	}
}

func registerNodeHandler(s *store.Store, disp *events.Dispatcher) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var req registerNodeRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
		}
		if req.Name == "" || req.Address == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name and address required"})
		}

		token, err := generateToken()
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}

		res, err := s.DB.Exec(`INSERT INTO nodes (name, address, token, capacity_mb) VALUES (?, ?, ?, ?)`, req.Name, req.Address, token, req.CapacityMB)
		if err != nil {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
		}
		id, _ := res.LastInsertId()

		disp.Emit("node.registered", fiber.Map{"id": id, "name": req.Name, "address": req.Address})

		return c.Status(fiber.StatusCreated).JSON(registerNodeResponse{
			Node:  Node{ID: id, Name: req.Name, Address: req.Address, CapacityMB: req.CapacityMB},
			Token: token,
		})
	}
}

func heartbeatNodeHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id := c.Params("id")
		token := c.Get("X-Node-Token")
		if token == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "missing token"})
		}

		res, err := s.DB.Exec(
			`UPDATE nodes SET last_heartbeat_at = CURRENT_TIMESTAMP WHERE id = ? AND token = ?`,
			id, token,
		)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid node id or token"})
		}
		return c.JSON(fiber.Map{"status": "ok"})
	}
}

func generateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
