package store

import (
	"context"
	"encoding/json"
)

// RelaySetting is the key of api.Relay. Its ports are not for servers.
const RelaySetting = "relay"

// GetSetting reads an instance-wide setting into v, or returns ErrNotFound.
func (s *Store) GetSetting(ctx context.Context, key string, v any) error {
	raw, err := one(ctx, s.R, scanString, "SELECT value FROM settings WHERE key = ?", key)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), v)
}

// SetSetting saves v as JSON. Secrets inside must be sealed already.
func (s *Store) SetSetting(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.W.ExecContext(ctx, "INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, string(b))
	return err
}

func (s *Store) DeleteSetting(ctx context.Context, key string) error {
	_, err := s.W.ExecContext(ctx, "DELETE FROM settings WHERE key = ?", key)
	return err
}

func scanString(sc scanner) (v string, err error) { return v, sc.Scan(&v) }
