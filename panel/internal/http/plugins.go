package http

import (
	"github.com/gofiber/fiber/v2"

	"github.com/0xDxTz/game-panel/panel/internal/store"
)

type createPluginRequest struct {
	Name       string   `json:"name"`
	WebhookURL string   `json:"webhook_url"`
	Events     []string `json:"events"`
}

// Known event types a plugin can subscribe to, plus "*" for everything.
var knownEvents = map[string]bool{
	"*":               true,
	"node.registered": true,
	"server.created":  true,
	"server.started":  true,
	"server.stopped":  true,
}

func createPluginHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var req createPluginRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
		}
		if req.Name == "" || req.WebhookURL == "" || len(req.Events) == 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name, webhook_url and events required"})
		}
		for _, e := range req.Events {
			if !knownEvents[e] {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "unknown event: " + e})
			}
		}

		secret, err := generateToken()
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}

		p, err := s.CreatePlugin(req.Name, req.WebhookURL, secret, req.Events)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}

		// The signing secret is only ever returned here, at creation time —
		// list responses omit it so it can't leak through a later read.
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{
			"id": p.ID, "name": p.Name, "webhook_url": p.WebhookURL,
			"events": p.Events, "secret": secret,
		})
	}
}

func listPluginsHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		plugins, err := s.ListPlugins()
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		return c.JSON(plugins)
	}
}

func deletePluginHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if err := s.DeletePlugin(c.Params("id")); err != nil {
			if err == store.ErrPluginNotFound {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		return c.JSON(fiber.Map{"status": "ok"})
	}
}
