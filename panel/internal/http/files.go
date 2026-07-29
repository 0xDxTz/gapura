package http

import (
	"net/http"

	"github.com/gofiber/fiber/v2"

	"github.com/0xDxTz/game-panel/panel/internal/store"
)

func listFilesHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		_, err := proxyToAgent(s, c, http.MethodGet, "/servers/"+c.Params("serverId")+"/files", nil)
		return err
	}
}

func readFileHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		_, err := proxyToAgent(s, c, http.MethodGet, "/servers/"+c.Params("serverId")+"/files/content", nil)
		return err
	}
}

func writeFileHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		_, err := proxyToAgent(s, c, http.MethodPut, "/servers/"+c.Params("serverId")+"/files/content", c.Body())
		return err
	}
}

func deleteFileHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		_, err := proxyToAgent(s, c, http.MethodDelete, "/servers/"+c.Params("serverId")+"/files", nil)
		return err
	}
}

func mkdirFileHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		_, err := proxyToAgent(s, c, http.MethodPost, "/servers/"+c.Params("serverId")+"/files/mkdir", nil)
		return err
	}
}

func unzipFileHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		_, err := proxyToAgent(s, c, http.MethodPost, "/servers/"+c.Params("serverId")+"/files/unzip", nil)
		return err
	}
}
