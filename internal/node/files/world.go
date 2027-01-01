package files

import (
	"io/fs"
	"net/http"

	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/node/volume/archive"
)

// putWorld takes the folders of a world for a new server: plain files only, and
// nothing that is there already is touched. They are unpacked beside their
// place, so a world is there completely or not at all.
func putWorld(f *volume.FS, w http.ResponseWriter, r *http.Request) error {
	err := staged(f, ".", func(tmp string) error {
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
		if err := archive.ExtractPlain(r.Context(), r.Body, sub); err != nil {
			return err
		}
		if err := f.ReadDir(stage, func(e fs.DirEntry) error { return vacant(f, e.Name()) }); err != nil {
			return err
		}
		_, err = archive.Merge(f, stage, ".", old, false)
		return err
	})
	if err != nil {
		return err
	}
	volume.JSON(w, http.StatusOK, struct{}{})
	return nil
}
