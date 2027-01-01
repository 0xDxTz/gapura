package files

import (
	"context"
	"io"
	"io/fs"

	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/node/volume/archive"
)

// PutWorld takes the folders of a world for a new server from a tar.gz: plain
// files only, and nothing that is there already is touched. They are unpacked
// beside their place, so a world is there completely or not at all. When it
// returns they are on the disk, because the panel deletes its copy then.
func PutWorld(ctx context.Context, vol volume.Volume, r io.Reader) error {
	f, err := volume.Open(vol)
	if err != nil {
		return err
	}
	defer f.Close()
	return staged(f, ".", func(tmp string) error {
		stage, old := tmp+"/new", tmp+"/old"
		for _, d := range []string{tmp, stage, old} {
			if err := f.Mkdir(d, 0o755); err != nil {
				return volume.Explain("", err)
			}
		}
		sub, err := f.Sub(stage)
		if err != nil {
			return volume.Explain("", err)
		}
		defer sub.Close()
		if err := archive.ExtractPlain(ctx, r, sub); err != nil {
			return err
		}
		if err := f.Flush(); err != nil {
			return volume.Explain("", err)
		}
		if err := f.ReadDir(stage, func(e fs.DirEntry) error { return vacant(f, e.Name()) }); err != nil {
			return err
		}
		if _, err := archive.Merge(f, stage, ".", old, false); err != nil {
			return err
		}
		if err := f.Flush(); err != nil {
			return volume.Explain("", err)
		}
		return nil
	})
}
