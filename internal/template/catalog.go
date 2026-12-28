package template

import (
	"cmp"
	"fmt"
	"io/fs"
	"slices"

	"github.com/0xDxTz/game-panel/templates"
)

// Catalog returns the built-in templates sorted by game, then name, with the
// generic ones last.
func Catalog() ([]Template, error) { return loadCatalog(templates.FS) }

func loadCatalog(fsys fs.FS) ([]Template, error) {
	files, err := fs.Glob(fsys, "*.yaml")
	if err != nil {
		return nil, err
	}
	list := make([]Template, 0, len(files))
	seen := map[string]string{}
	for _, name := range files {
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		t, err := Parse(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if other, dup := seen[t.ID]; dup {
			return nil, fmt.Errorf("%s: id %q is already used by %s", name, t.ID, other)
		}
		seen[t.ID] = name
		list = append(list, t)
	}
	slices.SortFunc(list, func(a, b Template) int {
		return cmp.Or(
			cmp.Compare(genericLast(a), genericLast(b)),
			cmp.Compare(a.Game, b.Game),
			cmp.Compare(a.Name, b.Name),
		)
	})
	return list, nil
}

func genericLast(t Template) int {
	if t.Category == "generic" {
		return 1
	}
	return 0
}
