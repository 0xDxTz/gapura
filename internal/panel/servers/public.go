package servers

import (
	"strconv"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/store"
)

// Describe adds what the panel knows about a server right now. It checks no
// permission: the caller decides what of it anyone may see.
//
// The address is the one an admin entered. What only the router told is the
// address of somebody's home, and nobody agreed to put that on a public page.
// The server's own address was entered for players, so it may be there.
func (s *Service) Describe(srv store.Server) (api.Server, error) {
	out, err := s.server(srv, []string{})
	if len(srv.Ports) > 0 && !srv.Relay && srv.PublicAddress == "" { // the address of a relay hides the home, so that one is fine
		out.Address = nodes.Address(srv.PublicHost, strconv.Itoa(srv.Ports[0].Port))
	}
	return out, err
}
