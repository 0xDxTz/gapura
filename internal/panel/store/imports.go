package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

// Import is an api.Import plus what the panel needs to carry it out: keys of
// the old panel among other things, sealed, and empty once it is over.
type Import struct {
	api.Import
	SealedJob string
}

func scanImport(sc scanner) (Import, error) {
	var i Import
	var plan string
	var created int64
	err := sc.Scan(&i.ID, &i.State, &i.URL, &i.SealedJob, &plan, &created)
	if err != nil {
		return i, err
	}
	id, state, url := i.ID, i.State, i.URL
	err = json.Unmarshal([]byte(plan), &i.Import)
	i.ID, i.State, i.URL, i.CreatedAt = id, state, url, FromMillis(created)
	return i, err
}

const selectImport = "SELECT id, state, url, credentials, plan, created_at FROM imports "

func (s *Store) ListImports(ctx context.Context) ([]Import, error) {
	return all(ctx, s.R, scanImport, selectImport+"ORDER BY created_at DESC, id")
}

func (s *Store) GetImport(ctx context.Context, id string) (Import, error) {
	return one(ctx, s.R, scanImport, selectImport+"WHERE id = ?", id)
}

func (s *Store) CreateImport(ctx context.Context, i Import) error {
	plan, err := json.Marshal(i.Import)
	if err != nil {
		return err
	}
	_, err = s.W.ExecContext(ctx, "INSERT INTO imports (id, state, url, credentials, plan, created_at) VALUES (?,?,?,?,?,?)",
		i.ID, i.State, i.URL, i.SealedJob, string(plan), Millis(i.CreatedAt))
	return err
}

// UpdateImport saves everything that changes while an import runs.
func (s *Store) UpdateImport(ctx context.Context, i Import) error {
	plan, err := json.Marshal(i.Import)
	if err != nil {
		return err
	}
	res, err := s.W.ExecContext(ctx, "UPDATE imports SET state=?, credentials=?, plan=? WHERE id=?", i.State, i.SealedJob, string(plan), i.ID)
	return affected(res, err)
}

func (s *Store) DeleteImport(ctx context.Context, id string) error {
	res, err := s.W.ExecContext(ctx, "DELETE FROM imports WHERE id = ?", id)
	return affected(res, err)
}

// ForgetOldImports drops the keys of imports that nobody went on with. They
// stay in the list, as cancelled.
func (s *Store) ForgetOldImports(ctx context.Context, before time.Time) error {
	_, err := s.W.ExecContext(ctx, "UPDATE imports SET credentials='', state='cancelled' WHERE credentials<>'' AND state<>'running' AND created_at<?", Millis(before))
	return err
}
