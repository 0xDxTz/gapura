package files

import (
	"errors"
	"net/http"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0xDxTz/game-panel/internal/node/volume"
	"github.com/0xDxTz/game-panel/internal/node/volume/archive"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
)

// dockerHome is where every egg believes to live. Links that a game made there
// name it.
const dockerHome = "/home/container/"

// unpack takes a whole server directory from another panel. Unlike an upload
// followed by "extract" it needs no room for the archive itself.
func unpack(f *volume.FS, w http.ResponseWriter, r *http.Request) error {
	res := nodeapi.UnpackResult{DroppedLinks: []string{}}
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
		links, err := archive.ExtractStream(r.Context(), r.Body, sub)
		if err != nil {
			return err
		}
		if _, err := archive.Merge(f, stage, ".", old, true); err != nil {
			return err
		}
		for _, link := range links {
			if err := settle(f, link, &res); err != nil {
				return volume.Explain(link, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	volume.JSON(w, http.StatusOK, res)
	return nil
}

// settle points a link of the old machine at the same file here, or removes it.
func settle(f *volume.FS, link string, res *nodeapi.UnpackResult) error {
	target, err := f.Root.Readlink(link)
	if err != nil {
		return nil // a later entry replaced it
	}
	if inside, ok := strings.CutPrefix(target, dockerHome); ok {
		rel, err := filepath.Rel("/"+path.Dir(link), path.Clean("/"+inside))
		if err == nil {
			err = errors.Join(f.Root.Remove(link), f.Symlink(rel, link))
		}
		if err != nil {
			return err
		}
	}
	if _, err := f.Root.Stat(link); !volume.Escapes(err) {
		return nil
	}
	if name := volume.Display(link); len(res.DroppedLinks) < 100 && !slices.Contains(res.DroppedLinks, name) {
		res.DroppedLinks = append(res.DroppedLinks, name)
	}
	return f.Root.Remove(link)
}
