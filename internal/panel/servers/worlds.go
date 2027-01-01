package servers

import (
	"context"
	"errors"
	"io"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/store"
)

// This file is what internal/panel/worlds needs to create a server around a
// world. The server is suspended from the moment it exists until WorldDone, so
// neither a person nor the node can start it without its world: the game would
// make a new one in its place. The flag is in the database and in the node's
// own copy of the settings, so it holds whatever breaks in between.

var errAwaitsWorld = httpx.Conflict("This server is still getting its world. Wait until that is done, or delete it.")

func (s *Service) awaitsWorld(id string) bool {
	_, ok := s.worlds.Load(id)
	return ok
}

// CheckNew tells what is wrong with a request to create a server, without
// creating it.
func (s *Service) CheckNew(ctx context.Context, a core.Actor, req api.CreateServerRequest) error {
	_, err := s.draft(ctx, a, req)
	return err
}

// CreateForWorld creates a server like a person does, except that it cannot
// start. note is called with its id before it exists.
func (s *Service) CreateForWorld(ctx context.Context, a core.Actor, req api.CreateServerRequest, note func(id string) error) error {
	d, err := s.draft(ctx, a, req)
	if err != nil {
		return err
	}
	if err := note(d.ID); err != nil {
		return err
	}
	d.Suspended = true
	s.AwaitWorld(d.ID)
	if err := s.build(ctx, a, d, false); err != nil {
		if _, gone := s.Store.GetServer(context.WithoutCancel(ctx), d.ID, ""); errors.Is(gone, store.ErrNotFound) {
			s.worlds.Delete(d.ID)
		}
		return err
	}
	return nil
}

// AwaitWorld is also for servers that an earlier run of the panel left behind.
func (s *Service) AwaitWorld(id string) { s.worlds.Store(id, true) }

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

// WorldDone lets the server be started.
func (s *Service) WorldDone(ctx context.Context, id string) error {
	srv, err := s.Store.UpdateServer(ctx, id, nil, store.Place{Admin: true, Overcommit: true}, func(srv *store.Server) error {
		srv.Suspended = false
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		return httpx.NotFound("Server")
	}
	if err != nil {
		return err
	}
	s.worlds.Delete(id)
	// The server is complete. A node that does not hear it now does when it connects again.
	err = s.apply(context.WithoutCancel(ctx), srv, false)
	s.hub.created(s, id) // pages that are open read it again
	return err
}

// DropWithoutWorld deletes a server that did not get its world. One that is
// complete stays, and done says so.
func (s *Service) DropWithoutWorld(ctx context.Context, a core.Actor, id string) (done bool, err error) {
	srv, err := s.Store.GetServer(ctx, id, "")
	if errors.Is(err, store.ErrNotFound) {
		s.worlds.Delete(id)
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !srv.Suspended {
		s.worlds.Delete(id)
		return true, nil
	}
	if err := s.erase(ctx, a, srv); err != nil && !nodes.IsOffline(err) {
		return false, err
	}
	s.worlds.Delete(id)
	return false, nil
}
