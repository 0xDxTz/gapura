package shim

import (
	"context"
	"fmt"
	"net"
	"os"
)

// viaDir calls fn with a short alias of dir: socket paths are limited to 108
// bytes, data directories are not.
func viaDir[T any](dir string, fn func(alias string) (T, error)) (T, error) {
	d, err := os.Open(dir)
	if err != nil {
		var zero T
		return zero, err
	}
	defer d.Close()
	return fn(fmt.Sprintf("/proc/self/fd/%d", d.Fd()))
}

func listen(dir string) (net.Listener, error) {
	return viaDir(dir, func(alias string) (net.Listener, error) {
		ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: alias + "/" + socketFile, Net: "unix"})
		if err != nil {
			return nil, err
		}
		ln.SetUnlinkOnClose(false) // the alias is gone by then
		return ln, nil
	})
}

func dial(ctx context.Context, runDir string) (net.Conn, error) {
	return viaDir(runDir, func(dir string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", dir+"/"+socketFile)
	})
}

// CheckRunDir tells whether a shim can listen in a directory with this path.
func CheckRunDir(string) error { return nil }
