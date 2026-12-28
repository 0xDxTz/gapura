package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

var (
	ErrLastAdmin   = errors.New("the last active admin cannot be removed")
	ErrOwnsServers = errors.New("the user still owns servers")
	ErrSetupDone   = errors.New("a user already exists")
)

type User struct {
	ID, Username, Email, PasswordHash string
	Role                              string // admin|user
	Suspended                         bool
	TOTPSecret                        string // sealed
	TOTPEnabled                       bool
	Quota                             api.Quota
	CreatedAt                         time.Time
	LastLoginAt                       *time.Time
}

func (u User) Admin() bool { return u.Role == "admin" }

// API returns the public form; usage comes from Usage.
func (u User) API(usage api.Quota) api.User {
	return api.User{ID: u.ID, Username: u.Username, Email: u.Email, Role: u.Role, TOTPEnabled: u.TOTPEnabled,
		Suspended: u.Suspended, Quota: u.Quota, Usage: usage, CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt}
}

const userColumns = `u.id, u.username, u.email, u.password_hash, u.role, u.suspended, u.totp_secret, u.totp_enabled,
	u.quota_servers, u.quota_memory_mb, u.quota_cpu_percent, u.quota_disk_mb, u.quota_databases, u.created_at, u.last_login_at`

// userRow holds the scan targets, so that sessions and keys can join a user.
type userRow struct {
	User
	created int64
	login   sql.NullInt64
}

func (r *userRow) dest() []any {
	return []any{&r.ID, &r.Username, &r.Email, &r.PasswordHash, &r.Role, &r.Suspended, &r.TOTPSecret, &r.TOTPEnabled,
		&r.Quota.Servers, &r.Quota.MemoryMB, &r.Quota.CPUPercent, &r.Quota.DiskMB, &r.Quota.Databases, &r.created, &r.login}
}

func (r *userRow) user() User {
	r.CreatedAt, r.LastLoginAt = FromMillis(r.created), FromNullMillis(r.login)
	return r.User
}

func scanUser(s scanner) (User, error) {
	var r userRow
	err := s.Scan(r.dest()...)
	return r.user(), err
}

func (s *Store) HasUsers(ctx context.Context) (bool, error) {
	var yes bool
	err := s.R.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&yes)
	return yes, err
}

func (s *Store) GetUser(ctx context.Context, id string) (User, error) {
	return one(ctx, s.R, scanUser, "SELECT "+userColumns+" FROM users u WHERE id = ?", id)
}

// FindUser looks a user up by username or email. The two cannot be confused:
// usernames never contain "@".
func (s *Store) FindUser(ctx context.Context, login string) (User, error) {
	return one(ctx, s.R, scanUser, "SELECT "+userColumns+" FROM users u WHERE username = ?1 OR email = ?1", login)
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	return all(ctx, s.R, scanUser, "SELECT "+userColumns+" FROM users u ORDER BY username")
}

// CreateUser stores a new user. With first it fails with ErrSetupDone when
// there already is one.
func (s *Store) CreateUser(ctx context.Context, u User, first bool) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if first {
			var yes bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&yes); err != nil {
				return err
			}
			if yes {
				return ErrSetupDone
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO users (id, username, email, password_hash, role,
			quota_servers, quota_memory_mb, quota_cpu_percent, quota_disk_mb, quota_databases, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			u.ID, u.Username, u.Email, u.PasswordHash, u.Role,
			u.Quota.Servers, u.Quota.MemoryMB, u.Quota.CPUPercent, u.Quota.DiskMB, u.Quota.Databases, Millis(u.CreatedAt))
		return taken(err)
	})
}

// UpdateUser changes a user in one transaction and returns the result.
func (s *Store) UpdateUser(ctx context.Context, id string, change func(*User) error) (User, error) {
	var u User
	err := s.Tx(ctx, func(tx *sql.Tx) (err error) {
		if u, err = one(ctx, tx, scanUser, "SELECT "+userColumns+" FROM users u WHERE id = ?", id); err != nil {
			return err
		}
		old := u
		if err := change(&u); err != nil {
			return err
		}
		if u.PasswordHash != old.PasswordHash || u.Role != old.Role {
			// A link that was made for the account as it was opens it no more.
			if _, err := tx.ExecContext(ctx, "DELETE FROM password_links WHERE user_id = ?", id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET username=?, email=?, password_hash=?, role=?, suspended=?,
			totp_secret=?, totp_enabled=?, quota_servers=?, quota_memory_mb=?, quota_cpu_percent=?, quota_disk_mb=?, quota_databases=? WHERE id=?`,
			u.Username, u.Email, u.PasswordHash, u.Role, u.Suspended, u.TOTPSecret, u.TOTPEnabled,
			u.Quota.Servers, u.Quota.MemoryMB, u.Quota.CPUPercent, u.Quota.DiskMB, u.Quota.Databases, id); err != nil {
			return taken(err)
		}
		return adminLeft(ctx, tx)
	})
	return u, err
}

func (s *Store) DeleteUser(ctx context.Context, id string) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		var owns bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM servers WHERE owner_id = ?)", id).Scan(&owns); err != nil {
			return err
		}
		if owns {
			return ErrOwnsServers
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM users WHERE id = ?", id)
		if err := affected(res, err); err != nil {
			return err
		}
		return adminLeft(ctx, tx)
	})
}

func adminLeft(ctx context.Context, tx *sql.Tx) error {
	var yes bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users WHERE role = 'admin' AND NOT suspended)").Scan(&yes)
	if err == nil && !yes {
		err = ErrLastAdmin
	}
	return err
}

// Usage sums what the servers of each owner may use.
func (s *Store) Usage(ctx context.Context) (map[string]api.Quota, error) {
	type row struct {
		id string
		q  api.Quota
	}
	rows, err := all(ctx, s.R, func(s scanner) (r row, err error) {
		return r, s.Scan(&r.id, &r.q.Servers, &r.q.MemoryMB, &r.q.CPUPercent, &r.q.DiskMB, &r.q.Databases)
	}, `SELECT owner_id, count(*), sum(memory_mb), sum(cpu_percent), sum(disk_mb),
		(SELECT count(*) FROM databases d JOIN servers o ON o.id = d.server_id WHERE o.owner_id = s.owner_id)
		FROM servers s GROUP BY owner_id`)
	m := make(map[string]api.Quota, len(rows))
	for _, r := range rows {
		m[r.id] = r.q
	}
	return m, err
}

func usageOf(ctx context.Context, q querier, userID string) (api.Quota, error) {
	return one(ctx, q, func(s scanner) (u api.Quota, err error) {
		return u, s.Scan(&u.Servers, &u.MemoryMB, &u.CPUPercent, &u.DiskMB, &u.Databases)
	}, `SELECT count(*), coalesce(sum(memory_mb),0), coalesce(sum(cpu_percent),0), coalesce(sum(disk_mb),0),
		(SELECT count(*) FROM databases d JOIN servers o ON o.id = d.server_id WHERE o.owner_id = ?1)
		FROM servers WHERE owner_id = ?1`, userID)
}

func (s *Store) UsageOf(ctx context.Context, userID string) (api.Quota, error) {
	return usageOf(ctx, s.R, userID)
}

func (s *Store) TouchLogin(ctx context.Context, id string, at time.Time) error {
	_, err := s.W.ExecContext(ctx, "UPDATE users SET last_login_at = ? WHERE id = ?", Millis(at), id)
	return err
}

// UseTOTPStep marks a TOTP time step as spent. It reports false when that step
// or a later one was already used, so a code that was seen cannot be replayed.
func (s *Store) UseTOTPStep(ctx context.Context, id string, step int64) (bool, error) {
	res, err := s.W.ExecContext(ctx, "UPDATE users SET totp_last_step = ?1 WHERE id = ?2 AND totp_last_step < ?1", step, id)
	return used(res, err)
}

func (s *Store) SetRecoveryCodes(ctx context.Context, userID string, hashes []string) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM recovery_codes WHERE user_id = ?", userID); err != nil {
			return err
		}
		for _, h := range hashes {
			if _, err := tx.ExecContext(ctx, "INSERT INTO recovery_codes (user_id, code_hash) VALUES (?,?)", userID, h); err != nil {
				return err
			}
		}
		return nil
	})
}

// UseRecoveryCode spends a code; it reports false when there is no such code.
func (s *Store) UseRecoveryCode(ctx context.Context, userID, hash string) (bool, error) {
	res, err := s.W.ExecContext(ctx, "DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?", userID, hash)
	return used(res, err)
}

func used(res sql.Result, err error) (bool, error) {
	err = affected(res, err)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}
