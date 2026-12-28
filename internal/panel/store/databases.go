package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/0xDxTz/game-panel/internal/api"
)

// ErrInUse means that something still depends on what should be deleted.
var ErrInUse = errors.New("still in use")

// DatabaseHost is a MySQL or MariaDB server on which games get databases.
type DatabaseHost struct {
	api.DatabaseHost
	Password string // sealed
}

const selectHost = `SELECT h.id, h.name, h.host, h.port, h.username, h.password, h.public_host, h.max_databases, h.created_at,
	(SELECT count(*) FROM databases WHERE host_id = h.id AND server_id IS NOT NULL),
	(SELECT count(*) FROM databases WHERE host_id = h.id AND server_id IS NULL)
	FROM database_hosts h `

func scanHost(sc scanner) (DatabaseHost, error) {
	var h DatabaseHost
	var created int64
	err := sc.Scan(&h.ID, &h.Name, &h.Host, &h.Port, &h.Username, &h.Password, &h.PublicHost, &h.MaxDatabases, &created,
		&h.Databases, &h.Leftover)
	h.CreatedAt = FromMillis(created)
	return h, err
}

func (s *Store) ListDatabaseHosts(ctx context.Context) ([]DatabaseHost, error) {
	return all(ctx, s.R, scanHost, selectHost+"ORDER BY h.name")
}

func (s *Store) GetDatabaseHost(ctx context.Context, id string) (DatabaseHost, error) {
	return one(ctx, s.R, scanHost, selectHost+"WHERE h.id = ?", id)
}

func (s *Store) CreateDatabaseHost(ctx context.Context, h DatabaseHost) error {
	_, err := s.W.ExecContext(ctx, `INSERT INTO database_hosts (id, name, host, port, username, password, public_host, max_databases, created_at)
		VALUES (?,?,?,?,?,?,?,?,?)`, h.ID, h.Name, h.Host, h.Port, h.Username, h.Password, h.PublicHost, h.MaxDatabases, Millis(h.CreatedAt))
	return taken(err)
}

func (s *Store) UpdateDatabaseHost(ctx context.Context, h DatabaseHost) error {
	res, err := s.W.ExecContext(ctx, `UPDATE database_hosts SET name=?, host=?, port=?, username=?, password=?, public_host=?, max_databases=?
		WHERE id=?`, h.Name, h.Host, h.Port, h.Username, h.Password, h.PublicHost, h.MaxDatabases, h.ID)
	return taken(affected(res, err))
}

// DeleteDatabaseHost fails with ErrInUse while servers have databases there.
// Leftovers do not hold it back: the host may be gone for good.
func (s *Store) DeleteDatabaseHost(ctx context.Context, id string) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		h, err := one(ctx, tx, scanHost, selectHost+"WHERE h.id = ?", id)
		if err != nil {
			return err
		}
		if h.Databases > 0 {
			return ErrInUse
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM databases WHERE host_id = ?", id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM database_hosts WHERE id = ?", id)
		return err
	})
}

// Database is one database of a server.
type Database struct {
	api.Database // Password is empty; Host is what games connect to
	ServerID     string
	Sealed       string // the password
}

const selectDatabase = `SELECT d.id, coalesce(d.server_id,''), d.name, d.username, d.password, d.created_at,
	h.id, h.name, coalesce(nullif(h.public_host,''), h.host), h.port
	FROM databases d JOIN database_hosts h ON h.id = d.host_id `

func scanDatabase(sc scanner) (Database, error) {
	var d Database
	var created int64
	err := sc.Scan(&d.ID, &d.ServerID, &d.Name, &d.Username, &d.Sealed, &created, &d.HostID, &d.HostName, &d.Host, &d.Port)
	d.CreatedAt = FromMillis(created)
	return d, err
}

func (s *Store) ListDatabases(ctx context.Context, serverID string) ([]Database, error) {
	return all(ctx, s.R, scanDatabase, selectDatabase+"WHERE d.server_id = ? ORDER BY d.name", serverID)
}

func (s *Store) GetDatabase(ctx context.Context, serverID, id string) (Database, error) {
	return one(ctx, s.R, scanDatabase, selectDatabase+"WHERE d.id = ? AND d.server_id = ?", id, serverID)
}

// LeftoverDatabases lists what is still to be dropped.
func (s *Store) LeftoverDatabases(ctx context.Context) ([]Database, error) {
	return all(ctx, s.R, scanDatabase, selectDatabase+"WHERE d.server_id IS NULL ORDER BY d.host_id, d.created_at")
}

// CreateDatabase stores a database unless that exceeds the quota of the
// server's owner (a *QuotaError; not checked when free) or the host is full
// (ErrNoRoom). ErrNotFound means that the server or host is gone.
func (s *Store) CreateDatabase(ctx context.Context, d Database, free bool) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		owner, err := one(ctx, tx, scanUser, "SELECT "+userColumns+" FROM users u JOIN servers s ON s.owner_id = u.id WHERE s.id = ?", d.ServerID)
		if err != nil {
			return err
		}
		if !free && !owner.Admin() {
			use, err := usageOf(ctx, tx, owner.ID)
			if err != nil {
				return err
			}
			if use.Databases+1 > owner.Quota.Databases {
				return &QuotaError{"databases", owner.Quota.Databases, use.Databases + 1}
			}
		}
		h, err := one(ctx, tx, scanHost, selectHost+"WHERE h.id = ?", d.HostID)
		if err != nil {
			return err
		}
		if h.MaxDatabases > 0 && h.Databases >= h.MaxDatabases {
			return ErrNoRoom
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO databases (id, server_id, host_id, name, username, password, created_at) VALUES (?,?,?,?,?,?,?)",
			d.ID, d.ServerID, d.HostID, d.Name, d.Username, d.Sealed, Millis(d.CreatedAt))
		return taken(err)
	})
}

func (s *Store) SetDatabasePassword(ctx context.Context, id, sealed string) error {
	res, err := s.W.ExecContext(ctx, "UPDATE databases SET password = ? WHERE id = ?", sealed, id)
	return affected(res, err)
}

// ReleaseDatabase takes a database from its server; it is dropped later.
func (s *Store) ReleaseDatabase(ctx context.Context, id string) error {
	res, err := s.W.ExecContext(ctx, "UPDATE databases SET server_id = NULL WHERE id = ?", id)
	return affected(res, err)
}

func (s *Store) DeleteDatabase(ctx context.Context, id string) error {
	_, err := s.W.ExecContext(ctx, "DELETE FROM databases WHERE id = ?", id)
	return err
}
