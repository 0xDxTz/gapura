package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

type APIKey struct {
	api.APIKey
	UserID, Hash string
}

const keyColumns = "k.id, k.user_id, k.name, k.prefix, k.key_hash, k.created_at, k.last_used_at, k.expires_at"

type keyRow struct {
	APIKey
	created       int64
	used, expires sql.NullInt64
}

func (r *keyRow) dest() []any {
	return []any{&r.ID, &r.UserID, &r.Name, &r.Prefix, &r.Hash, &r.created, &r.used, &r.expires}
}

func (r *keyRow) key() APIKey {
	r.CreatedAt, r.LastUsedAt, r.ExpiresAt = FromMillis(r.created), FromNullMillis(r.used), FromNullMillis(r.expires)
	return r.APIKey
}

func (s *Store) CreateKey(ctx context.Context, k APIKey, max int) error {
	var expires any
	if k.ExpiresAt != nil {
		expires = Millis(*k.ExpiresAt)
	}
	res, err := s.W.ExecContext(ctx, `INSERT INTO api_keys (id, user_id, name, prefix, key_hash, created_at, expires_at)
		SELECT ?,?,?,?,?,?,? WHERE (SELECT count(*) FROM api_keys WHERE user_id = ?) < ?`,
		k.ID, k.UserID, k.Name, k.Prefix, k.Hash, Millis(k.CreatedAt), expires, k.UserID, max)
	if ok, err := used(res, err); err != nil || ok {
		return err
	}
	return ErrLimit
}

// KeyUser returns the unexpired key with this hash and its user.
func (s *Store) KeyUser(ctx context.Context, hash string, now time.Time) (APIKey, User, error) {
	var r keyRow
	u, err := one(ctx, s.R, func(sc scanner) (User, error) {
		var u userRow
		err := sc.Scan(append(r.dest(), u.dest()...)...)
		return u.user(), err
	}, "SELECT "+keyColumns+", "+userColumns+` FROM api_keys k JOIN users u ON u.id = k.user_id
		WHERE k.key_hash = ? AND (k.expires_at IS NULL OR k.expires_at > ?)`, hash, Millis(now))
	return r.key(), u, err
}

func (s *Store) TouchKey(ctx context.Context, id string, at time.Time) error {
	_, err := s.W.ExecContext(ctx, "UPDATE api_keys SET last_used_at = ? WHERE id = ?", Millis(at), id)
	return err
}

func (s *Store) ListKeys(ctx context.Context, userID string) ([]APIKey, error) {
	return all(ctx, s.R, scanKey, "SELECT "+keyColumns+" FROM api_keys k WHERE user_id = ? ORDER BY created_at DESC", userID)
}

// DeleteKey returns the deleted key.
func (s *Store) DeleteKey(ctx context.Context, userID, id string) (APIKey, error) {
	return one(ctx, s.W, scanKey, "DELETE FROM api_keys AS k WHERE id = ? AND user_id = ? RETURNING "+
		"id, user_id, name, prefix, key_hash, created_at, last_used_at, expires_at", id, userID)
}

func scanKey(sc scanner) (APIKey, error) {
	var r keyRow
	err := sc.Scan(r.dest()...)
	return r.key(), err
}
