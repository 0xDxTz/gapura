// Package files provides file operations scoped to a server's working
// directory, guarding against path traversal outside that root.
package files

import (
	"archive/zip"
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

// Unzip extracts the zip file at rel into destRel (both resolved against
// root), preserving each entry's executable bit — game server distributions
// (e.g. Bedrock's bedrock_server binary) rely on that bit surviving
// extraction, and a plain 0o644 write would silently break them.
func Unzip(root, rel, destRel string) error {
	zipPath, err := SafeJoin(root, rel)
	if err != nil {
		return err
	}
	destRoot, err := SafeJoin(root, destRel)
	if err != nil {
		return err
	}

	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		// Entry names inside the archive are attacker-controllable if the
		// zip came from an untrusted source; resolve each one through the
		// same traversal guard as everything else instead of trusting it.
		outPath, err := SafeJoin(destRoot, f.Name)
		if err != nil {
			return fmt.Errorf("zip entry %q: %w", f.Name, err)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(outPath, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := extractZipFile(f, outPath); err != nil {
			return fmt.Errorf("extract %q: %w", f.Name, err)
		}
	}
	return nil
}

func extractZipFile(f *zip.File, outPath string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	mode := f.Mode()
	if mode == 0 {
		mode = 0o644
	}
	out, err := os.OpenFile(outPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, rc)
	return err
}
