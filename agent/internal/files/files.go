// Package files provides file operations scoped to a server's working
// directory, guarding against path traversal outside that root.
package files

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Entry struct {
	Name    string `json:"name"`
	IsDir   bool   `json:"is_dir"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
}

var ErrOutsideRoot = fmt.Errorf("path escapes server working directory")

// SafeJoin resolves rel against root and rejects any result that would
// escape root (via "..", absolute paths, or symlink tricks resolved at
// use time by the caller's os calls).
func SafeJoin(root, rel string) (string, error) {
	root = filepath.Clean(root)
	joined := filepath.Join(root, filepath.Clean("/"+rel))
	if joined != root && !strings.HasPrefix(joined, root+string(filepath.Separator)) {
		return "", ErrOutsideRoot
	}
	return joined, nil
}

func List(root, rel string) ([]Entry, error) {
	dir, err := SafeJoin(root, rel)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Entry{
			Name:    e.Name(),
			IsDir:   e.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime().UTC().Format("2006-01-02T15:04:05Z"),
		})
	}
	return out, nil
}

func Read(root, rel string) (io.ReadCloser, error) {
	path, err := SafeJoin(root, rel)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

func Write(root, rel string, r io.Reader) error {
	path, err := SafeJoin(root, rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r)
	return err
}

func Delete(root, rel string) error {
	path, err := SafeJoin(root, rel)
	if err != nil {
		return err
	}
	if path == filepath.Clean(root) {
		return fmt.Errorf("refusing to delete server working directory itself")
	}
	return os.RemoveAll(path)
}

func Mkdir(root, rel string) error {
	path, err := SafeJoin(root, rel)
	if err != nil {
		return err
	}
	return os.MkdirAll(path, 0o755)
}
