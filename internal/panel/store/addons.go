package store

import (
	"context"
	"encoding/json"
	"time"
)

// Addon is a plugin or mod the panel installed. What is really on disk is the
// node's business: a person can rename, replace or delete files at any time.
type Addon struct {
	ID, ServerID       string
	Source, ProjectID  string
	Slug, Name         string
	IconURL, URL       string // at the source
	VersionID, Version string
	Channel            string // release|beta|alpha
	PublishedAt        time.Time
	File               string // path from the server root while enabled
	SizeBytes          int64
	SHA512             string
	Dependency         bool     // came along with another one
	Needs              []string // Key of the add-ons it requires
	InstalledAt        time.Time
}

// Key names the project across sources.
func (a Addon) Key() string { return a.Source + ":" + a.ProjectID }

const selectAddon = `SELECT id, server_id, source, project_id, slug, name, icon_url, url, version_id, version, channel, published_at,
	file, size_bytes, sha512, dependency, needs, installed_at FROM addons `

func scanAddon(sc scanner) (a Addon, err error) {
	var published, installed int64
	var needs string
	err = sc.Scan(&a.ID, &a.ServerID, &a.Source, &a.ProjectID, &a.Slug, &a.Name, &a.IconURL, &a.URL, &a.VersionID, &a.Version, &a.Channel,
		&published, &a.File, &a.SizeBytes, &a.SHA512, &a.Dependency, &needs, &installed)
	if err == nil {
		err = json.Unmarshal([]byte(needs), &a.Needs)
	}
	a.PublishedAt, a.InstalledAt = time.UnixMilli(published).UTC(), time.UnixMilli(installed).UTC()
	return a, err
}

func (s *Store) ListAddons(ctx context.Context, serverID string) ([]Addon, error) {
	return all(ctx, s.R, scanAddon, selectAddon+"WHERE server_id = ? ORDER BY name COLLATE NOCASE, id", serverID)
}

func (s *Store) GetAddon(ctx context.Context, serverID, id string) (Addon, error) {
	return one(ctx, s.R, scanAddon, selectAddon+"WHERE server_id = ? AND id = ?", serverID, id)
}

// SaveAddon creates the add-on or replaces what is known about the same
// project on the same server. It returns the id, which stays the same then.
func (s *Store) SaveAddon(ctx context.Context, a Addon) (id string, err error) {
	needs, err := json.Marshal(append([]string{}, a.Needs...)) // [] rather than null
	if err != nil {
		return "", err
	}
	err = s.W.QueryRowContext(ctx, `INSERT INTO addons (id, server_id, source, project_id, slug, name, icon_url, url, version_id, version,
		channel, published_at, file, size_bytes, sha512, dependency, needs, installed_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT (server_id, source, project_id) DO UPDATE SET slug = excluded.slug, name = excluded.name,
		icon_url = excluded.icon_url, url = excluded.url, version_id = excluded.version_id, version = excluded.version, channel = excluded.channel,
		published_at = excluded.published_at, file = excluded.file, size_bytes = excluded.size_bytes, sha512 = excluded.sha512,
		dependency = excluded.dependency, needs = excluded.needs, installed_at = excluded.installed_at
		RETURNING id`,
		NewID(), a.ServerID, a.Source, a.ProjectID, a.Slug, a.Name, a.IconURL, a.URL, a.VersionID, a.Version, a.Channel,
		Millis(a.PublishedAt), a.File, a.SizeBytes, a.SHA512, a.Dependency, needs, Millis(a.InstalledAt)).Scan(&id)
	return id, err
}

func (s *Store) DeleteAddon(ctx context.Context, serverID, id string) error {
	res, err := s.W.ExecContext(ctx, "DELETE FROM addons WHERE server_id = ? AND id = ?", serverID, id)
	return affected(res, err)
}
