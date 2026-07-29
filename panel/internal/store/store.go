package store

import (
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB *sql.DB
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	// SQLite allows only one writer at a time; concurrent agent heartbeats
	// hit "database is locked" under the default rollback journal with
	// multiple connections. WAL lets readers proceed during a write, and
	// capping to one connection serializes writes instead of erroring.
	if _, err := db.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		return nil, fmt.Errorf("enable WAL: %w", err)
	}
	if _, err := db.Exec(`PRAGMA busy_timeout=5000`); err != nil {
		return nil, fmt.Errorf("set busy_timeout: %w", err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{DB: db}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) migrate() error {
	_, err := s.DB.Exec(`
		CREATE TABLE IF NOT EXISTS nodes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			address TEXT NOT NULL,
			token TEXT NOT NULL,
			capacity_mb INTEGER NOT NULL DEFAULT 0,
			last_heartbeat_at DATETIME
		);

		CREATE TABLE IF NOT EXISTS servers (
			id TEXT NOT NULL,
			node_id INTEGER NOT NULL REFERENCES nodes(id),
			name TEXT NOT NULL,
			command TEXT NOT NULL,
			workdir TEXT,
			memory_mb INTEGER,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (node_id, id)
		);

		CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			email TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'admin',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS sessions (
			token TEXT PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id),
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS plugins (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			webhook_url TEXT NOT NULL,
			secret TEXT NOT NULL,
			events TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`)
	if err != nil {
		return err
	}
	// Additive migration for DBs created before the role column existed;
	// SQLite has no "ADD COLUMN IF NOT EXISTS", so ignore the duplicate-column error.
	_, err = s.DB.Exec(`ALTER TABLE users ADD COLUMN role TEXT NOT NULL DEFAULT 'admin'`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	_, err = s.DB.Exec(`ALTER TABLE nodes ADD COLUMN capacity_mb INTEGER NOT NULL DEFAULT 0`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	return nil
}

func (s *Store) Close() error {
	return s.DB.Close()
}

var ErrNodeNotFound = fmt.Errorf("node not found")

func (s *Store) GetNodeAgent(id string) (address, token string, err error) {
	row := s.DB.QueryRow(`SELECT address, token FROM nodes WHERE id = ?`, id)
	if err := row.Scan(&address, &token); err != nil {
		if err == sql.ErrNoRows {
			return "", "", ErrNodeNotFound
		}
		return "", "", err
	}
	return address, token, nil
}

func (s *Store) SaveServerCatalog(nodeID, id, name, commandJSON, workdir string, memoryMB int) error {
	_, err := s.DB.Exec(
		`INSERT INTO servers (id, node_id, name, command, workdir, memory_mb)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(node_id, id) DO UPDATE SET name=excluded.name, command=excluded.command, workdir=excluded.workdir, memory_mb=excluded.memory_mb`,
		id, nodeID, name, commandJSON, workdir, memoryMB,
	)
	return err
}
