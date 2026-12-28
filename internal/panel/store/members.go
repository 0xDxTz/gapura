package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

const selectMember = `SELECT m.user_id, u.username, u.email, m.permissions, m.created_at
	FROM members m JOIN users u ON u.id = m.user_id WHERE m.server_id = ? `

func scanMember(sc scanner) (api.Member, error) {
	var m api.Member
	var perms string
	var created int64
	if err := sc.Scan(&m.UserID, &m.Username, &m.Email, &perms, &created); err != nil {
		return m, err
	}
	m.CreatedAt = FromMillis(created)
	return m, json.Unmarshal([]byte(perms), &m.Permissions)
}

func (s *Store) ListMembers(ctx context.Context, serverID string) ([]api.Member, error) {
	return all(ctx, s.R, scanMember, selectMember+"ORDER BY u.username", serverID)
}

func (s *Store) GetMember(ctx context.Context, serverID, userID string) (api.Member, error) {
	return one(ctx, s.R, scanMember, selectMember+"AND m.user_id = ?", serverID, userID)
}

func (s *Store) AddMember(ctx context.Context, serverID, userID string, perms []string, at time.Time) error {
	b, err := json.Marshal(perms)
	if err != nil {
		return err
	}
	_, err = s.W.ExecContext(ctx, "INSERT INTO members (server_id, user_id, permissions, created_at) VALUES (?,?,?,?)",
		serverID, userID, string(b), Millis(at))
	return taken(err)
}

func (s *Store) SetMember(ctx context.Context, serverID, userID string, perms []string) error {
	b, err := json.Marshal(perms)
	if err != nil {
		return err
	}
	res, err := s.W.ExecContext(ctx, "UPDATE members SET permissions = ? WHERE server_id = ? AND user_id = ?", string(b), serverID, userID)
	return affected(res, err)
}

func (s *Store) DeleteMember(ctx context.Context, serverID, userID string) error {
	res, err := s.W.ExecContext(ctx, "DELETE FROM members WHERE server_id = ? AND user_id = ?", serverID, userID)
	return affected(res, err)
}
