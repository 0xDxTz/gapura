package http

import (
	"io/fs"
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/filesystem"

	"github.com/0xDxTz/game-panel/panel/internal/events"
	"github.com/0xDxTz/game-panel/panel/internal/store"
	"github.com/0xDxTz/game-panel/panel/internal/web"
)

func New(s *store.Store, disp *events.Dispatcher) *fiber.App {
	app := fiber.New(fiber.Config{
		AppName: "game-panel",
		// fasthttp's default 4MB body limit is fine for JSON but rejects any
		// real file upload (server zips, worlds, plugin jars run well past
		// that) before the handler even sees the request.
		BodyLimit: 1 << 30, // 1GB
	})

	app.Get("/health", func(c *fiber.Ctx) error {
		if err := s.DB.Ping(); err != nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"status": "unhealthy",
				"error":  err.Error(),
			})
		}
		return c.JSON(fiber.Map{"status": "ok"})
	})

	auth := app.Group("/api/v1/auth")
	auth.Post("/register", registerHandler(s))
	auth.Post("/login", loginHandler(s))
	auth.Post("/logout", logoutHandler(s))
	auth.Get("/me", requireAuth(s), meHandler())
	auth.Get("/users", requireAuth(s), requireRole(store.RoleAdmin), listUsersHandler(s))
	auth.Post("/users", requireAuth(s), requireRole(store.RoleAdmin), inviteUserHandler(s))

	plugins := app.Group("/api/v1/plugins", requireAuth(s), requireRole(store.RoleAdmin))
	plugins.Post("/", createPluginHandler(s))
	plugins.Get("/", listPluginsHandler(s))
	plugins.Delete("/:id", deletePluginHandler(s))

	// Agents authenticate with their own node token, not a user session —
	// keep heartbeat out of the user-auth-gated group below.
	app.Post("/api/v1/nodes/:id/heartbeat", heartbeatNodeHandler(s))

	app.Get("/api/v1/nodes/:id/servers/:serverId/console", consoleAuth(s), consoleHandler(s))

	// Mutation routes require operator role or higher; plain viewers can
	// only reach the GET routes below (any authenticated user, all roles).
	op := requireRole(store.RoleOperator)

	// Node-agnostic create: the panel picks a healthy node with free
	// capacity instead of the caller naming one.
	app.Post("/api/v1/servers", requireAuth(s), op, scheduleServerHandler(s, disp))

	nodes := app.Group("/api/v1/nodes", requireAuth(s))
	nodes.Get("/", listNodesHandler(s))
	nodes.Post("/", op, registerNodeHandler(s, disp))

	nodes.Post("/:id/servers", op, createServerHandler(s, disp))
	nodes.Get("/:id/servers", listServersHandler(s))

	// GET routes that continue past :serverId with more path segments must be
	// registered before the :serverId leaf route below — Fiber's router
	// matched a shorter wildcard leaf ahead of a longer, more specific route
	// sharing its prefix when the leaf was registered first (see the console
	// route fix in the previous commit for the same bug).
	nodes.Get("/:id/servers/:serverId/files", listFilesHandler(s))
	nodes.Get("/:id/servers/:serverId/files/content", readFileHandler(s))
	nodes.Get("/:id/servers/:serverId", getServerHandler(s))

	nodes.Post("/:id/servers/:serverId/start", op, startServerHandler(s, disp))
	nodes.Post("/:id/servers/:serverId/stop", op, stopServerHandler(s, disp))
	nodes.Post("/:id/servers/:serverId/restart", op, restartServerHandler(s, disp))
	nodes.Put("/:id/servers/:serverId/files/content", op, writeFileHandler(s))
	nodes.Delete("/:id/servers/:serverId/files", op, deleteFileHandler(s))
	nodes.Post("/:id/servers/:serverId/files/mkdir", op, mkdirFileHandler(s))
	nodes.Post("/:id/servers/:serverId/files/unzip", op, unzipFileHandler(s))

	// Static web UI, embedded in the binary — no separate build step or
	// asset directory to deploy alongside the panel. Registered last so it
	// only catches requests the API routes above didn't claim.
	uiFS, err := fs.Sub(web.FS, "static")
	if err != nil {
		panic(err)
	}
	app.Use("/", filesystem.New(filesystem.Config{
		Root:   http.FS(uiFS),
		Index:  "index.html",
		Browse: false,
	}))

	return app
}
