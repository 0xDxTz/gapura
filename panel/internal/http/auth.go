package http

import (
	"fmt"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"

	"github.com/0xDxTz/game-panel/panel/internal/store"
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// registerHandler creates the first (and only bootstrap-created) admin user.
// Once at least one user exists, this endpoint refuses further registrations —
// use a future admin-invite flow instead of leaving open self-signup.
func registerHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		n, err := s.CountUsers()
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		if n > 0 {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "registration closed: an admin already exists"})
		}

		var creds credentials
		if err := c.BodyParser(&creds); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
		}
		if creds.Email == "" || len(creds.Password) < 8 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "email required, password min 8 chars"})
		}

		hash, err := bcrypt.GenerateFromPassword([]byte(creds.Password), bcrypt.DefaultCost)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}

		// The bootstrap user is always admin — there's no one else yet to
		// have assigned it a lesser role.
		user, err := s.CreateUser(creds.Email, string(hash), store.RoleAdmin)
		if err != nil {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": user.ID, "email": user.Email, "role": user.Role})
	}
}

type inviteRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

// inviteUserHandler lets an admin create additional users with a chosen
// role. Unlike registerHandler this has no bootstrap-only restriction —
// it's gated by requireRole(RoleAdmin) at the route instead.
func inviteUserHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var req inviteRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
		}
		if req.Email == "" || len(req.Password) < 8 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "email required, password min 8 chars"})
		}

		role := store.Role(req.Role)
		switch role {
		case store.RoleAdmin, store.RoleOperator, store.RoleViewer:
		default:
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "role must be admin, operator, or viewer"})
		}

		hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}

		user, err := s.CreateUser(req.Email, string(hash), role)
		if err != nil {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": user.ID, "email": user.Email, "role": user.Role})
	}
}

func loginHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var creds credentials
		if err := c.BodyParser(&creds); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
		}

		userID, hash, err := s.GetUserByEmail(creds.Email)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid email or password"})
		}
		if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(creds.Password)); err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid email or password"})
		}

		token, err := generateToken()
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		if err := s.CreateSession(token, userID); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}

		return c.JSON(fiber.Map{"token": token})
	}
}

func logoutHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		token := bearerToken(c)
		if token == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "missing token"})
		}
		if err := s.DeleteSession(token); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		return c.JSON(fiber.Map{"status": "ok"})
	}
}

// meHandler tells the frontend who the current session belongs to, so the
// UI can show/hide role-gated nav (e.g. Users, Plugins) without guessing
// from a locally-cached role that could go stale after an admin change.
func meHandler() fiber.Handler {
	return func(c *fiber.Ctx) error {
		user := c.Locals("user").(store.User)
		return c.JSON(fiber.Map{"id": user.ID, "email": user.Email, "role": user.Role})
	}
}

func listUsersHandler(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		users, err := s.ListUsers()
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		return c.JSON(users)
	}
}

func requireAuth(s *store.Store) fiber.Handler {
	return func(c *fiber.Ctx) error {
		token := bearerToken(c)
		if token == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "missing bearer token"})
		}
		user, err := s.GetSessionUser(token)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid or expired session"})
		}
		c.Locals("user", user)
		return c.Next()
	}
}

// requireRole must run after requireAuth has populated c.Locals("user").
func requireRole(minRole store.Role) fiber.Handler {
	return func(c *fiber.Ctx) error {
		user, ok := c.Locals("user").(store.User)
		if !ok {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "missing bearer token"})
		}
		if user.Role.Level() < minRole.Level() {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": fmt.Sprintf("requires %s role or higher", minRole)})
		}
		return c.Next()
	}
}

func bearerToken(c *fiber.Ctx) string {
	h := c.Get("Authorization")
	const prefix = "Bearer "
	if len(h) > len(prefix) && h[:len(prefix)] == prefix {
		return h[len(prefix):]
	}
	return ""
}
