package servers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/template"
)

// This file is what internal/panel/imports needs to bring a server over from
// another panel. Until MoveInDone the server is suspended, so nobody starts it
// while half of its files are there.

// MoveIn describes such a server. Its request must be valid already; Variables
// are kept as they are, because what worked there may not follow our rules.
type MoveIn struct {
	api.CreateServerRequest
	Template template.Template
	Start    string // "" = the template's
	// Prepared leaves out the install script: everything it would make comes
	// along with the files.
	Prepared bool
	// Version is the setting for the version of the game, when a world comes
	// along that a newer one would convert. Until MoveInDone nobody knows it.
	Version string
}

// CreateMoveIn saves the server and starts its installation. Ports that cannot
// be had are replaced by automatic ones and returned.
func (s *Service) CreateMoveIn(ctx context.Context, a core.Actor, m MoveIn) (id string, lost []string, err error) {
	fields := map[string]string{}
	checkLimits(fields, m.Limits)
	for _, msg := range fields {
		return "", nil, httpx.Invalid(msg, fields)
	}
	place, err := s.place(ctx, a, m.Template, m.NodeID)
	if err != nil {
		return "", nil, err
	}
	body, err := json.Marshal(m.Template)
	if err != nil {
		return "", nil, err
	}
	wishes := make([]store.PortWish, len(m.Template.Ports))
	for i, p := range m.Template.Ports {
		wishes[i] = store.PortWish{Name: p.Name, Protocol: p.Protocol, Default: p.Default, Want: m.Ports[p.Name], Offset: p.Offset}
	}
	id = store.NewID()
	s.setInstalling(id, true)
	defer s.setInstalling(id, false)
	var srv store.Server
	for {
		srv, err = s.Store.CreateServer(ctx, store.Server{ID: id, Name: m.Name, Description: m.Description, Emblem: store.NewID(),
			OwnerID: m.OwnerID, TemplateID: m.Template.ID, TemplateJSON: body, Variables: m.Variables, Limits: m.Limits,
			InstallError: interrupted, CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}, wishes, place)
		var taken *store.PortError
		if !errors.As(err, &taken) {
			break
		}
		i := slices.IndexFunc(wishes, func(w store.PortWish) bool { return w.Name == taken.Name })
		if i >= 0 && wishes[i].Want == 0 {
			i = 0 // one that follows the primary port did not fit
		}
		if i < 0 || wishes[i].Want == 0 {
			break
		}
		wishes[i].Want = 0
		lost = append(lost, wishes[i].Name)
	}
	if err != nil {
		s.forget(id)
		return "", nil, explain(err, m.Limits)
	}
	if srv, err = s.Store.UpdateServer(ctx, id, nil, place, func(srv *store.Server) error {
		srv.Suspended, srv.Start, srv.UnknownVersion = true, m.Start, m.Version
		return nil
	}); err != nil {
		return id, lost, err
	}
	s.hub.created(s, id)
	s.record(ctx, a, "server.create", srv, map[string]any{"template_id": srv.TemplateID, "node_id": srv.NodeID, "owner_id": srv.OwnerID})
	return id, lost, s.InstallMoveIn(ctx, id, m.Prepared)
}

// InstallMoveIn starts the installation (again) and leaves the reason with the
// server when it cannot.
func (s *Service) InstallMoveIn(ctx context.Context, id string, prepared bool) error {
	srv, err := s.Store.GetServer(ctx, id, "")
	if err != nil {
		return err
	}
	if prepared {
		err = s.installPrepared(ctx, srv)
	} else {
		err = s.install(ctx, srv, nodeapi.InstallRequest{})
	}
	if err != nil {
		slog.Warn("install did not start", "server", id, "node", srv.NodeName, "err", err)
		if err := s.Store.SetInstallError(context.WithoutCancel(ctx), id, reason(err)); err != nil {
			return err
		}
	}
	s.setInstalling(id, false)
	s.refreshState(id)
	return err
}

// VersionUnknown notes that files come along whose version nobody knows yet,
// like MoveIn.Version, for a server that is here already.
func (s *Service) VersionUnknown(ctx context.Context, id, variable string) error {
	_, err := s.Store.UpdateServer(ctx, id, nil, store.Place{Admin: true, Overcommit: true}, func(srv *store.Server) error {
		srv.UnknownVersion = variable
		return nil
	})
	return err
}

func (s *Service) installPrepared(ctx context.Context, srv store.Server) error {
	return s.Nodes.Push(ctx, srv.NodeID, srv.NodeName, callTimeout, func(ctx context.Context, c *nodes.Client) error {
		if err := s.send(ctx, c, srv.ID); err != nil {
			return err
		}
		sp, err := s.spec(srv)
		if err != nil {
			return err
		}
		// An empty script does nothing and counts as installed. MoveInDone
		// gives the node the real one, for reinstalling later.
		sp.Template.Install.Script = ""
		if err := c.Do(ctx, "PUT", nodePath(srv.ID), sp, nil); err != nil {
			return err
		}
		old := s.setState(srv.ID, "installing")
		if err := c.Do(ctx, "POST", nodePath(srv.ID)+"/install", nodeapi.InstallRequest{}, nil); err != nil {
			s.setState(srv.ID, old)
			return err
		}
		return s.Store.SetInstallError(ctx, srv.ID, "")
	})
}

// MoveInState is the state of any server, and why its installation failed.
func (s *Service) MoveInState(ctx context.Context, id string) (state api.ServerState, installError string, err error) {
	srv, err := s.Store.GetServer(ctx, id, "")
	if err != nil {
		return "", "", err
	}
	state, _, node := s.view(srv)
	return state, node.InstallError, nil
}

// Unpack streams a tar.gz over the server's directory.
func (s *Service) Unpack(ctx context.Context, id string, archive io.Reader) (nodeapi.UnpackResult, error) {
	var res nodeapi.UnpackResult
	c, err := s.nodeOf(ctx, id)
	if err != nil {
		return res, err
	}
	return res, c.Send(ctx, "POST", nodePath(id)+"/files/unpack", archive, &res)
}

// ReadFile returns a small file of the server, at most limit bytes of it.
func (s *Service) ReadFile(ctx context.Context, id, path string, limit int64) ([]byte, error) {
	c, err := s.nodeOf(ctx, id)
	if err != nil {
		return nil, err
	}
	return c.Read(ctx, nodePath(id)+"/files/content?"+url.Values{"path": {path}}.Encode(), limit)
}

// OpenFile opens a regular file of the server for reading parts of it. size is
// 0 when there is nothing to read: it is missing or empty, a folder, or a link
// that leads out of the server's directory.
func (s *Service) OpenFile(ctx context.Context, id, path string) (r io.ReaderAt, size int64, err error) {
	c, err := s.nodeOf(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	p := partsOf{ctx, c, nodePath(id) + "/files/content?" + url.Values{"path": {path}}.Encode()}
	size, err = c.Part(ctx, p.path, make([]byte, 1), 0)
	var e *httpx.Error
	if errors.Is(err, nodes.ErrNoParts) || errors.As(err, &e) && e.Status < 500 {
		return nil, 0, nil
	}
	return p, size, err
}

type partsOf struct {
	ctx  context.Context
	c    *nodes.Client
	path string
}

func (p partsOf) ReadAt(b []byte, off int64) (int, error) {
	if _, err := p.c.Part(p.ctx, p.path, b, off); err != nil {
		return 0, err
	}
	return len(b), nil
}

// WriteFile puts a small file into the server's directory.
func (s *Service) WriteFile(ctx context.Context, id, path, content string) error {
	c, err := s.nodeOf(ctx, id)
	if err != nil {
		return err
	}
	return c.Send(ctx, "PUT", nodePath(id)+"/files/content?"+url.Values{"path": {path}}.Encode(), strings.NewReader(content), &api.FileEntry{})
}

// FileOp runs one file operation without recording it.
func (s *Service) FileOp(ctx context.Context, id string, op api.FileOp) error {
	c, err := s.nodeOf(ctx, id)
	if err != nil {
		return err
	}
	return c.Do(ctx, "POST", nodePath(id)+"/files/ops", op, nil)
}

func (s *Service) nodeOf(ctx context.Context, id string) (*nodes.Client, error) {
	srv, err := s.Store.GetServer(ctx, id, "")
	if errors.Is(err, store.ErrNotFound) {
		return nil, httpx.NotFound("Server")
	}
	if err != nil {
		return nil, err
	}
	return s.Nodes.Client(srv.NodeID, srv.NodeName)
}

// MoveInDone gives the server its final settings and lets it be started, unless
// it was suspended on the old panel too. unknown is the setting for a version
// that could not be found out, or "".
func (s *Service) MoveInDone(ctx context.Context, id string, variables map[string]string, suspended bool, unknown string) error {
	srv, err := s.Store.UpdateServer(ctx, id, nil, store.Place{Admin: true, Overcommit: true}, func(srv *store.Server) error {
		for k, v := range variables {
			srv.Variables[k] = v
		}
		srv.Suspended, srv.UnknownVersion = suspended, unknown
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		return httpx.NotFound("Server")
	}
	if err != nil {
		return err
	}
	if err := s.apply(ctx, srv, false); err != nil {
		return err
	}
	s.hub.created(s, id) // pages that are open read it again
	return nil
}
