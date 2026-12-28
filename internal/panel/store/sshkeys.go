package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

type SSHKey struct {
	api.SSHKey
	UserID    string
	PublicKey string // authorized_keys form without comment
}

const sshKeyColumns = "id, user_id, name, public_key, fingerprint, created_at, last_used_at"

func scanSSHKey(sc scanner) (SSHKey, error) {
	var k SSHKey
	var created int64
	var used sql.NullInt64
	err := sc.Scan(&k.ID, &k.UserID, &k.Name, &k.PublicKey, &k.Fingerprint, &created, &used)
	k.Type, _, _ = strings.Cut(k.PublicKey, " ")
	k.CreatedAt, k.LastUsedAt = FromMillis(created), FromNullMillis(used)
	return k, err
}

func (s *Store) ListSSHKeys(ctx context.Context, userID string) ([]SSHKey, error) {
	return all(ctx, s.R, scanSSHKey, "SELECT "+sshKeyColumns+" FROM ssh_keys WHERE user_id = ? ORDER BY created_at DESC, id", userID)
}

func (s *Store) GetSSHKey(ctx context.Context, userID, id string) (SSHKey, error) {
	return one(ctx, s.R, scanSSHKey, "SELECT "+sshKeyColumns+" FROM ssh_keys WHERE id = ? AND user_id = ?", id, userID)
}

// FindSSHKey returns the user's key with this fingerprint.
func (s *Store) FindSSHKey(ctx context.Context, userID, fingerprint string) (SSHKey, error) {
	return one(ctx, s.R, scanSSHKey, "SELECT "+sshKeyColumns+" FROM ssh_keys WHERE user_id = ? AND fingerprint = ?", userID, fingerprint)
}

// CreateSSHKey fails with ErrLimit when the user already has max keys, and with
// a TakenError when this is one of them.
func (s *Store) CreateSSHKey(ctx context.Context, k SSHKey, max int) error {
	res, err := s.W.ExecContext(ctx, `INSERT INTO ssh_keys (id, user_id, name, public_key, fingerprint, created_at)
		SELECT ?,?,?,?,?,? WHERE (SELECT count(*) FROM ssh_keys WHERE user_id = ?) < ?`,
		k.ID, k.UserID, k.Name, k.PublicKey, k.Fingerprint, Millis(k.CreatedAt), k.UserID, max)
	if err = affected(res, taken(err)); errors.Is(err, ErrNotFound) {
		return ErrLimit
	}
	return err
}

func (s *Store) TouchSSHKey(ctx context.Context, id string, at time.Time) error {
	_, err := s.W.ExecContext(ctx, "UPDATE ssh_keys SET last_used_at = ? WHERE id = ?", Millis(at), id)
	return err
}

// DeleteSSHKey returns the deleted key.
func (s *Store) DeleteSSHKey(ctx context.Context, userID, id string) (SSHKey, error) {
	return one(ctx, s.W, scanSSHKey, "DELETE FROM ssh_keys WHERE id = ? AND user_id = ? RETURNING "+sshKeyColumns, id, userID)
}
