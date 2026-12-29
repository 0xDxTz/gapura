package servers

import "github.com/0xDxTz/gapura/internal/api"

// Publish sends a frame of another package to everybody who has the server
// that it names open.
func (s *Service) Publish(f api.Frame) { s.hub.server(f) }
