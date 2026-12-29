package backup

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

// restoringMark is a file beside the backups of a server that names the backup
// being restored, so that a node that was killed meanwhile can say so when it
// is back. Backup ids have no dot, so none can be called like it.
const restoringMark = "restoring.now"

const interrupted = "The node stopped before the restore was complete, so the files may be the old ones. Restore the backup again."

// marked runs a restore under its mark.
func (s *Service) marked(serverID, backupID string, run func() error) error {
	mark := filepath.Join(s.dir, serverID, restoringMark)
	if err := os.MkdirAll(filepath.Dir(mark), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(mark, []byte(backupID), 0o600); err != nil {
		return err
	}
	defer os.Remove(mark)
	return run()
}

// settleRestores reports the restores that an earlier process did not finish,
// and removes what they had unpacked beside the server's files.
func (s *Service) settleRestores() {
	marks, _ := filepath.Glob(filepath.Join(s.dir, "*", restoringMark))
	for _, mark := range marks {
		id := filepath.Base(filepath.Dir(mark))
		b, err := os.ReadFile(mark)
		if err != nil {
			slog.Warn("could not read which restore was interrupted", "server", id, "err", err)
			continue
		}
		if vol, err := s.v.Volume(id); err == nil {
			s.clearStage(id, vol)
		}
		if err := os.Remove(mark); err != nil {
			slog.Warn("could not remove the mark of an interrupted restore", "server", id, "err", err)
		}
		s.report("restore", id, nodeapi.BackupResult{BackupID: strings.TrimSpace(string(b))}, volume.Conflict(interrupted))
	}
}

// clearStage undoes what replace had prepared. Large servers take a while, so
// it happens in the background, as a job: a new restore must not run into it.
func (s *Service) clearStage(id string, vol volume.Volume) {
	parent, err := os.OpenRoot(filepath.Dir(vol.Dir))
	if err != nil {
		slog.Warn("could not remove an unfinished restore", "server", id, "err", err)
		return
	}
	live := filepath.Base(vol.Dir)
	stage := ".restore-" + live
	// Between the two steps of exchange the server has no directory at all.
	if _, err := parent.Lstat(live); errors.Is(err, fs.ErrNotExist) {
		if err := parent.Rename(stage+"-old", live); err != nil {
			slog.Error("the files of a server are missing after an interrupted restore", "server", id, "err", err)
			parent.Close()
			return
		}
	}
	ctx, finish, err := s.begin("restore", id, "")
	if err != nil {
		parent.Close()
		return
	}
	go func() {
		defer parent.Close()
		defer finish()
		for _, name := range []string{stage, stage + "-old"} {
			if err := volume.RemoveAll(ctx, parent, name); err != nil && !errors.Is(err, context.Canceled) {
				slog.Warn("could not remove an unfinished restore", "server", id, "err", err)
			}
		}
	}()
}
