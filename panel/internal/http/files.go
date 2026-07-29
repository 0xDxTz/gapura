package http

import (
	"net/http"

	"github.com/gofiber/fiber/v2"

	"github.com/0xDxTz/game-panel/panel/internal/store"
)

func listFilesHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return proxyToAgent(s, c, http.MethodGet, "/servers/"+c.Params("serverId")+"/files", nil)
	}
}

func readFileHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return proxyToAgent(s, c, http.MethodGet, "/servers/"+c.Params("serverId")+"/files/content", nil)
	}
}

func writeFileHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return proxyToAgent(s, c, http.MethodPut, "/servers/"+c.Params("serverId")+"/files/content", c.Body())
	}
}

func deleteFileHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return proxyToAgent(s, c, http.MethodDelete, "/servers/"+c.Params("serverId")+"/files", nil)
	}
}

func mkdirFileHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return proxyToAgent(s, c, http.MethodPost, "/servers/"+c.Params("serverId")+"/files/mkdir", nil)
	}
}
