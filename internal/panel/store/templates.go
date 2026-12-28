package store

import (
	"context"
	"time"
)

// Template is an imported template; Body is YAML.
type Template struct {
	ID, Body string
}

func scanTemplate(sc scanner) (t Template, err error) { return t, sc.Scan(&t.ID, &t.Body) }

func (s *Store) ListTemplates(ctx context.Context) ([]Template, error) {
	return all(ctx, s.R, scanTemplate, "SELECT id, body FROM templates ORDER BY id")
}

func (s *Store) GetTemplate(ctx context.Context, id string) (Template, error) {
	return one(ctx, s.R, scanTemplate, "SELECT id, body FROM templates WHERE id = ?", id)
}

// SaveTemplate creates or replaces an imported template.
func (s *Store) SaveTemplate(ctx context.Context, t Template) error {
	now := Millis(time.Now())
	_, err := s.W.ExecContext(ctx, `INSERT INTO templates (id, body, created_at, updated_at) VALUES (?,?,?,?)
		ON CONFLICT (id) DO UPDATE SET body = excluded.body, updated_at = excluded.updated_at`, t.ID, t.Body, now, now)
	return err
}

func (s *Store) DeleteTemplate(ctx context.Context, id string) error {
	res, err := s.W.ExecContext(ctx, "DELETE FROM templates WHERE id = ?", id)
	return affected(res, err)
}

// CountServersByTemplate returns the number of servers per template id.
func (s *Store) CountServersByTemplate(ctx context.Context) (map[string]int, error) {
	rows, err := s.R.QueryContext(ctx, "SELECT template_id, count(*) FROM servers GROUP BY template_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		counts[id] = n
	}
	return counts, rows.Err()
}
