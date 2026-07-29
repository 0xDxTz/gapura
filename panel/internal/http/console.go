package http

import (
	"fmt"
	"net/http"

	"github.com/gofiber/fiber/v2"
	fiberws "github.com/gofiber/websocket/v2"
	"github.com/gorilla/websocket"

	"github.com/0xDxTz/game-panel/panel/internal/store"
)

// consoleAuth allows the session token via query param (?token=) since
// browsers can't set custom headers on a WebSocket handshake, falling back
// to the Authorization header for non-browser callers.
func consoleAuth(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		token := bearerToken(c)
		if token == "" {
			token = c.Query("token")
		}
		if token == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "missing token"})
		}
		if _, err := s.GetSessionUser(token); err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid session"})
		}
		if fiberws.IsWebSocketUpgrade(c) {
			return c.Next()
		}
		return fiber.ErrUpgradeRequired
	}
}

// consoleHandler relays the agent's console/log WebSocket stream to the
// browser: dial the agent with the node's token, pipe messages through.
func consoleHandler(s *store.Store) fiber.Handler {
	return fiberws.New(func(c *fiberws.Conn) {
		defer c.Close()

		nodeID := c.Params("id")
		serverID := c.Params("serverId")

		address, nodeToken, err := s.GetNodeAgent(nodeID)
		if err != nil {
			_ = c.WriteMessage(websocket.TextMessage, []byte("error: "+err.Error()))
			return
		}

		agentURL := fmt.Sprintf("ws://%s/servers/%s/console", address, serverID)
		header := http.Header{}
		header.Set("X-Node-Token", nodeToken)

		agentConn, resp, err := websocket.DefaultDialer.Dial(agentURL, header)
		if err != nil {
			msg := "error: agent unreachable"
			if resp != nil {
				msg = fmt.Sprintf("error: agent returned %s", resp.Status)
			}
			_ = c.WriteMessage(websocket.TextMessage, []byte(msg))
			return
		}
		defer agentConn.Close()

		go func() {
			for {
				_, msg, err := agentConn.ReadMessage()
				if err != nil {
					return
				}
				if err := c.WriteMessage(websocket.TextMessage, msg); err != nil {
					return
				}
			}
		}()

		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	})
}
