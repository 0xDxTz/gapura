package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

// ActivityFilter selects audit entries. Zero fields do not filter.
type ActivityFilter struct {
	ServerID string
	// Event keeps events starting with this prefix.
	Event string
	// VisibleTo keeps what this user may see: their own actions, and servers
	// they own or hold activity.read on.
	VisibleTo string
	Before    int64 // id cursor
	Limit     int
}

// InsertActivities stores the entries in one transaction and sets their IDs.
func (s *Store) InsertActivities(ctx context.Context, list []api.Activity) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO activity
			(event, actor_id, actor_name, server_id, server_name, ip, data, at) VALUES (?,?,?,?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		ids := make([]int64, len(list))
		for i, a := range list {
			data := []byte("{}")
			if len(a.Data) > 0 {
				if data, err = json.Marshal(a.Data); err != nil {
					return err
				}
			}
			res, err := stmt.ExecContext(ctx, a.Event, a.ActorID, a.ActorName, a.ServerID, a.ServerName, a.IP, string(data), Millis(a.At))
			if err != nil {
				return err
			}
			if ids[i], err = res.LastInsertId(); err != nil {
				return err
			}
		}
		for i := range list {
			list[i].ID = strconv.FormatInt(ids[i], 10)
		}
		return nil
	})
}

// ListActivity returns entries newest first.
func (s *Store) ListActivity(ctx context.Context, f ActivityFilter) ([]api.Activity, error) {
	where, args := []string{"1"}, []any{}
	add := func(cond string, a ...any) { where, args = append(where, cond), append(args, a...) }
	if f.ServerID != "" {
		add("server_id = ?", f.ServerID)
	}
	if f.Event != "" {
		add("substr(event, 1, length(?)) = ?", f.Event, f.Event)
	}
	if f.VisibleTo != "" {
		add(`(actor_id = ? OR server_id IN (
			SELECT id FROM servers WHERE owner_id = ?
			UNION
			SELECT m.server_id FROM members m, json_each(m.permissions) p WHERE m.user_id = ? AND p.value = ?))`,
			f.VisibleTo, f.VisibleTo, f.VisibleTo, api.PermActivityRead)
	}
	if f.Before > 0 {
		add("id < ?", f.Before)
	}
	return all(ctx, s.R, scanActivity, `SELECT id, event, actor_id, actor_name, server_id, server_name, ip, data, at
		FROM activity WHERE `+strings.Join(where, " AND ")+` ORDER BY id DESC LIMIT ?`, append(args, f.Limit)...)
}

func scanActivity(sc scanner) (api.Activity, error) {
	var a api.Activity
	var data string
	var at int64
	if err := sc.Scan(&a.ID, &a.Event, &a.ActorID, &a.ActorName, &a.ServerID, &a.ServerName, &a.IP, &data, &at); err != nil {
		return a, err
	}
	a.At = FromMillis(at)
	return a, json.Unmarshal([]byte(data), &a.Data)
}

// PruneActivity deletes entries older than before. Ids grow with time, so it
// only has to find the first entry worth keeping instead of scanning them all.
func (s *Store) PruneActivity(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.W.ExecContext(ctx, `DELETE FROM activity WHERE id <
		coalesce((SELECT id FROM activity WHERE at >= ? ORDER BY id LIMIT 1), 9223372036854775807)`, Millis(before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
