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
	switch {
	case s.retired:
		return volume.Volume{}, volume.ErrNotFound
	case s.spec.Moving:
		return volume.Volume{}, errMoving
	}
	return s.volume(), nil
}

// volume is called with s.mu held.
func (s *server) volume() volume.Volume {
	return volume.Volume{
		Dir: s.volumeDir(), Chown: s.saved.UID != 0, UID: s.saved.UID, GID: s.saved.UID,
		LimitBytes: int64(s.spec.Limits.DiskMB) << 20, UsedBytes: s.disk.bytes,
	}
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
	case s.spec.Moving:
		return nil, errMoving
	case s.lock != "":
		return nil, s.busy()
	}
	s.dropRetry()
	s.lock = reason
	s.publish()
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.lock = ""
		s.disk.expire()
		s.publish()
	}, nil
}
