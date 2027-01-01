package servers

import (
	"context"
	"errors"
	"io"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/store"
)

// This file is what internal/panel/worlds needs to create a server around a
// world. From the moment it exists until WorldDone the server carries the id of
// its import, and is suspended: nobody, an admin included, can start it without
// its world, or the game would make a new one in its place. Both are in the
// database, and the suspension in the node's own copy of the settings, so they
// hold whatever breaks in between. Anybody who may delete it still can.

var errAwaitsWorld = httpx.Conflict("This server is still getting its world. Wait until that is done, or delete it.")

func awaitsWorld(srv store.Server) bool { return srv.WorldImport != "" }

// CheckNew tells what is wrong with a request to create a server, without
// creating it.
func (s *Service) CheckNew(ctx context.Context, a core.Actor, req api.CreateServerRequest) error {
	_, err := s.draft(ctx, a, req)
	return err
}

// CreateForWorld creates a server like a person does, except that it waits for
// the world of this import. note is called with its id before it exists.
func (s *Service) CreateForWorld(ctx context.Context, a core.Actor, req api.CreateServerRequest, importID string, note func(id string) error) error {
	d, err := s.draft(ctx, a, req)
	if err != nil {
		return err
	}
	if err := note(d.ID); err != nil {
		return err
	}
	d.WorldImport = importID
	return s.build(ctx, a, d, false)
}

// PutWorld streams a tar.gz with the folders of a world to the server. All of
// them appear at once or none does.
func (s *Service) PutWorld(ctx context.Context, id string, archive io.Reader) error {
	c, err := s.nodeOf(ctx, id)
	if err != nil {
		return err
	}
	var out struct{}
	err = c.Send(ctx, "POST", nodePath(id)+"/files/world", archive, &out)
	if isNotFound(err) {
		return httpx.Conflict("The node of this server is too old to take a world. Update it first.")
	}
	return err
}

// WorldDone lets the server be started. In one transaction it stops being the
// business of the import.
func (s *Service) WorldDone(ctx context.Context, id, importID string) error {
	srv, err := s.Store.UpdateServer(ctx, id, nil, store.Place{Admin: true, Overcommit: true}, func(srv *store.Server) error {
		if importID == "" || srv.WorldImport != importID {
			return store.ErrNotFound
		}
		srv.WorldImport, srv.Suspended = "", false
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		return httpx.NotFound("Server")
	}
	if err != nil {
		return err
	}
	// The server is complete. A node that does not hear it now does when it connects again.
	err = s.apply(context.WithoutCancel(ctx), srv, false)
	s.hub.created(s, id) // pages that are open read it again
	return err
}

// DropWithoutWorld deletes the server of an import that did not get its world.
// The mark on the server decides, not that it is suspended, which an admin may
// have done to a complete one. Then it stays, and done says so.
func (s *Service) DropWithoutWorld(ctx context.Context, a core.Actor, id, importID string) (done bool, err error) {
	srv, err := s.Store.GetServer(ctx, id, "")
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if importID == "" || srv.WorldImport != importID {
		return srv.WorldImport == "", nil
	}
	return false, s.erase(ctx, a, srv)
}
