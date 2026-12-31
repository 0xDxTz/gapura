package shim

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/0xDxTz/gapura/internal/platform"
)

// acquire makes this process the only shim of the run directory. The previous
// one may still be saying goodbye to slow clients; if we did not wait for it, it
// would remove our socket on its way out. Windows drops the lock when the
// process ends, however it ends.
func acquire(runDir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(runDir, lockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err = platform.Lock(f, true); err == nil {
		if err = f.Truncate(0); err == nil {
			_, err = f.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0)
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// PID returns the process id of the shim that owns the run directory, or 0.
func PID(runDir string) int {
	f, err := os.OpenFile(filepath.Join(runDir, lockFile), os.O_RDWR, 0)
	if err != nil {
		return 0
	}
	defer f.Close()
	if platform.Lock(f, false) == nil {
		platform.Unlock(f)
		return 0
	}
	b, _ := io.ReadAll(io.LimitReader(f, 20))
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return pid
}
