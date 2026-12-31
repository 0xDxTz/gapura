//go:build !linux

package node

import (
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/0xDxTz/gapura/internal/node/runtimes"
)

func dialShim(t *testing.T, runDir string) net.Conn {
	t.Helper()
	c, err := net.Dial("unix", filepath.Join(runDir, "shim.sock"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

var sharedRuntimes = sync.OnceValues(func() (*runtimes.Store, error) {
	return runtimes.New(filepath.Join(os.TempDir(), "gapura-test-runtimes"))
})

// prepare lets all tests share what only has to be downloaded once.
func prepare(n *Node) {
	if store, err := sharedRuntimes(); err == nil {
		n.runtimes = store
	}
}
