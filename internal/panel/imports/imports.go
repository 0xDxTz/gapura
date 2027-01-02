// Package imports brings users, servers, eggs and files over from a running
// Pterodactyl or Pelican panel. Making a plan changes nothing anywhere; running
// it changes one thing over there, a temporary archive per server.
package imports

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/servers"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/template"
)

const (
	planTime = 10 * time.Minute
	// keepKeys is how long a plan that nobody runs, or one with failures that
	// nobody runs again, holds on to the keys of the old panel.
	keepKeys = 7 * 24 * time.Hour
)

type Options struct {
	Store     *store.Store
	Sealer    core.Sealer
	Recorder  core.Recorder
	Templates interface {
		Get(ctx context.Context, id string) (template.Template, error)
	}
	Servers Servers
}

// Servers is implemented by internal/panel/servers.
type Servers interface {
	CreateMoveIn(ctx context.Context, a core.Actor, m servers.MoveIn) (id string, lostPorts []string, err error)
	InstallMoveIn(ctx context.Context, id string, prepared bool) error
	VersionUnknown(ctx context.Context, id, variable string) error
	MoveInState(ctx context.Context, id string) (state api.ServerState, installError string, err error)
	MoveInDone(ctx context.Context, id string, variables map[string]string, suspended bool, unknown string) error
	OpenFile(ctx context.Context, id, path string) (r io.ReaderAt, size int64, err error)
	WriteFile(ctx context.Context, id, path, content string) error
	Unpack(ctx context.Context, id string, archive io.Reader) (nodeapi.UnpackResult, error)
	ReadFile(ctx context.Context, id, path string, limit int64) ([]byte, error)
	FileOp(ctx context.Context, id string, op api.FileOp) error
}

type Service struct {
	Options
	ctx    context.Context // ends when the panel stops
	pace   time.Duration   // between two requests to an old panel
	budget int             // maxPlan; smaller in tests

	mu   sync.Mutex
	runs map[string]*run // by import id, while they run
}

func New(ctx context.Context, o Options) *Service {
	return &Service{Options: o, ctx: ctx, pace: defaultPace, budget: maxPlan, runs: map[string]*run{}}
}

func (s *Service) Routes(r core.Router) {
	r.Handle("GET /api/imports", admin(s.list))
	r.Handle("POST /api/imports", admin(s.create))
	r.Handle("GET /api/imports/{iid}", admin(s.get))
	r.Handle("DELETE /api/imports/{iid}", admin(s.delete))
	r.Handle("POST /api/imports/{iid}/run", admin(s.run))
}

func admin(h func(w http.ResponseWriter, r *http.Request, a core.Actor) error) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		a, err := core.RequireAdmin(r.Context())
		if err != nil {
			return err
		}
		return h(w, r, a)
	})
}

// Run first settles what the last run of the panel left behind, then forgets
// old keys from time to time.
func (s *Service) Run(ctx context.Context) error {
	if err := s.recover(ctx); err != nil && ctx.Err() == nil {
		slog.Error("reading interrupted imports failed", "err", err)
	}
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		if err := s.Store.ForgetOldImports(ctx, time.Now().Add(-keepKeys)); err != nil && ctx.Err() == nil {
			slog.Error("forgetting old imports failed", "err", err)
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			s.finishRuns()
			return nil
		}
	}
}

// finishRuns waits for the goroutines of all runs: the database closes next.
func (s *Service) finishRuns() {
	s.mu.Lock()
	list := make([]*run, 0, len(s.runs))
	for _, r := range s.runs {
		list = append(list, r)
	}
	s.mu.Unlock()
	for _, r := range list {
		<-r.done
	}
}

const interrupted = "The panel was restarted while this server was brought over. Run it again."

func (s *Service) recover(ctx context.Context) error {
	list, err := s.Store.ListImports(ctx)
	if err != nil {
		return err
	}
	for _, imp := range list {
		if imp.State != "running" {
			continue
		}
		for i := range imp.Servers {
			if o := &imp.Servers[i]; busy(o.State) {
				o.State, o.Error, o.Percent = "failed", interrupted, -1
			}
		}
		imp.State, imp.Error = "failed", "The panel was restarted while this import was running. What was done is kept; run the rest again."
		if err := s.Store.UpdateImport(ctx, imp); err != nil {
			return err
		}
		j, err := s.open(imp)
		if err != nil {
			slog.Error("the keys of an interrupted import cannot be read", "import", imp.ID, "err", err)
			continue
		}
		s.sweep(imp.ID, j)
	}
	return nil
}

// busy says whether a server is between chosen and finished.
func busy(state string) bool {
	return slices.Contains([]string{"waiting", "creating", "packing", "copying"}, state)
}

func (s *Service) open(imp store.Import) (*job, error) {
	if imp.SealedJob == "" {
		return nil, errors.New("there are no keys any more")
	}
	plain, err := s.Sealer.Open(imp.SealedJob)
	if err != nil {
		return nil, err
	}
	j := &job{}
	return j, json.Unmarshal([]byte(plain), j)
}

func (s *Service) seal(j *job) (string, error) {
	b, err := json.Marshal(j)
	if err != nil {
		return "", err
	}
	return s.Sealer.Seal(string(b))
}

func (s *Service) running(id string) *run {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runs[id]
}

// current is the state people see: of a run in progress it is newer than what
// is saved.
func (s *Service) current(imp store.Import) api.Import {
	if r := s.running(imp.ID); r != nil {
		return r.view()
	}
	return imp.Import
}

func (s *Service) find(r *http.Request) (store.Import, error) {
	imp, err := s.Store.GetImport(r.Context(), r.PathValue("iid"))
	if errors.Is(err, store.ErrNotFound) {
		err = httpx.NotFound("Import")
	}
	return imp, err
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, _ core.Actor) error {
	list, err := s.Store.ListImports(r.Context())
	if err != nil {
		return err
	}
	out := make([]api.Import, len(list))
	for i, imp := range list {
		out[i] = s.current(imp)
	}
	return httpx.OK(w, out)
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, _ core.Actor) error {
	imp, err := s.find(r)
	if err != nil {
		return err
	}
	return httpx.OK(w, s.current(imp))
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	var req api.CreateImportRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	// A large panel takes longer than some proxies wait. The plan then still
	// appears in the list.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), planTime)
	defer cancel()
	defer context.AfterFunc(s.ctx, cancel)()
	imp, j, err := s.plan(ctx, req)
	if err != nil {
		return err
	}
	saved := store.Import{Import: imp}
	if saved.SealedJob, err = s.seal(j); err != nil {
		return err
	}
	if err := s.Store.CreateImport(ctx, saved); err != nil {
		return err
	}
	s.record(ctx, a, "import.create", imp, map[string]any{"users": len(imp.Users), "servers": len(imp.Servers)})
	return httpx.JSON(w, http.StatusCreated, imp)
}

func (s *Service) record(ctx context.Context, a core.Actor, event string, imp api.Import, data map[string]any) {
	data["import_id"], data["url"] = imp.ID, imp.URL
	s.Recorder.Record(ctx, a, event, nil, data)
}

// delete cancels an import that runs and otherwise removes it from the list.
// Both ways the keys are gone from the database.
func (s *Service) delete(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	imp, err := s.find(r)
	if err != nil {
		return err
	}
	if run := s.running(imp.ID); run != nil {
		run.stop()
		select {
		case <-run.done:
		case <-r.Context().Done():
			return r.Context().Err()
		}
		s.record(r.Context(), a, "import.cancel", imp.Import, map[string]any{})
		return httpx.NoContent(w)
	}
	s.mu.Lock() // or one that starts right now would go on, seen by nobody
	if s.runs[imp.ID] != nil {
		err = httpx.Conflict("This import was just started. Cancel it first.")
	} else {
		err = s.Store.DeleteImport(r.Context(), imp.ID)
	}
	s.mu.Unlock()
	if err != nil {
		return err
	}
	s.record(r.Context(), a, "import.delete", imp.Import, map[string]any{})
	return httpx.NoContent(w)
}
