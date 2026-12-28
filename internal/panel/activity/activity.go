// Package activity is the audit log: it records who did what, shows it to
// those allowed to see it, and passes every entry on (webhooks).
package activity

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

const (
	defaultRetention = 90 * 24 * time.Hour
	pruneEvery       = time.Hour
	// maxPending bounds memory if the database stops accepting writes.
	maxPending = 10_000
	maxBatch   = 500
	maxText    = 1000
	maxItems   = 100

	defaultLimit = 50
	maxLimit     = 200
)

var _ core.Recorder = (*Log)(nil)

// Log implements core.Recorder. Entries are written by one goroutine, so
// recording costs the caller nothing; Close writes what is left.
type Log struct {
	st        *store.Store
	sinks     []func(api.Activity)
	retention atomic.Int64

	mu      sync.Mutex
	pending []api.Activity
	closed  bool

	wake chan struct{}
	done chan struct{}
}

// New starts the writer. Each sink gets every entry after it was stored, on
// the writer's goroutine, so sinks must not block.
func New(st *store.Store, sinks ...func(api.Activity)) *Log {
	l := &Log{st: st, sinks: sinks, wake: make(chan struct{}, 1), done: make(chan struct{})}
	l.retention.Store(int64(defaultRetention))
	go l.run()
	return l
}

// SetRetention changes how long entries are kept; 0 keeps them forever.
func (l *Log) SetRetention(d time.Duration) { l.retention.Store(int64(d)) }

// Close stores everything recorded so far and stops the writer. Call it after
// the HTTP server has stopped and before closing the store.
func (l *Log) Close() {
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()
	l.signal()
	<-l.done
}

func (l *Log) signal() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// Record implements core.Recorder.
func (l *Log) Record(_ context.Context, a core.Actor, event string, server *core.ServerRef, data map[string]any) {
	e := api.Activity{Event: event, ActorID: a.UserID, ActorName: a.Name, IP: a.IP, Data: clean(data), At: time.Now().UTC()}
	if e.ActorName == "" {
		e.ActorName = "system"
	}
	if server != nil {
		e.ServerID, e.ServerName = server.ID, server.Name
	}
	l.mu.Lock()
	drop := l.closed || len(l.pending) >= maxPending
	if !drop {
		l.pending = append(l.pending, e)
	}
	l.mu.Unlock()
	if drop {
		slog.Error("activity entry lost", "event", event, "actor", e.ActorName, "server", e.ServerID)
		return
	}
	l.signal()
}

func (l *Log) run() {
	defer close(l.done)
	prune := time.NewTicker(pruneEvery)
	defer prune.Stop()
	l.prune()
	for {
		select {
		case <-l.wake:
		case <-prune.C:
			l.prune()
			continue
		}
		for {
			batch, closed := l.take()
			if len(batch) > 0 {
				l.write(batch)
				continue
			}
			if closed {
				return
			}
			break
		}
	}
}

// take returns the next batch. Entries that arrive while one batch is being
// written form the next, so batching adds no delay.
func (l *Log) take() (batch []api.Activity, closed bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := min(len(l.pending), maxBatch)
	batch = l.pending[:n:n]
	if l.pending = l.pending[n:]; len(l.pending) == 0 {
		l.pending = nil
	}
	return batch, l.closed
}

func (l *Log) write(batch []api.Activity) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := l.st.InsertActivities(ctx, batch); err != nil {
		// The process log is the last place where the trail can survive.
		for _, e := range batch {
			slog.Error("activity entry not stored", "err", err, "event", e.Event, "actor", e.ActorName, "server", e.ServerID, "at", e.At)
		}
	}
	for _, e := range batch {
		for _, sink := range l.sinks {
			sink(e)
		}
	}
}

func (l *Log) prune() {
	keep := time.Duration(l.retention.Load())
	if keep <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if n, err := l.st.PruneActivity(ctx, time.Now().Add(-keep)); err != nil {
		slog.Error("pruning activity failed", "err", err)
	} else if n > 0 {
		slog.Info("pruned old activity", "entries", n)
	}
}

// Recent returns the newest entries the actor may see.
func (l *Log) Recent(ctx context.Context, a core.Actor, n int) ([]api.Activity, error) {
	f := store.ActivityFilter{Limit: min(max(n, 1), maxLimit)}
	if !a.Admin && !a.System() {
		f.VisibleTo = a.UserID
	}
	list, err := l.st.ListActivity(ctx, f)
	hideIPs(a, list)
	return list, err
}

// Routes registers the admin log and the per-server log.
func (l *Log) Routes(r core.Router, s core.Servers) {
	r.Handle("GET /api/activity", httpx.Handle(func(w http.ResponseWriter, req *http.Request) error {
		a, err := core.RequireAdmin(req.Context())
		if err != nil {
			return err
		}
		return l.page(w, req, a, "")
	}))
	r.Handle("GET /api/servers/{id}/activity", httpx.Handle(func(w http.ResponseWriter, req *http.Request) error {
		a, ok := core.ActorFrom(req.Context())
		if !ok {
			return httpx.Unauthorized()
		}
		ref, err := s.Authorize(req.Context(), a, req.PathValue("id"), api.PermActivityRead)
		if err != nil {
			return err
		}
		return l.page(w, req, a, ref.ID)
	}))
}

func (l *Log) page(w http.ResponseWriter, r *http.Request, a core.Actor, serverID string) error {
	q := r.URL.Query()
	f := store.ActivityFilter{ServerID: serverID, Event: strings.TrimSuffix(q.Get("event"), "*"), Limit: defaultLimit}
	fields := map[string]string{}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			fields["limit"] = fmt.Sprintf("Must be between 1 and %d.", maxLimit)
		}
		f.Limit = n
	}
	if v := q.Get("cursor"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			fields["cursor"] = "Not a cursor from an earlier page."
		}
		f.Before = n
	}
	if len(fields) > 0 {
		return httpx.Invalid("The page parameters are not valid.", fields)
	}
	limit := f.Limit
	f.Limit++ // one more tells whether there is another page
	list, err := l.st.ListActivity(r.Context(), f)
	if err != nil {
		return err
	}
	page := api.Page[api.Activity]{Items: list}
	if len(list) > limit {
		page.Items = list[:limit]
		page.NextCursor = list[limit-1].ID
	}
	hideIPs(a, page.Items)
	return httpx.OK(w, page)
}

// hideIPs keeps the addresses of other people from everyone but admins.
func hideIPs(a core.Actor, list []api.Activity) {
	if a.Admin || a.System() {
		return
	}
	for i := range list {
		if list[i].ActorID != a.UserID {
			list[i].IP = ""
		}
	}
}

// secretWords mark data keys whose text must never be stored. Callers already
// leave secrets out (docs/events.md); this catches the one who forgets.
var secretWords = []string{"password", "passwd", "secret", "token", "cookie", "authorization", "totp", "private_key"}

// clean copies data without secrets and with long text shortened.
func clean(data map[string]any) map[string]any {
	if len(data) == 0 {
		return nil
	}
	out := make(map[string]any, len(data))
	for k, v := range data {
		if _, flag := v.(bool); !flag && isSecret(k) {
			out[k] = "[hidden]"
			continue
		}
		switch v := v.(type) {
		case string:
			out[k] = shorten(v)
		case map[string]any:
			out[k] = clean(v)
		case map[string]string:
			m := make(map[string]any, len(v))
			for k, s := range v {
				m[k] = s
			}
			out[k] = clean(m)
		case error:
			out[k] = shorten(v.Error()) // an error marshals to "{}"
		case []string:
			list := make([]string, min(len(v), maxItems))
			for i := range list {
				list[i] = shorten(v[i])
			}
			if len(v) > maxItems {
				list = append(list, fmt.Sprintf("… and %d more", len(v)-maxItems))
			}
			out[k] = list
		default:
			if _, err := json.Marshal(v); err != nil {
				v = fmt.Sprint(v) // one odd value must not fail the whole batch
			}
			out[k] = v
		}
	}
	return out
}

func isSecret(key string) bool {
	key = strings.ToLower(key)
	for _, w := range secretWords {
		if strings.Contains(key, w) {
			return true
		}
	}
	return false
}

func shorten(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	if utf8.RuneCountInString(s) <= maxText {
		return s
	}
	return string([]rune(s)[:maxText]) + "…"
}
