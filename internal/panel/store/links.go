package store

import (
	"context"
	"database/sql"
	"time"
)

// CreatePasswordLink stores a new link. It replaces an earlier one, so that an
// admin who sent it to the wrong person can take it back.
func (s *Store) CreatePasswordLink(ctx context.Context, tokenHash, userID string, expires time.Time) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM password_links WHERE user_id = ?", userID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO password_links (token_hash, user_id, expires_at) VALUES (?,?,?)",
			tokenHash, userID, Millis(expires))
		return err
	})
}

const selectLinkUser = "SELECT " + userColumns + ` FROM password_links l JOIN users u ON u.id = l.user_id
	WHERE l.token_hash = ? AND l.expires_at > ?`

// PasswordLinkUser returns whom an unused link belongs to.
func (s *Store) PasswordLinkUser(ctx context.Context, tokenHash string, now time.Time) (User, error) {
	return one(ctx, s.R, scanUser, selectLinkUser, tokenHash, Millis(now))
}

// UsePasswordLink sets a new password, ends every session of the account and
// all its links. ErrNotFound means that the link was used or has expired
// meanwhile, or that the account was suspended.
func (s *Store) UsePasswordLink(ctx context.Context, tokenHash, passwordHash string, now time.Time) (User, error) {
	var u User
	err := s.Tx(ctx, func(tx *sql.Tx) (err error) {
		if u, err = one(ctx, tx, scanUser, selectLinkUser+" AND NOT u.suspended", tokenHash, Millis(now)); err != nil {
			return err
		}
		u.PasswordHash = passwordHash
		for _, q := range []string{"DELETE FROM sessions WHERE user_id = ?", "DELETE FROM password_links WHERE user_id = ?"} {
			if _, err := tx.ExecContext(ctx, q, u.ID); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, u.ID)
		return err
	})
	return u, err
}
