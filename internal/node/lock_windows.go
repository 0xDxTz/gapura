package node

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/0xDxTz/gapura/internal/platform"
)

func lockFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := platform.Lock(f, false); err != nil {
		f.Close()
		return nil, fmt.Errorf("another gapura process already uses %s", filepath.Dir(path))
	}
	return f, nil
}

func unlockFile(f *os.File) error { return errors.Join(platform.Unlock(f), f.Close()) }
