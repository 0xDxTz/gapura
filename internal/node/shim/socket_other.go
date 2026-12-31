//go:build !linux

package shim

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
)

// CheckRunDir tells whether a shim can listen in a directory with this path.
func CheckRunDir(dir string) error {
	if path := filepath.Join(dir, socketFile); len(path) > maxSocketPath {
		return fmt.Errorf("the path %s is %d characters too long for this system. Choose a data directory with a shorter path (--data)",
			path, len(path)-maxSocketPath)
	}
	return nil
}

func listen(dir string) (net.Listener, error) {
	if err := CheckRunDir(dir); err != nil {
		return nil, err
	}
	return listenLocal(filepath.Join(dir, socketFile))
}

func dial(ctx context.Context, runDir string) (net.Conn, error) {
	return dialLocal(ctx, filepath.Join(runDir, socketFile))
}

func listenLocal(path string) (net.Listener, error) { return net.Listen("unix", path) }

func dialLocal(ctx context.Context, path string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", path)
}
