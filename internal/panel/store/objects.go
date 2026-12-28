package store

import "context"

// Trash is something in the bucket that nothing refers to any more. Rows
// appear when a backup row is deleted (by a trigger) or its upload fails.
type Trash struct{ Key, UploadID string }

func (s *Store) ListTrash(ctx context.Context) ([]Trash, error) {
	return all(ctx, s.R, func(sc scanner) (t Trash, err error) { return t, sc.Scan(&t.Key, &t.UploadID) },
		"SELECT object_key, upload_id FROM object_trash")
}

func (s *Store) AddTrash(ctx context.Context, t Trash) error {
	_, err := s.W.ExecContext(ctx, "INSERT OR REPLACE INTO object_trash (object_key, upload_id) VALUES (?, ?)", t.Key, t.UploadID)
	return err
}

func (s *Store) ForgetTrash(ctx context.Context, key string) error {
	_, err := s.W.ExecContext(ctx, "DELETE FROM object_trash WHERE object_key = ?", key)
	return err
}

// StoredObject returns the key of the newest finished backup in the bucket.
func (s *Store) StoredObject(ctx context.Context) (string, error) {
	return one(ctx, s.R, scanString, "SELECT object_key FROM backups WHERE location = 's3' AND state = 'ready' ORDER BY created_at DESC LIMIT 1")
}

// CountObjects counts the backups that are in the bucket or on their way.
func (s *Store) CountObjects(ctx context.Context) (int, error) {
	return one(ctx, s.R, scanInt, "SELECT count(*) FROM backups WHERE location = 's3' AND state <> 'failed'")
}

// ObjectOwners names at most limit servers with such backups, the ones with
// the most first.
func (s *Store) ObjectOwners(ctx context.Context, limit int) ([]string, error) {
	return all(ctx, s.R, scanString, `SELECT s.name FROM backups b JOIN servers s ON s.id = b.server_id
		WHERE b.location = 's3' AND b.state <> 'failed' GROUP BY s.id ORDER BY count(*) DESC, s.name LIMIT ?`, limit)
}
