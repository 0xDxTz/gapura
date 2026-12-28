package servers

import (
	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

// Describe adds what the panel knows about a server right now. It checks no
// permission: the caller decides what of it anyone may see.
func (s *Service) Describe(srv store.Server) (api.Server, error) { return s.server(srv, []string{}) }
