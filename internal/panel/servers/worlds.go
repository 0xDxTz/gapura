package servers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"slices"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/store"
)

// This file is what internal/panel/worlds needs to create a server around a
// world. From the moment it exists until WorldDone the server carries the id of
// its import, and is suspended: nobody can start it without its world, or the
// game would make a new one in its place. Both are in the database, and in the
// node's own copy of the settings, so they hold whatever breaks in between.
//
// A panel that was restored from a backup may carry the mark of an import that
// ended long ago, on a server that people play on. So the node is asked what it
// knows, a server is only ever deleted when that leaves no doubt, and an admin
// can release one that no import here owns.

var (
	errGetsWorld = httpx.Conflict("This server is still getting its world. Wait until that is done.")
	errLostWorld = httpx.Conflict("This server is locked, because the panel does not know whether its world arrived. That happens after the panel was restored from a backup. An admin can look at its files and release it.")
)

// changes are the permissions that a server without its world gives nobody.
var changes = []string{api.PermConsoleWrite, api.PermPower, api.PermFilesWrite, api.PermBackupsWrite, api.PermSchedulesWrite, api.PermDatabasesWrite, api.PermSettingsWrite}

func awaitsWorld(srv store.Server) bool { return srv.WorldImport != "" }

// OwnWorlds says how to find out whether an import is known to this panel.
func (s *Service) OwnWorlds(owned func(importID string) bool) { s.worldOwned = owned }

// getsWorld tells whether an import is at work on the server.
func (s *Service) getsWorld(srv store.Server) bool {
	return awaitsWorld(srv) && s.worldOwned != nil && s.worldOwned(srv.WorldImport)
}

func (s *Service) whyLocked(srv store.Server) error {
	if s.getsWorld(srv) {
		return errGetsWorld
	}
	return errLostWorld
}

// locked refuses changes to a server that waits for its world. It stands where
// every part of the panel asks for permissions.
func (s *Service) locked(a core.Actor, srv store.Server, perm string) error {
	if !awaitsWorld(srv) || !slices.Contains(changes, perm) {
		return nil
	}
	if perm == api.PermSettingsWrite && a.Admin && !s.getsWorld(srv) {
		return nil // to release it
	}
	return s.whyLocked(srv)
}

// forWorld is draft for a server that gets a world, which not every node can take.
func (s *Service) forWorld(ctx context.Context, a core.Actor, req api.CreateServerRequest) (draft, error) {
	d, err := s.draft(ctx, a, req)
	if err != nil {
		return d, err
	}
	list, err := s.Nodes.List(ctx)
	if err != nil {
		return d, err
	}
	d.place.Candidates = slices.DeleteFunc(d.place.Candidates, func(c store.Candidate) bool {
		return !slices.ContainsFunc(list, func(n api.Node) bool { return n.ID == c.NodeID && n.Info != nil && n.Info.Worlds })
	})
	if len(d.place.Candidates) == 0 {
		return d, errOldNode
	}
	return d, nil
}

var errOldNode = httpx.Conflict("The node is too old to take a world. Update it first.")

// CheckForWorld tells what is wrong with a request to create a server for a
// world, without creating it.
func (s *Service) CheckForWorld(ctx context.Context, a core.Actor, req api.CreateServerRequest) error {
	_, err := s.forWorld(ctx, a, req)
	return err
}

// CreateForWorld creates a server like a person does, except that it waits for
// the world of this import. note is called with its id before it exists.
func (s *Service) CreateForWorld(ctx context.Context, a core.Actor, req api.CreateServerRequest, importID string, note func(id string) error) error {
	d, err := s.forWorld(ctx, a, req)
	if err != nil {
		return err
	}
	if err := note(d.ID); err != nil {
		return err
	}
	d.WorldImport = importID
	return s.build(ctx, a, d, false)
}

// ErrWorldDeleted ends an import whose server somebody deleted.
var ErrWorldDeleted = httpx.Conflict("The new server was deleted meanwhile.")

// PutWorld streams a tar.gz with the folders of a world to the server. All of
// them appear at once or none does.
func (s *Service) PutWorld(ctx context.Context, id, importID string, archive io.Reader) error {
	c, err := s.nodeOf(ctx, id)
	if err == nil {
		var out struct{}
		err = c.Send(ctx, "POST", nodePath(id)+"/world?import="+url.QueryEscape(importID), archive, &out)
	}
	if err == nil {
		return nil
	}
	// The node lets go of a server a moment before the panel forgets it.
	for range 5 {
		if _, gone := s.Store.GetServer(ctx, id, ""); errors.Is(gone, store.ErrNotFound) {
			return ErrWorldDeleted
		}
		select {
		case <-time.After(200 * time.Millisecond):
		case <-ctx.Done():
			return err
		}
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
// It is for imports that this run of the panel made itself; what an earlier one
// left behind is for SettleWorld.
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

// How an interrupted import ended.
const (
	WorldGone  = "gone"  // there is no server of it, or not any more
	WorldReady = "ready" // the server has its world and is released
	WorldKept  = "kept"  // nobody can tell for certain; an admin decides
)

// freshWorld is how old the note of an import may be for its server to be
// deleted by itself. Its zip is there for as long, for another try.
const freshWorld = 24 * time.Hour

// SettleWorld finds out what became of an import that an earlier run of the
// panel began at that time. Its note and the mark on the server may come from a
// backup, so only the node is believed. An error means that it cannot be asked
// yet.
func (s *Service) SettleWorld(ctx context.Context, a core.Actor, id, importID string, began time.Time, may MayCreate) (string, error) {
	srv, err := s.Store.GetServer(ctx, id, "")
	switch {
	case errors.Is(err, store.ErrNotFound):
		return WorldGone, nil
	case err != nil:
		return "", err
	case srv.WorldImport == "":
		return WorldReady, nil
	case importID == "" || srv.WorldImport != importID:
		return WorldKept, nil
	}
	know, err := s.askWorld(ctx, srv)
	if err != nil {
		return "", err
	}
	// Whom the server belongs to counts as well as who asked for it: it is all
	// that SettleStrays knows, and the two must not contradict each other.
	release, err := releasable(ctx, srv, know, may, a, core.Actor{UserID: srv.OwnerID})
	if err != nil {
		return "", err
	}
	if release {
		return WorldReady, s.releaseWorld(ctx, srv)
	}
	// The node must have had the server before this panel came and told it: one
	// that hears of it only now knows nothing about its past. Before the install
	// began, no node had it at all.
	knew := know.KnownMS > 0 && time.Now().Add(-time.Duration(know.KnownMS)*time.Millisecond).Before(s.began) || srv.InstallError == interrupted
	age := time.Since(began)
	if know.Import == "" && knew && age > -time.Minute && age < freshWorld {
		slog.Info("deleting a server that did not get its world before the panel stopped", "server", id)
		return WorldGone, s.erase(ctx, a, srv)
	}
	slog.Warn("nobody can tell whether a server got its world; it stays locked until an admin releases it", "server", id)
	return WorldKept, nil
}

// SettleStrays releases servers with the mark of an import that this panel does
// not know, when their node knows that the world arrived. It never deletes one.
// later says that a node could not be asked yet.
func (s *Service) SettleStrays(ctx context.Context, may MayCreate) (later bool) {
	list, err := s.Store.ListServers(ctx, "", true)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("reading servers failed", "err", err)
		}
		return true
	}
	for _, srv := range list {
		if !awaitsWorld(srv) || s.getsWorld(srv) {
			continue
		}
		release := false
		know, err := s.askWorld(ctx, srv)
		if err == nil {
			release, err = releasable(ctx, srv, know, may, core.Actor{UserID: srv.OwnerID})
		}
		if err != nil {
			later = true
			continue
		}
		if release {
			if err := s.releaseWorld(ctx, srv); err != nil {
				slog.Error("releasing a server that has its world failed", "server", srv.ID, "err", err)
			}
		}
	}
	return later
}

// MayCreate tells whether somebody may create servers at this moment.
type MayCreate func(ctx context.Context, a core.Actor) (bool, error)

// releasable tells whether a server that waits for its world needs nobody's
// decision. One that ran was released before. One that has its world but never
// ran goes to people who may still have a new server.
func releasable(ctx context.Context, srv store.Server, know nodeapi.WorldState, may MayCreate, people ...core.Actor) (bool, error) {
	if know.Started {
		return true, nil
	}
	if know.Import != srv.WorldImport {
		return false, nil
	}
	for _, a := range people {
		if ok, err := may(ctx, a); ok || err != nil {
			return ok, err
		}
	}
	return false, nil
}

func (s *Service) releaseWorld(ctx context.Context, srv store.Server) error {
	err := s.WorldDone(ctx, srv.ID, srv.WorldImport)
	if now, rerr := s.Store.GetServer(ctx, srv.ID, ""); rerr != nil || awaitsWorld(now) {
		return errors.Join(err, rerr)
	}
	slog.Info("the node says that a server has its world, so it is released", "server", srv.ID)
	s.record(ctx, core.Actor{Name: "system"}, "server.unsuspend", srv, nil)
	return nil // the node hears the rest when it connects again
}

func (s *Service) askWorld(ctx context.Context, srv store.Server) (know nodeapi.WorldState, err error) {
	c, err := s.Nodes.Client(srv.NodeID, srv.NodeName)
	if err != nil {
		return know, err
	}
	return worldOn(ctx, c, srv.ID)
}

func worldOn(ctx context.Context, c *nodes.Client, id string) (know nodeapi.WorldState, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err = c.Do(ctx, "GET", nodePath(id)+"/world", nil, &know); isNotFound(err) {
		return nodeapi.WorldState{}, nil // an older node, or it has no such server: it knows nothing
	}
	return know, err
}
