package store

import (
	"context"
	"database/sql"
	"time"
)

type Session struct {
	ID, TokenHash, UserID, IP, UserAgent string
	CreatedAt, LastSeenAt, ExpiresAt     time.Time
}

const sessionColumns = "s.id, s.token_hash, s.user_id, s.ip, s.user_agent, s.created_at, s.last_seen_at, s.expires_at"

type sessionRow struct {
	Session
	created, seen, expires int64
}

func (r *sessionRow) dest() []any {
	return []any{&r.ID, &r.TokenHash, &r.UserID, &r.IP, &r.UserAgent, &r.created, &r.seen, &r.expires}
}

func (r *sessionRow) session() Session {
	r.CreatedAt, r.LastSeenAt, r.ExpiresAt = FromMillis(r.created), FromMillis(r.seen), FromMillis(r.expires)
	return r.Session
}

const maxSessions = 50

// CreateSession stores a session; beyond maxSessions the user's longest unused
// one ends.
func (s *Store) CreateSession(ctx context.Context, c Session) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO sessions (id, token_hash, user_id, ip, user_agent, created_at, last_seen_at, expires_at)
			VALUES (?,?,?,?,?,?,?,?)`, c.ID, c.TokenHash, c.UserID, c.IP, c.UserAgent,
			Millis(c.CreatedAt), Millis(c.LastSeenAt), Millis(c.ExpiresAt)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?1 AND id <> ?2 AND id NOT IN
			(SELECT id FROM sessions WHERE user_id = ?1 ORDER BY last_seen_at DESC LIMIT ?3)`, c.UserID, c.ID, maxSessions)
		return err
	})
}

// SessionUser returns the unexpired session with this token hash and its user.
func (s *Store) SessionUser(ctx context.Context, tokenHash string, now time.Time) (Session, User, error) {
	var r sessionRow
	u, err := one(ctx, s.R, func(sc scanner) (User, error) {
		var u userRow
		err := sc.Scan(append(r.dest(), u.dest()...)...)
		return u.user(), err
	}, "SELECT "+sessionColumns+", "+userColumns+` FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, tokenHash, Millis(now))
	return r.session(), u, err
}

func (s *Store) TouchSession(ctx context.Context, id, ip string, seen, expires time.Time) error {
	_, err := s.W.ExecContext(ctx, "UPDATE sessions SET ip=?, last_seen_at=?, expires_at=? WHERE id=?",
		ip, Millis(seen), Millis(expires), id)
	return err
}

func (s *Store) ListSessions(ctx context.Context, userID string, now time.Time) ([]Session, error) {
	return all(ctx, s.R, func(sc scanner) (Session, error) {
		var r sessionRow
		err := sc.Scan(r.dest()...)
		return r.session(), err
	}, "SELECT "+sessionColumns+" FROM sessions s WHERE user_id = ? AND expires_at > ? ORDER BY last_seen_at DESC", userID, Millis(now))
}

// SeenFrom reports whether the user has a live session from this address.
func (s *Store) SeenFrom(ctx context.Context, userID, ip string, now time.Time) (bool, error) {
	var yes bool
	err := s.R.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sessions WHERE user_id=? AND ip=? AND expires_at>?)",
		userID, ip, Millis(now)).Scan(&yes)
	return yes, err
}

func (s *Store) DeleteSession(ctx context.Context, userID, id string) error {
	res, err := s.W.ExecContext(ctx, "DELETE FROM sessions WHERE id = ? AND user_id = ?", id, userID)
	return affected(res, err)
}

// DeleteSessions ends every session of a user but one ("" = none is spared).
func (s *Store) DeleteSessions(ctx context.Context, userID, except string) error {
	_, err := s.W.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ? AND id <> ?", userID, except)
	return err
}

// DeleteExpired removes sessions and password links that have ended.
func (s *Store) DeleteExpired(ctx context.Context, now time.Time) error {
	_, err := s.W.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?1; DELETE FROM password_links WHERE expires_at <= ?1", Millis(now))
	return err
}
