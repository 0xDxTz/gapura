package node

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/node/backup"
	"github.com/0xDxTz/gapura/internal/node/files"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

// A server that moves to another node (spec.Moving) stands still on both: it
// cannot start, and its files only change through the transfer. The panel
// sets the flag before it packs and clears it when it is done or gave up.
// Being part of the saved spec, it survives a restart of the node.

var _ backup.Mover = (*Node)(nil)

var errMoving = volume.Conflict("The server is on its way to another node. Wait until that is done.")

// fileUse counts who works with the files of a server, to end that when it
// starts to move: a change after packing would be lost.
type fileUse struct {
	users sync.WaitGroup
	stop  chan struct{} // closed to ask the present users to leave; nil without any
}

// useFiles registers a user of the files; ctx ends when they have to leave.
func (s *server) useFiles(parent context.Context) (ctx context.Context, done func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.retired:
		return nil, nil, volume.ErrNotFound
	case s.spec.Moving:
		return nil, nil, errMoving
	}
	if s.files.stop == nil {
		s.files.stop = make(chan struct{})
	}
	s.files.users.Add(1)
	stop := s.files.stop
	ctx, cancel := context.WithCancel(parent)
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, func() { cancel(); s.files.users.Done() }, nil
}

// freeze waits until nobody uses the files any more. New users are refused
// since the spec says that the server is moving.
func (s *server) freeze() error {
	s.mu.Lock()
	s.dropRetry()
	if s.files.stop != nil {
		close(s.files.stop)
		s.files.stop = nil
	}
	s.mu.Unlock()
	idle := make(chan struct{})
	go func() { s.files.users.Wait(); close(idle) }()
	select {
	case <-idle:
		return nil
	case <-time.After(20 * time.Second):
		return volume.Conflict("The files of this server are still in use. Try again in a moment.")
	}
}

// settle writes settings into the files that wait for the next start. The other
// node cannot know that they were changed; there, what the files say is right.
func (s *server) settle() {
	s.mu.Lock()
	spec, uid, installed := s.spec, s.saved.UID, s.saved.Installed
	s.mu.Unlock()
	if !installed {
		return // it is only about to arrive here
	}
	if err := s.applyFiles(spec.Template.Files, variables(spec), uid); err != nil {
		s.n.log.Warn("the settings of a server could not be written before it moves", "server", s.id, "err", err)
	}
}

// fileRoutes is the file API behind useFiles.
func (n *Node) fileRoutes() http.Handler {
	mux := http.NewServeMux()
	files.Register(mux, n)
	return n.usingFiles(func(_ *server, w http.ResponseWriter, r *http.Request) error {
		mux.ServeHTTP(w, r)
		return nil
	})
}

// usingFiles runs h as a user of the files of the server in the address.
func (n *Node) usingFiles(h func(s *server, w http.ResponseWriter, r *http.Request) error) http.Handler {
	return volume.Handle(func(w http.ResponseWriter, r *http.Request) error {
		s, err := n.server(r.PathValue("id"))
		if err != nil {
			return err
		}
		ctx, done, err := s.useFiles(r.Context())
		if err != nil {
			return err
		}
		defer done()
		// A slow upload waits in Read, where only a deadline reaches it.
		defer context.AfterFunc(ctx, func() {
			if r.Context().Err() == nil {
				http.NewResponseController(w).SetReadDeadline(time.Now()) //nolint:errcheck // not every transport can
			}
		})()
		return h(s, w, r.WithContext(ctx))
	})
}

// MovingVolume implements backup.Mover.
func (n *Node) MovingVolume(id string) (volume.Volume, error) {
	s, err := n.server(id)
	if err != nil {
		return volume.Volume{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.retired {
		return volume.Volume{}, volume.ErrNotFound
	}
	if !s.spec.Moving {
		return volume.Volume{}, volume.Conflict("The server is not on its way to another node.")
	}
	return s.volume(), nil
}

// MovedIn implements backup.Mover: what arrived was installed elsewhere, and
// what the other node knew about its past is still true.
func (n *Node) MovedIn(id string, was nodeapi.WorldState) error {
	s, err := n.server(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved.Installed, s.saved.InstallError, s.saved.State, s.saved.Written = true, "", offline, nil
	s.saved.World, s.saved.Ran = was.Import, was.Started
	if was.KnownMS > 0 {
		s.saved.Created = time.Now().UTC().Add(-time.Duration(was.KnownMS) * time.Millisecond)
	}
	s.disk.expire()
	if err := s.save(); err != nil {
		return err
	}
	s.publish()
	return nil
}
