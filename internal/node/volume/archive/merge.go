package archive

import (
	"errors"
	"io/fs"
	"path"
	"strconv"

	"github.com/0xDxTz/game-panel/internal/node/volume"
)

// ErrUndo means that replaced files could not be moved back. They are still in
// the directory old, which must then be kept.
var ErrUndo = errors.New("could not move the previous files back")

// Merge moves the content of the directory stage over the directory dst using
// renames only. What it replaces goes to the empty directory old. If anything
// fails, everything is moved back; all three must be in the same volume.
//
// With force an entry of the other kind (file or folder) is replaced too,
// otherwise that is an error. The returned undo takes a finished merge back.
func Merge(f *volume.FS, stage, dst, old string, force bool) (undo func() error, err error) {
	m := &merger{fs: f, old: old, force: force}
	if err := m.merge(stage, dst); err != nil {
		if uerr := m.undo(); uerr != nil {
			return nil, errors.Join(err, uerr)
		}
		return nil, err
	}
	return m.undo, nil
}

type merger struct {
	fs    *volume.FS
	old   string
	force bool
	moves []move
}

type move struct{ from, to string }

func (m *merger) rename(from, to string) error {
	err := m.fs.Root.Rename(from, to)
	if errors.Is(err, fs.ErrPermission) {
		// Moving a folder to another parent needs write permission on the
		// folder itself, which a restored one may lack.
		if info, serr := m.fs.Root.Lstat(from); serr == nil && info.IsDir() && m.fs.Chmod(from, info.Mode()|0o700) == nil {
			if err = m.fs.Root.Rename(from, to); err == nil {
				m.fs.Chmod(to, info.Mode()) //nolint:errcheck // a writable folder is no reason to fail
			}
		}
	}
	if err != nil {
		return err
	}
	m.moves = append(m.moves, move{from, to})
	return nil
}

func (m *merger) undo() error {
	var failed error
	for i := len(m.moves) - 1; i >= 0; i-- {
		if err := m.fs.Root.Rename(m.moves[i].to, m.moves[i].from); err != nil && failed == nil {
			failed = err
		}
	}
	m.moves = nil
	if failed != nil {
		return errors.Join(ErrUndo, failed)
	}
	return nil
}

func (m *merger) merge(src, dst string) error {
	// Renaming entries away while reading a directory may hide others, so read
	// all names first.
	var entries []fs.DirEntry
	err := m.fs.ReadDir(src, func(e fs.DirEntry) error {
		entries = append(entries, e)
		return nil
	})
	if err != nil {
		return err
	}
	for _, e := range entries {
		from, to := path.Join(src, e.Name()), path.Join(dst, e.Name())
		info, err := m.fs.Root.Lstat(to)
		if errors.Is(err, fs.ErrNotExist) {
			if err := m.rename(from, to); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if e.IsDir() {
			// A link to a folder counts as that folder: people move worlds to
			// another place and link them.
			if target, err := m.fs.Root.Stat(to); err == nil && target.IsDir() {
				if err := m.merge(from, to); err != nil {
					return err
				}
				continue
			}
		}
		if e.IsDir() != info.IsDir() && !m.force {
			return volume.Conflict("%s is a folder in one place and a file in the other. Move it away first.", volume.Display(to))
		}
		if err := m.rename(to, path.Join(m.old, strconv.Itoa(len(m.moves)))); err != nil {
			return err
		}
		if err := m.rename(from, to); err != nil {
			return err
		}
	}
	return nil
}
