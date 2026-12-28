package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

// Webhook is an api.Webhook plus its signing secret or bot token, sealed with the instance key.
type Webhook struct {
	api.Webhook
	SealedSecret string
}

const webhookColumns = "id, name, url, format, chat_id, events, enabled, secret, last_status, last_sent_at, created_at"

func scanWebhook(sc scanner) (Webhook, error) {
	var w Webhook
	var events string
	var sent sql.NullInt64
	var created int64
	if err := sc.Scan(&w.ID, &w.Name, &w.URL, &w.Format, &w.ChatID, &events, &w.Enabled, &w.SealedSecret, &w.LastStatus, &sent, &created); err != nil {
		return w, err
	}
	w.LastSentAt, w.CreatedAt = FromNullMillis(sent), FromMillis(created)
	return w, json.Unmarshal([]byte(events), &w.Events)
}

func (s *Store) ListWebhooks(ctx context.Context) ([]Webhook, error) {
	return all(ctx, s.R, scanWebhook, "SELECT "+webhookColumns+" FROM webhooks ORDER BY created_at, id")
}

func (s *Store) GetWebhook(ctx context.Context, id string) (Webhook, error) {
	return one(ctx, s.R, scanWebhook, "SELECT "+webhookColumns+" FROM webhooks WHERE id = ?", id)
}

func (s *Store) CreateWebhook(ctx context.Context, w Webhook) error {
	events, err := json.Marshal(w.Events)
	if err != nil {
		return err
	}
	_, err = s.W.ExecContext(ctx, `INSERT INTO webhooks (id, name, url, format, chat_id, events, enabled, secret, created_at)
		VALUES (?,?,?,?,?,?,?,?,?)`, w.ID, w.Name, w.URL, w.Format, w.ChatID, string(events), w.Enabled, w.SealedSecret, Millis(w.CreatedAt))
	return err
}

// UpdateWebhook replaces what a person can edit. An empty sealedSecret keeps
// the saved one.
func (s *Store) UpdateWebhook(ctx context.Context, id string, r api.SaveWebhookRequest, sealedSecret string) error {
	events, err := json.Marshal(r.Events)
	if err != nil {
		return err
	}
	res, err := s.W.ExecContext(ctx, `UPDATE webhooks SET name=?, url=?, format=?, chat_id=?, events=?, enabled=?,
		secret=coalesce(nullif(?,''),secret) WHERE id=?`, r.Name, r.URL, r.Format, r.ChatID, string(events), r.Enabled, sealedSecret, id)
	return affected(res, err)
}

func (s *Store) DeleteWebhook(ctx context.Context, id string) error {
	res, err := s.W.ExecContext(ctx, "DELETE FROM webhooks WHERE id = ?", id)
	return affected(res, err)
}

func (s *Store) SetWebhookStatus(ctx context.Context, id, status string, at time.Time) error {
	_, err := s.W.ExecContext(ctx, "UPDATE webhooks SET last_status=?, last_sent_at=? WHERE id=?", status, Millis(at), id)
	return err
}

// affected turns "no row matched" into ErrNotFound.
func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return ErrNotFound
}
