package status

import (
	"fmt"
	"net/http"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
)

// Preview is what a chat shows for a link to the public page of slug; ok is
// false when there is nothing to tell. Such programs run no scripts, so the
// panel has to write it into the page.
func (s *Service) Preview(r *http.Request, slug string) (p api.PublicStatus, text string, ok bool) {
	if !s.limit.allow(httpx.ClientIP(r), s.now()) {
		return p, "", false
	}
	p, err := s.get(r.Context(), slug)
	if err != nil {
		return p, "", false
	}
	text = map[string]string{"online": "Online", "starting": "Starting", "sleeping": "Asleep, wakes when you join"}[p.State]
	if text == "" {
		text = "Offline"
	}
	if p.Players != nil {
		text += fmt.Sprintf(", %d of %d players", p.Players.Online, p.Players.Max)
	}
	return p, text + "\n" + p.Address, true
}
