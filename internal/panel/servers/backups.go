package servers

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/nodes"
	"github.com/0xDxTz/game-panel/internal/panel/storage"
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
	if req.Location != "" && req.Location != "node" && req.Location != "s3" {
		return httpx.Invalid("Backups go to the node or to the backup storage.", map[string]string{"location": "Must be node or s3."})
	}
	b, err := s.startBackup(c.Context(), c.actor, c.srv.ID, req.Name, req.Location, "", 0)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, b)
}

// CreateBackup implements core.Servers.
func (s *Service) CreateBackup(ctx context.Context, a core.Actor, serverID, name, scheduleID string, keep int) (api.Backup, error) {
	return s.startBackup(ctx, a, serverID, name, "", scheduleID, keep)
}

// startBackup makes a backup in a place: node, s3, or "" for the default.
func (s *Service) startBackup(ctx context.Context, a core.Actor, serverID, name, place, scheduleID string, keep int) (api.Backup, error) {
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
	if err := s.roomForBackup(ctx, srv.ID, keep); err != nil {
		return api.Backup{}, err
	}
	if _, err := s.Nodes.Client(srv.NodeID, srv.NodeName); err != nil {
		return api.Backup{}, err
	}
	if place == "" {
		if place, err = s.Storage.Place(ctx); err != nil {
			return api.Backup{}, err
		}
	}
	b := store.Backup{ServerID: srv.ID, ScheduleID: scheduleID, Keep: keep,
		Backup: api.Backup{ID: store.NewID(), Name: name, State: "running", Location: "node", CreatedBy: a.Name, CreatedAt: now}}
	var bucket *storage.Client
	if place == "s3" {
		if bucket, err = s.Storage.Client(ctx); err != nil {
			return api.Backup{}, err
		}
		b.Location, b.ObjectKey = place, bucket.Key(srv.ID, b.ID)
	}
	if err := s.Store.CreateBackup(ctx, b); errors.Is(err, store.ErrLimit) {
		if srv.Moving() {
			return api.Backup{}, httpx.Conflict("The server is moving to another node. Back it up when that is done.")
		}
		return api.Backup{}, httpx.Conflict("A backup of this server is already running.")
	} else if err != nil {
		return api.Backup{}, err
	}
	req := nodeapi.BackupRequest{BackupID: b.ID}
	if bucket != nil {
		req.Upload, err = s.startUpload(ctx, bucket, srv, b)
	}
	if err == nil {
		err = s.post(ctx, srv, "/backups", req)
	}
	if err != nil {
		// Nothing was started, so nothing should stay in the list. With the row
		// the upload goes on the list of what to remove from the bucket.
		if e := s.Store.DeleteBackup(context.WithoutCancel(ctx), b.ID, true); e != nil && !errors.Is(e, store.ErrNotFound) {
			slog.Error("removing a failed backup failed", "err", e)
		}
		s.Storage.Sweep()
		return api.Backup{}, err
	}
	s.hub.server(api.Frame{Type: "backup", ServerID: srv.ID, Backup: &b.Backup})
	s.record(ctx, a, "backup.create", srv, map[string]any{"backup_id": b.ID, "name": b.Name, "location": b.Location})
	return b.Backup, nil
}

// startUpload prepares the bucket for a backup of a server.
func (s *Service) startUpload(ctx context.Context, bucket *storage.Client, srv store.Server, b store.Backup) (*nodeapi.UploadTarget, error) {
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	id, err := bucket.StartUpload(callCtx, b.ObjectKey)
	if err != nil {
		return nil, storage.Explain(err)
	}
	if err := s.Store.SetUpload(ctx, b.ID, id); errors.Is(err, store.ErrNotFound) { // deleted while the storage answered
		return nil, errors.Join(errLocked, s.Store.AddTrash(ctx, store.Trash{Key: b.ObjectKey, UploadID: id}))
	} else if err != nil {
		return nil, err
	}
	size := int64(64 << 10) // MB, when nobody measured it yet and there is no limit
	if _, stats, _ := s.view(srv); stats != nil {
		size = int64(stats.DiskMB)
	} else if srv.Limits.DiskMB > 0 {
		size = int64(srv.Limits.DiskMB)
	}
	target := bucket.Target(b.ObjectKey, id, size<<20)
	target.Private = bucket.Private(ctx)
	return target, nil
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
		err = s.cancelBackup(c.Context(), c.srv, b)
	} else {
		err = s.dropBackup(c.Context(), c.srv, b)
	}
	if err != nil {
		return err
	}
	s.record1(c, "backup.delete", map[string]any{"backup_id": b.ID, "name": b.Name})
	return httpx.NoContent(w)
}

var errLocked = httpx.Conflict("This backup was locked or deleted in the meantime.")

// dropBackup deletes a backup unless somebody locked it a moment ago. The row
// goes first, since only the database can decide that.
func (s *Service) dropBackup(ctx context.Context, srv store.Server, b store.Backup) error {
	var n *nodes.Client
	if b.Location != "s3" {
		var err error
		if n, err = s.Nodes.Client(srv.NodeID, srv.NodeName); err != nil {
			return err
		}
	}
	if err := s.Store.DeleteBackup(ctx, b.ID, false); errors.Is(err, store.ErrNotFound) {
		return errLocked
	} else if err != nil {
		return err
	}
	if n == nil {
		s.Storage.Sweep() // the object went on the list of what to remove together with the row
	} else {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callTimeout)
		defer cancel()
		if err := n.Do(ctx, "DELETE", backupPath(b), nil, nil); err != nil && !isNotFound(err) {
			return errors.Join(err, s.Store.PutBack(context.WithoutCancel(ctx), b))
		}
	}
	s.hub.server(api.Frame{Type: "backup_deleted", ServerID: srv.ID, Backup: &b.Backup})
	return nil
}

// cancelBackup deletes a backup that is still being made. It works without the
// node too: what that one finishes later is removed when it reports it, and
// the storage forgets the upload together with the row.
func (s *Service) cancelBackup(ctx context.Context, srv store.Server, b store.Backup) error {
	if err := s.Store.DeleteBackup(ctx, b.ID, true); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.hub.server(api.Frame{Type: "backup_deleted", ServerID: srv.ID, Backup: &b.Backup})
	s.Storage.Sweep()
	s.confirm(srv.NodeID, b)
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
	if b.Location == "s3" {
		bucket, err := s.Storage.Client(c.Context())
		if err != nil {
			return err
		}
		s.record1(c, "backup.download", map[string]any{"backup_id": b.ID, "name": b.Name})
		// The browser gets it straight from the bucket. The address only has to
		// be valid when the download begins.
		http.Redirect(w, c.Request, bucket.GetURL(b.ObjectKey, 5*time.Minute, header.Get("Content-Disposition")), http.StatusFound)
		return nil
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
	path, body := "/backups/"+url.PathEscape(b.ID)+"/restore", any(nodeapi.RestoreRequest{Wipe: req.Wipe})
	if b.Location == "s3" {
		bucket, err := s.Storage.Client(c.Context())
		if err != nil {
			return err
		}
		// Valid for long, so that a big archive on a slow line can be resumed.
		path, body = "/restore", nodeapi.RestoreFromURLRequest{BackupID: b.ID, URL: bucket.GetURL(b.ObjectKey, 48*time.Hour, ""), SHA256: b.SHA256, Wipe: req.Wipe,
			Private: bucket.Private(c.Context())}
	}
	if err := s.post(c.Context(), c.srv, path, body); err != nil {
		return err
	}
	s.record1(c, "backup.restore", map[string]any{"backup_id": b.ID, "name": b.Name, "wipe": req.Wipe})
	return accepted(w)
}

// ---------- results from the node ----------

func (s *Service) backupDone(nodeID, serverID string, r nodeapi.BackupResult) {
	if known, err := s.Store.HasBackup(s.ctx, r.BackupID); err == nil && !known {
		if s.runsOn(nodeID, serverID) { // deleted while it was being made
			go s.confirm(nodeID, store.Backup{ServerID: serverID, Backup: api.Backup{ID: r.BackupID}})
		}
		return
	}
	if r.OK && len(r.Parts) == 0 {
		// An older node ignores where a backup should go and keeps it.
		if b, err := s.Store.RunningBackup(s.ctx, nodeID, r.BackupID); err == nil && b.Location == "s3" {
			r.OK, r.Error = false, "This node is too old for the backup storage. Update it first."
			go s.confirm(nodeID, b)
		}
	}
	if len(r.Parts) > 10_000 || slices.ContainsFunc(r.Parts, func(p nodeapi.UploadedPart) bool { return len(p.ETag) > 256 }) {
		r.OK, r.Error = false, "The node reported something impossible."
	}
	if len(r.Parts) > 0 && r.OK {
		// The parts are in the bucket; joining them takes a moment, during which
		// the node's other events must go on.
		if _, busy := s.completing.LoadOrStore(r.BackupID, true); !busy {
			go func() {
				defer s.completing.Delete(r.BackupID)
				s.completeUpload(nodeID, r)
			}()
		}
		return
	}
	s.saveResult(nodeID, r)
}

var completeDelays = []time.Duration{0, 2 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute}

// completeUpload joins the parts of an uploaded backup. If the panel stops
// meanwhile, the node still knows the result and reports it again.
func (s *Service) completeUpload(nodeID string, r nodeapi.BackupResult) {
	b, err := s.Store.RunningBackup(s.ctx, nodeID, r.BackupID)
	if err != nil {
		if s.ctx.Err() == nil && !errors.Is(err, store.ErrNotFound) { // not found: reported twice, or the server is gone
			slog.Error("reading a backup failed", "backup", r.BackupID, "err", err)
		}
		return
	}
	err = s.joinParts(b, r)
	if s.ctx.Err() != nil {
		return
	}
	if err != nil {
		slog.Warn("completing a backup in the backup storage failed", "backup", b.ID, "err", err)
		r.OK, r.Error = false, reason(err)
	}
	s.saveResult(nodeID, r)
	if _, gone := s.Store.GetBackup(s.ctx, b.ServerID, b.ID); errors.Is(gone, store.ErrNotFound) { // deleted with its server meanwhile
		if err := s.Store.AddTrash(s.ctx, store.Trash{Key: b.ObjectKey, UploadID: b.UploadID}); err != nil {
			slog.Error("saving that an object is not needed failed", "key", b.ObjectKey, "err", err)
		}
		s.Storage.Sweep()
		return
	}
	s.confirm(nodeID, b)
}

// confirm lets the node forget a backup that belongs in the bucket or was
// deleted, and stop making it.
func (s *Service) confirm(nodeID string, b store.Backup) {
	n, err := s.Nodes.Client(nodeID, "")
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, callTimeout)
	defer cancel()
	if err := n.Do(ctx, "DELETE", backupPath(b), nil, nil); err != nil && !isNotFound(err) {
		slog.Debug("confirming a backup failed", "backup", b.ID, "err", err)
	}
}

func (s *Service) joinParts(b store.Backup, r nodeapi.BackupResult) error {
	bucket, err := s.Storage.Client(s.ctx)
	if err != nil {
		return err
	}
	for _, wait := range completeDelays {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-time.After(wait):
		}
		ctx, cancel := context.WithTimeout(s.ctx, 10*time.Minute)
		err = bucket.FinishUpload(ctx, b.ObjectKey, b.UploadID, r.Parts, r.SizeBytes)
		cancel()
		if err == nil {
			return nil
		}
		if !storage.Temporary(err) {
			break
		}
	}
	return storage.Explain(err)
}

func (s *Service) saveResult(nodeID string, r nodeapi.BackupResult) {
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
	if b.Location == "s3" && failure != "" {
		s.Storage.Sweep()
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
		if err := s.dropBackup(s.ctx, srv, old); errors.Is(err, errLocked) {
			continue
		} else if err != nil {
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
		s.report("backup.restored", srv, map[string]any{"backup_id": r.BackupID})
	} else {
		s.report("backup.restore_failed", srv, map[string]any{"backup_id": r.BackupID, "error": failure})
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
			s.backupDone(nodeID, b.ServerID, nodeapi.BackupResult{BackupID: b.ID, OK: true, SizeBytes: size, SHA256: sum})
		case isNotFound(err):
			s.backupDone(nodeID, b.ServerID, nodeapi.BackupResult{BackupID: b.ID, Error: "The node does not know this backup. It was probably restarted before the backup was complete."})
		} // anything else: it is still running and an event will follow
	}
}

// runsOn tells whether a server belongs to a node.
func (s *Service) runsOn(nodeID, serverID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status[serverID]
	return st != nil && st.nodeID == nodeID
}

const (
	lostAfter = time.Hour
	lostCheck = 5 * time.Minute
)

// Run gives up on backups whose node does not come back, until ctx ends. The
// first look is late enough for nodes to connect after the panel started.
func (s *Service) Run(ctx context.Context) error {
	t := time.NewTicker(lostCheck)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			s.LoseBackups(ctx, time.Now().Add(-lostAfter))
		}
	}
}

// LoseBackups fails the running backups of nodes that nobody has seen since
// before. A running one keeps the server from being backed up again.
func (s *Service) LoseBackups(ctx context.Context, before time.Time) {
	list, err := s.Nodes.List(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("reading nodes failed", "err", err)
		}
		return
	}
	for _, n := range list {
		if n.Online || (n.LastSeenAt != nil && n.LastSeenAt.After(before)) {
			continue
		}
		running, err := s.Store.RunningBackups(ctx, n.ID)
		if err != nil {
			slog.Error("reading backups failed", "node", n.Name, "err", err)
			continue
		}
		for _, b := range running {
			if b.CreatedAt.Before(before) {
				s.saveResult(n.ID, nodeapi.BackupResult{BackupID: b.ID,
					Error: "Node " + n.Name + " has been offline for more than an hour, so this backup cannot be completed. Make a new one when the node is back."})
			}
		}
	}
}
