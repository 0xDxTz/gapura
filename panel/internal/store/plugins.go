package store

import (
	"encoding/json"
	"fmt"
)

var ErrPluginNotFound = fmt.Errorf("plugin not found")

type Plugin struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	WebhookURL string   `json:"webhook_url"`
	Secret     string   `json:"secret,omitempty"`
	Events     []string `json:"events"`
	Enabled    bool     `json:"enabled"`
}

func (s *Store) CreatePlugin(name, webhookURL, secret string, events []string) (Plugin, error) {
	eventsJSON, err := json.Marshal(events)
	if err != nil {
		return Plugin{}, err
	}
	res, err := s.DB.Exec(
		`INSERT INTO plugins (name, webhook_url, secret, events, enabled) VALUES (?, ?, ?, ?, 1)`,
		name, webhookURL, secret, string(eventsJSON),
	)
	if err != nil {
		return Plugin{}, err
	}
	id, _ := res.LastInsertId()
	return Plugin{ID: id, Name: name, WebhookURL: webhookURL, Events: events, Enabled: true}, nil
}

func (s *Store) ListPlugins() ([]Plugin, error) {
	rows, err := s.DB.Query(`SELECT id, name, webhook_url, events, enabled FROM plugins ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	plugins := []Plugin{}
	for rows.Next() {
		var p Plugin
		var eventsJSON string
		var enabled int
		if err := rows.Scan(&p.ID, &p.Name, &p.WebhookURL, &eventsJSON, &enabled); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(eventsJSON), &p.Events)
		p.Enabled = enabled != 0
		plugins = append(plugins, p)
	}
	return plugins, nil
}

// PluginsForEvent returns enabled plugins subscribed to eventType, either
// explicitly or via a "*" wildcard subscription.
func (s *Store) PluginsForEvent(eventType string) ([]Plugin, error) {
	rows, err := s.DB.Query(`SELECT id, name, webhook_url, secret, events FROM plugins WHERE enabled = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Plugin
	for rows.Next() {
		var p Plugin
		var eventsJSON string
		if err := rows.Scan(&p.ID, &p.Name, &p.WebhookURL, &p.Secret, &eventsJSON); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(eventsJSON), &p.Events)
		for _, e := range p.Events {
			if e == eventType || e == "*" {
				p.Enabled = true
				out = append(out, p)
				break
			}
		}
	}
	return out, nil
}

func (s *Store) DeletePlugin(id string) error {
	res, err := s.DB.Exec(`DELETE FROM plugins WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrPluginNotFound
	}
	return nil
}
