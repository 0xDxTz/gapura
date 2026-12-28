package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

// ErrLimit is returned when a create would exceed the given maximum.
var ErrLimit = errors.New("limit reached")

// Schedule is an api.Schedule (without NextRunAt, which is computed) plus the
// server it belongs to.
type Schedule struct {
	api.Schedule
	ServerID string
}

const scheduleColumns = "id, server_id, name, cron, timezone, enabled, only_online, steps, last_run_at, last_result"

func scanSchedule(sc scanner) (Schedule, error) {
	var c Schedule
	var steps string
	var last sql.NullInt64
	if err := sc.Scan(&c.ID, &c.ServerID, &c.Name, &c.Cron, &c.Timezone, &c.Enabled, &c.OnlyOnline, &steps, &last, &c.LastResult); err != nil {
		return c, err
	}
	c.LastRunAt = FromNullMillis(last)
	return c, json.Unmarshal([]byte(steps), &c.Steps)
}

func (s *Store) ListSchedules(ctx context.Context, serverID string) ([]Schedule, error) {
	return all(ctx, s.R, scanSchedule, "SELECT "+scheduleColumns+" FROM schedules WHERE server_id = ? ORDER BY name COLLATE NOCASE, id", serverID)
}

func (s *Store) EnabledSchedules(ctx context.Context) ([]Schedule, error) {
	return all(ctx, s.R, scanSchedule, "SELECT "+scheduleColumns+" FROM schedules WHERE enabled = 1 ORDER BY id")
}

func (s *Store) GetSchedule(ctx context.Context, serverID, id string) (Schedule, error) {
	return one(ctx, s.R, scanSchedule, "SELECT "+scheduleColumns+" FROM schedules WHERE id = ? AND server_id = ?", id, serverID)
}

// CreateSchedule fails with ErrLimit when the server already has max schedules.
func (s *Store) CreateSchedule(ctx context.Context, c Schedule, max int) error {
	steps, err := json.Marshal(c.Steps)
	if err != nil {
		return err
	}
	res, err := s.W.ExecContext(ctx, `INSERT INTO schedules (id, server_id, name, cron, timezone, enabled, only_online, steps)
		SELECT ?,?,?,?,?,?,?,? WHERE (SELECT count(*) FROM schedules WHERE server_id = ?) < ?`,
		c.ID, c.ServerID, c.Name, c.Cron, c.Timezone, c.Enabled, c.OnlyOnline, string(steps), c.ServerID, max)
	if ok, err := used(res, err); err != nil || ok {
		return err
	}
	return ErrLimit
}

func (s *Store) UpdateSchedule(ctx context.Context, c Schedule) error {
	steps, err := json.Marshal(c.Steps)
	if err != nil {
		return err
	}
	res, err := s.W.ExecContext(ctx, `UPDATE schedules SET name=?, cron=?, timezone=?, enabled=?, only_online=?, steps=?
		WHERE id=? AND server_id=?`, c.Name, c.Cron, c.Timezone, c.Enabled, c.OnlyOnline, string(steps), c.ID, c.ServerID)
	return affected(res, err)
}

func (s *Store) DeleteSchedule(ctx context.Context, serverID, id string) error {
	res, err := s.W.ExecContext(ctx, "DELETE FROM schedules WHERE id = ? AND server_id = ?", id, serverID)
	return affected(res, err)
}

// SetScheduleResult does nothing when the schedule was deleted meanwhile.
func (s *Store) SetScheduleResult(ctx context.Context, id string, at time.Time, result string) error {
	_, err := s.W.ExecContext(ctx, "UPDATE schedules SET last_run_at=?, last_result=? WHERE id=?", Millis(at), result, id)
	return err
}
