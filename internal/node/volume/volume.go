// Package volume is the contract between the node manager and the packages
// that work on server directories (files, backup, sftpd).
package volume

import "errors"

// ErrNotFound means the node has no server with that id.
var ErrNotFound = errors.New("server not found")

// Volume describes one server directory.
type Volume struct {
	Dir string // absolute path; open it with os.OpenRoot, never join paths by hand
	// UID and GID own everything inside when Chown is true (one user per
	// server on root nodes); new files must be chowned to them.
	Chown    bool
	UID, GID int
	// LimitBytes is the disk limit, 0 = none; UsedBytes the last measurement.
	LimitBytes, UsedBytes int64
}

type Volumes interface {
	Volume(serverID string) (Volume, error)
	// Lock keeps the server from starting (restore) until release is called.
	// It fails when the server is not offline.
	Lock(serverID, reason string) (release func(), err error)
}
