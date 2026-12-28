package node

import (
	"github.com/0xDxTz/game-panel/internal/node/volume"
)

var _ volume.Volumes = (*Node)(nil)

// Volume implements volume.Volumes.
func (n *Node) Volume(id string) (volume.Volume, error) {
	s, err := n.server(id)
	if err != nil {
		return volume.Volume{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.retired {
		return volume.Volume{}, volume.ErrNotFound
	}
	return volume.Volume{
		Dir: s.volumeDir(), Chown: s.saved.UID != 0, UID: s.saved.UID, GID: s.saved.UID,
		LimitBytes: int64(s.spec.Limits.DiskMB) << 20, UsedBytes: s.disk.bytes,
	}, nil
}

// Lock implements volume.Volumes.
func (n *Node) Lock(id, reason string) (release func(), err error) {
	s, err := n.server(id)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.retired:
		return nil, volume.ErrNotFound
	case s.saved.Op != nil:
		return nil, volume.Conflict("The server must be stopped first.")
	case s.lock != "":
		return nil, volume.Conflict("The server is busy: %s.", s.lock)
	}
	s.dropRetry()
	s.lock = reason
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.lock = ""
		s.disk.expire()
	}, nil
}
