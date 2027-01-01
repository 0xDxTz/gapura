// Package store owns the SQLite database: opening, migrations, and queries
// (one file per aggregate). SQLite allows a single writer, so writes go through
// W (one connection) and reads through R (a small pool).
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"sort"
	"time"

	_ "modernc.org/sqlite" // driver
)

//go:embed migrations/*.sql
var migrations embed.FS

// ErrNotFound is returned by single-row lookups.
var ErrNotFound = errors.New("not found")

type Store struct {
	W *sql.DB
	R *sql.DB
}

func Open(ctx context.Context, path string) (*Store, error) {
	open := func(conns int, extra string) (*sql.DB, error) {
		dsn := "file:" + (&url.URL{Path: path}).EscapedPath() +
			"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)" + extra
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(conns)
		return db, db.PingContext(ctx)
	}
	w, err := open(1, "&_pragma=journal_mode(WAL)&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	s := &Store{W: w}
	if err := s.migrate(ctx); err != nil {
		w.Close()
		return nil, err
	}
	if s.R, err = open(4, "&_pragma=query_only(1)"); err != nil {
		w.Close()
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) Close() error { return errors.Join(s.R.Close(), s.W.Close()) }

// Tx runs fn in a write transaction.
func (s *Store) Tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// migrate applies migrations/NNNN_*.sql in order, each in its own transaction,
// tracking progress in PRAGMA user_version. Never edit a released migration.
func (s *Store) migrate(ctx context.Context) error {
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	var have int
	if err := s.W.QueryRowContext(ctx, "PRAGMA user_version").Scan(&have); err != nil {
		return err
	}
	if have > len(names) {
		return fmt.Errorf("database was written by a newer version (schema %d, this binary knows %d)", have, len(names))
	}
	for i := have; i < len(names); i++ {
		body, err := migrations.ReadFile(names[i])
		if err != nil {
			return err
		}
		if err := s.Tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, string(body)); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1))
			return err
		}); err != nil {
			return fmt.Errorf("migration %s: %w", names[i], err)
		}
	}
	return nil
}

// Schema is the version of the database that this program works with.
func Schema() int {
	names, _ := fs.Glob(migrations, "migrations/*.sql") // the pattern is valid
	return len(names)
}

// Millis and FromMillis convert the timestamp columns.
func Millis(t time.Time) int64      { return t.UnixMilli() }
func FromMillis(ms int64) time.Time { return time.UnixMilli(ms).UTC() }
func FromNullMillis(ms sql.NullInt64) *time.Time {
	if !ms.Valid {
		return nil
	}
	t := FromMillis(ms.Int64)
	return &t
}
