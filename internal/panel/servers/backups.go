package servers

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

var system = core.Actor{Name: "system"}

func backupPath(b store.Backup) string {
	return nodePath(b.ServerID) + "/backups/" + url.PathEscape(b.ID)
}

func (s *Service) backups(w http.ResponseWriter, c call) error {
	list, err := s.Store.ListBackups(c.Context(), c.srv.ID)
	if err != nil {
		return err
	}
	out := make([]api.Backup, len(list))
	for i, b := range list {
		out[i] = b.Backup
	}
	return httpx.OK(w, out)
}

func (s *Service) createBackup(w http.ResponseWriter, c call) error {
	var req api.CreateBackupRequest
	if err := httpx.Decode(c.Request, &req); err != nil {
		return err
	}
	if req.Location != "" && req.Location != "node" {
		return httpx.Invalid("Backups can only stay on the node here.", map[string]string{"location": "Must be node."})
	}
	b, err := s.CreateBackup(c.Context(), c.actor, c.srv.ID, req.Name, "", 0)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, b)
}

// CreateBackup implements core.Servers.
func (s *Service) CreateBackup(ctx context.Context, a core.Actor, serverID, name, scheduleID string, keep int) (api.Backup, error) {
	srv, _, err := s.access(ctx, a, serverID, api.PermBackupsWrite)
	if err != nil {
		return api.Backup{}, err
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	if strings.TrimSpace(name) == "" {
		name = "Backup " + now.Format("2006-01-02 15:04") + " UTC"
	}
	name, msg := httpx.CleanName(name)
	if msg != "" {
		return api.Backup{}, httpx.Invalid(msg, map[string]string{"name": msg})
	}
	if _, err := s.Nodes.Client(srv.NodeID, srv.NodeName); err != nil {
		return api.Backup{}, err
	}
	b := store.Backup{ServerID: srv.ID, ScheduleID: scheduleID, Keep: keep,
		Backup: api.Backup{ID: store.NewID(), Name: name, State: "running", Location: "node", CreatedBy: a.Name, CreatedAt: now}}
	if err := s.Store.CreateBackup(ctx, b); errors.Is(err, store.ErrLimit) {
		return api.Backup{}, httpx.Conflict("A backup of this server is already running.")
	} else if err != nil {
		return api.Backup{}, err
	}
	if err := s.post(ctx, srv, "/backups", nodeapi.BackupRequest{BackupID: b.ID}); err != nil {
		// Nothing was started, so nothing should stay in the list.
		if e := s.Store.DeleteBackup(context.WithoutCancel(ctx), b.ID); e != nil {
			slog.Error("removing a failed backup failed", "err", e)
		}
		return api.Backup{}, err
	}
	s.hub.server(api.Frame{Type: "backup", ServerID: srv.ID, Backup: &b.Backup})
	s.record(ctx, a, "backup.create", srv, map[string]any{"backup_id": b.ID, "name": b.Name})
	return b.Backup, nil
}

func (s *Service) backup(c call) (store.Backup, error) {
	b, err := s.Store.GetBackup(c.Context(), c.srv.ID, c.PathValue("bid"))
	if errors.Is(err, store.ErrNotFound) {
		err = httpx.NotFound("Backup")
	}
	return b, err
}

func (s *Service) updateBackup(w http.ResponseWriter, c call) error {
	var req api.UpdateBackupRequest
	if err := httpx.Decode(c.Request, &req); err != nil {
		return err
	}
	if req.Name != nil {
		name, msg := httpx.CleanName(*req.Name)
		if msg != "" {
			return httpx.Invalid(msg, map[string]string{"name": msg})
		}
		req.Name = &name
	}
	b, err := s.Store.UpdateBackup(c.Context(), c.srv.ID, c.PathValue("bid"), req)
	if errors.Is(err, store.ErrNotFound) {
		return httpx.NotFound("Backup")
	}
	if err != nil {
		return err
	}
	s.hub.server(api.Frame{Type: "backup", ServerID: c.srv.ID, Backup: &b.Backup})
	s.record1(c, "backup.update", map[string]any{"backup_id": b.ID, "name": b.Name, "locked": b.Locked})
	return httpx.OK(w, b.Backup)
}

func (s *Service) deleteBackup(w http.ResponseWriter, c call) error {
	b, err := s.backup(c)
	if err != nil {
		return err
	}
	if b.Locked {
		return httpx.Conflict("This backup is locked. Unlock it first.")
	}
	if b.State == "running" {
		return httpx.Conflict("This backup is still being made.")
	}
	if err := s.dropBackup(c.Context(), c.srv, b); err != nil {
		return err
	}
	s.record1(c, "backup.delete", map[string]any{"backup_id": b.ID, "name": b.Name})
	return httpx.NoContent(w)
}

func (s *Service) dropBackup(ctx context.Context, srv store.Server, b store.Backup) error {
	n, err := s.Nodes.Client(srv.NodeID, srv.NodeName)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := n.Do(ctx, "DELETE", backupPath(b), nil, nil); err != nil && !isNotFound(err) {
		return err
	}
	if err := s.Store.DeleteBackup(ctx, b.ID); err != nil {
		return err
	}
	s.hub.server(api.Frame{Type: "backup_deleted", ServerID: srv.ID, Backup: &b.Backup})
	return nil
}

func (s *Service) ready(c call) (store.Backup, error) {
	b, err := s.backup(c)
	if err == nil && b.State != "ready" {
		err = httpx.Conflict("This backup is not complete.")
	}
	return b, err
}

func (s *Service) downloadBackup(w http.ResponseWriter, c call) error {
	b, err := s.ready(c)
	if err != nil {
		return err
	}
	file := strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(c.srv.Name+" "+b.Name) + ".tar.zst"
	header := http.Header{
		"Content-Type":        {"application/zstd"},
		"Content-Disposition": {mime.FormatMediaType("attachment", map[string]string{"filename": file})},
	}
	return s.proxy(w, c, backupPath(b), header, func() {
		if c.Header.Get("Range") == "" {
			s.record1(c, "backup.download", map[string]any{"backup_id": b.ID, "name": b.Name})
		}
	})
}

func (s *Service) restoreBackup(w http.ResponseWriter, c call) error {
	var req api.RestoreBackupRequest
	if err := httpx.Decode(c.Request, &req); err != nil {
		return err
	}
	b, err := s.ready(c)
	if err != nil {
		return err
	}
	if state := s.state(c.srv); active(state) || state == "sleeping" || state == "installing" {
		return httpx.Conflict("Stop the server before restoring a backup.")
	}
	if err := s.post(c.Context(), c.srv, "/backups/"+url.PathEscape(b.ID)+"/restore", nodeapi.RestoreRequest{Wipe: req.Wipe}); err != nil {
		return err
	}
	s.record1(c, "backup.restore", map[string]any{"backup_id": b.ID, "name": b.Name, "wipe": req.Wipe})
	return accepted(w)
}

// ---------- results from the node ----------

func (s *Service) backupDone(nodeID string, r nodeapi.BackupResult) {
	failure := ""
	if !r.OK {
		if failure = r.Error; failure == "" {
			failure = "The node did not say why."
		}
	}
	b, err := s.Store.FinishBackup(s.ctx, nodeID, r.BackupID, failure, r.SizeBytes, r.SHA256, time.Now())
	if errors.Is(err, store.ErrNotFound) {
		return // reported twice, or the server is gone
	}
	if err != nil {
		slog.Error("saving a backup result failed", "backup", r.BackupID, "err", err)
		return
	}
	s.hub.server(api.Frame{Type: "backup", ServerID: b.ServerID, Backup: &b.Backup})
	srv, err := s.Store.GetServer(s.ctx, b.ServerID, "")
	if err != nil {
		return
	}
	if failure != "" {
		s.record(s.ctx, system, "backup.failed", srv, map[string]any{"backup_id": b.ID, "name": b.Name, "error": failure})
		return
	}
	s.record(s.ctx, system, "backup.done", srv, map[string]any{"backup_id": b.ID, "name": b.Name, "size_bytes": b.SizeBytes})
	if b.ScheduleID != "" && b.Keep > 0 {
		go s.rotate(srv, b) // deleting must not hold up the node's event stream
	}
}

func (s *Service) rotate(srv store.Server, b store.Backup) {
	list, err := s.Store.Rotated(s.ctx, srv.ID, b.ScheduleID, b.Keep)
	if err != nil {
		slog.Error("rotating backups failed", "server", srv.ID, "err", err)
		return
	}
	for _, old := range list {
		if err := s.dropBackup(s.ctx, srv, old); err != nil {
			slog.Warn("deleting an old backup failed; the next one tries again", "server", srv.ID, "backup", old.ID, "err", err)
			return
		}
		s.record(s.ctx, system, "backup.delete", srv, map[string]any{"backup_id": old.ID, "name": old.Name})
	}
}

func (s *Service) restoreDone(nodeID, serverID string, r nodeapi.BackupResult) {
	srv, err := s.Store.GetServer(s.ctx, serverID, "")
	if err != nil || srv.NodeID != nodeID {
		return
	}
	failure := ""
	if !r.OK {
		if failure = r.Error; failure == "" {
			failure = "The node did not say why."
		}
	}
	b, err := s.Store.GetBackup(s.ctx, srv.ID, r.BackupID)
	if err != nil {
		b.Backup = api.Backup{ID: r.BackupID} // deleted while it was being restored
	}
	s.hub.server(api.Frame{Type: "restore", ServerID: srv.ID, Backup: &b.Backup, Message: failure})
	if failure == "" {
		s.record(s.ctx, system, "backup.restored", srv, map[string]any{"backup_id": r.BackupID})
	} else {
		s.record(s.ctx, system, "backup.restore_failed", srv, map[string]any{"backup_id": r.BackupID, "error": failure})
	}
}

// settleBackups asks a node that came back how the backups ended whose result
// the panel missed.
func (s *Service) settleBackups(nodeID string) {
	list, err := s.Store.RunningBackups(s.ctx, nodeID)
	if err != nil || len(list) == 0 {
		return
	}
	n, err := s.Nodes.Client(nodeID, "")
	if err != nil {
		return
	}
	for _, b := range list {
		// A very young one may not have reached the node yet.
		select {
		case <-time.After(time.Until(b.CreatedAt.Add(2 * callTimeout))):
		case <-n.Done():
			return
		}
		size, sum, err := n.Stat(s.ctx, backupPath(b))
		switch {
		case err == nil:
			s.backupDone(nodeID, nodeapi.BackupResult{BackupID: b.ID, OK: true, SizeBytes: size, SHA256: sum})
		case isNotFound(err):
			s.backupDone(nodeID, nodeapi.BackupResult{BackupID: b.ID, Error: "The node was restarted before the backup was complete."})
		} // anything else: it is still running and an event will follow
	}
}
