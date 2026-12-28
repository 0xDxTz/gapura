package servers

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

const (
	maxStreams  = 30 // open pages of one user, and again as many open consoles
	maxBackups  = 100
	reportBurst = 20 // entries that a node can cause about one server at once
	reportEvery = time.Minute
)

func tooManyStreams() error {
	return &httpx.Error{Status: http.StatusTooManyRequests, Body: api.Error{Code: "rate_limited",
		Message: "You have too many pages of the panel open. Close some of them."}}
}

// roomForBackup keeps a script that never cleans up from filling the disk.
// Schedules that delete their old ones limit themselves.
func (s *Service) roomForBackup(ctx context.Context, serverID string, keep int) error {
	if keep > 0 {
		return nil
	}
	list, err := s.Store.ListBackups(ctx, serverID)
	if err == nil && len(list) >= maxBackups {
		err = httpx.Conflict("This server has %d backups already. Delete some first.", len(list))
	}
	return err
}

// report records what a node says happened to a server. A broken node, or one
// in the wrong hands, can say that endlessly.
func (s *Service) report(event string, srv store.Server, data map[string]any) {
	s.mu.Lock()
	st := s.status[srv.ID]
	ok := st == nil || st.reports.Allow(reportBurst, reportEvery)
	s.mu.Unlock()
	if !ok {
		slog.Warn("a node reports too much, not recorded", "event", event, "server", srv.ID, "node", srv.NodeName)
		return
	}
	s.record(s.ctx, core.Actor{Name: "system"}, event, srv, data)
}
