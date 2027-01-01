package node

import (
	"net/http"
	"time"

	"github.com/0xDxTz/gapura/internal/node/files"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

// hasRun tells whether the game was ever started. Called with s.mu held.
func (s *server) hasRun() bool {
	return s.saved.Started != nil || s.saved.Ran || s.saved.GameVersion != ""
}

func worldState(s *server, w http.ResponseWriter, _ *http.Request) error {
	s.mu.Lock()
	out := nodeapi.WorldState{Import: s.saved.World, Started: s.hasRun()}
	if at := s.saved.Created; !at.IsZero() {
		out.KnownMS = time.Since(at).Milliseconds()
	}
	s.mu.Unlock()
	volume.JSON(w, http.StatusOK, out)
	return nil
}

// putWorld puts the world of ?import= in place and remembers that it did, so
// that the panel can ask after either of the two was interrupted.
func (n *Node) putWorld(s *server, w http.ResponseWriter, r *http.Request) error {
	vol, err := n.Volume(s.id)
	if err != nil {
		return err
	}
	if err := files.PutWorld(r.Context(), vol, r.Body); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.retired {
		return volume.ErrNotFound
	}
	s.saved.World = r.FormValue("import")
	s.disk.expire()
	if err := s.save(); err != nil {
		return err
	}
	volume.JSON(w, http.StatusOK, struct{}{})
	return nil
}
