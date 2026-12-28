package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

type Backup struct {
	api.Backup
	ServerID   string
	ScheduleID string // "" = made by a person, never rotated
	Keep       int
	ObjectKey  string // in the bucket, when Location is s3
}

const backupColumns = `id, server_id, name, state, error, size_bytes, sha256, locked, created_by,
	coalesce(schedule_id,''), keep, location, object_key, created_at, completed_at`

func scanBackup(sc scanner) (Backup, error) {
	var b Backup
	var created int64
	var completed sql.NullInt64
	err := sc.Scan(&b.ID, &b.ServerID, &b.Name, &b.State, &b.Error, &b.SizeBytes, &b.SHA256, &b.Locked, &b.CreatedBy,
		&b.ScheduleID, &b.Keep, &b.Location, &b.ObjectKey, &created, &completed)
	b.CreatedAt, b.CompletedAt = FromMillis(created), FromNullMillis(completed)
	return b, err
}

func (s *Store) ListBackups(ctx context.Context, serverID string) ([]Backup, error) {
	return all(ctx, s.R, scanBackup, "SELECT "+backupColumns+" FROM backups WHERE server_id = ? ORDER BY created_at DESC, id", serverID)
}

func (s *Store) GetBackup(ctx context.Context, serverID, id string) (Backup, error) {
	return one(ctx, s.R, scanBackup, "SELECT "+backupColumns+" FROM backups WHERE id = ? AND server_id = ?", id, serverID)
}

// RunningBackups lists the unfinished backups of a node's servers.
func (s *Store) RunningBackups(ctx context.Context, nodeID string) ([]Backup, error) {
	return all(ctx, s.R, scanBackup, "SELECT "+backupColumns+` FROM backups WHERE state = 'running'
		AND server_id IN (SELECT id FROM servers WHERE node_id = ?)`, nodeID)
}

// CreateBackup stores a running backup, or fails with ErrLimit while another
// one of the same server is running.
func (s *Store) CreateBackup(ctx context.Context, b Backup) error {
	if b.Location == "" {
		b.Location = "node"
	}
	var schedule any
	if b.ScheduleID != "" {
		schedule = b.ScheduleID
	}
	res, err := s.W.ExecContext(ctx, `INSERT INTO backups (id, server_id, name, state, created_by, schedule_id, keep, location, object_key, created_at)
		SELECT ?,?,?,'running',?,?,?,?,?,? WHERE NOT EXISTS (SELECT 1 FROM backups WHERE server_id = ? AND state = 'running')`,
		b.ID, b.ServerID, b.Name, b.CreatedBy, schedule, b.Keep, b.Location, b.ObjectKey, Millis(b.CreatedAt), b.ServerID)
	if ok, err := used(res, err); err != nil || ok {
		return err
	}
	return ErrLimit
}

// FinishBackup records a result once; ErrNotFound means there was no such
// running backup on that node, e.g. because the event arrived twice.
func (s *Store) FinishBackup(ctx context.Context, nodeID, id string, failure string, size int64, sha256 string, at time.Time) (Backup, error) {
	state := "ready"
	if failure != "" {
		state = "failed"
	}
	return one(ctx, s.W, scanBackup, `UPDATE backups SET state=?, error=?, size_bytes=?, sha256=?, completed_at=?
		WHERE id=? AND state='running' AND server_id IN (SELECT id FROM servers WHERE node_id=?)
		RETURNING `+backupColumns, state, failure, size, sha256, Millis(at), id, nodeID)
}

func (s *Store) UpdateBackup(ctx context.Context, serverID, id string, r api.UpdateBackupRequest) (Backup, error) {
	return one(ctx, s.W, scanBackup, `UPDATE backups SET name=coalesce(?,name), locked=coalesce(?,locked)
		WHERE id=? AND server_id=? RETURNING `+backupColumns, r.Name, r.Locked, id, serverID)
}

func (s *Store) DeleteBackup(ctx context.Context, id string) error {
	_, err := s.W.ExecContext(ctx, "DELETE FROM backups WHERE id = ?", id)
	return err
}

// Rotated lists the finished, unlocked backups of a schedule beyond the newest keep.
func (s *Store) Rotated(ctx context.Context, serverID, scheduleID string, keep int) ([]Backup, error) {
	return all(ctx, s.R, scanBackup, "SELECT "+backupColumns+` FROM backups
		WHERE server_id = ? AND schedule_id = ? AND NOT locked AND state <> 'running'
		ORDER BY state = 'ready' DESC, created_at DESC, id LIMIT -1 OFFSET ?`, serverID, scheduleID, keep)
}
