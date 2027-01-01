// Package worlds starts a new server with a world that somebody already has,
// from single player or another server. The zip waits in the panel's directory
// while people look at the preview; nothing of it reaches a node before they
// agree, and it is deleted when the server has its world, or after a day.
package worlds

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/platform"
)

const (
	maxZip    = 16 << 30
	keepZip   = 24 * time.Hour
	keepFree  = 2 << 30 // on the disk of the panel, or its database could not be written
	stallTime = time.Minute
)

type Options struct {
	Dir      string // for the uploads; made when needed
	Store    *store.Store
	Recorder core.Recorder
	Servers  Servers
}

// Servers is implemented by internal/panel/servers.
type Servers interface {
	CheckNew(ctx context.Context, a core.Actor, req api.CreateServerRequest) error
	AwaitWorld(id string)
	CreateForWorld(ctx context.Context, a core.Actor, req api.CreateServerRequest, note func(id string) error) error
	MoveInState(ctx context.Context, id string) (state api.ServerState, installError string, err error)
	PutWorld(ctx context.Context, id string, archive io.Reader) error
	WorldDone(ctx context.Context, id string) error
	DropWithoutWorld(ctx context.Context, a core.Actor, id string) (done bool, err error)
	Power(ctx context.Context, a core.Actor, id, action string) error
}

type Service struct {
	Options
	ctx     context.Context // ends when the panel stops
	catalog interface {
		targets(ctx context.Context, release string) []api.WorldTarget
	}
	maxZip   int64
	keepFree int64
	poll     time.Duration
	looking  chan struct{} // how many archives are read at once

	mu    sync.Mutex
	slots map[string]*slot // by user id
	wg    sync.WaitGroup
}

// slot is the room that one person has for a world.
type slot struct {
	dir string

	mu     sync.Mutex // guards what follows
	saved  saved
	upload func()             // ends the one that is arriving
	stop   context.CancelFunc // ends the run
	done   chan struct{}      // closed when the run is over
}

// saved is kept beside the zip, so that a panel that was killed knows what it
// was doing. ServerID is written before that server exists.
type saved struct {
	World    api.World  `json:"world"`
	ServerID string     `json:"server_id,omitempty"`
	Actor    core.Actor `json:"actor"`
}

const (
	zipName  = "world.zip"
	partName = "world.zip.part"
	jsonName = "world.json"
)

// New reads what the last run of the panel left behind. Servers without their
// world are marked before anybody can ask for them.
func New(ctx context.Context, o Options) *Service {
	s := &Service{Options: o, ctx: ctx, catalog: newCatalog(), maxZip: maxZip, keepFree: keepFree, poll: 500 * time.Millisecond,
		looking: make(chan struct{}, 2), slots: map[string]*slot{}}
	list, err := os.ReadDir(o.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("reading the uploaded worlds failed", "err", err)
	}
	for _, e := range list {
		if !userID.MatchString(e.Name()) {
			continue
		}
		sl := s.slot(e.Name())
		os.Remove(filepath.Join(sl.dir, partName)) //nolint:errcheck // most often there is none
		b, err := os.ReadFile(filepath.Join(sl.dir, jsonName))
		if err == nil {
			err = json.Unmarshal(b, &sl.saved)
		}
		if err != nil {
			sl.clear()
			continue
		}
		if sl.saved.ServerID != "" {
			o.Servers.AwaitWorld(sl.saved.ServerID)
		}
	}
	return s
}

var userID = regexp.MustCompile(`^[a-z0-9]{1,64}$`)

func (s *Service) Routes(r core.Router) {
	r.Handle("GET /api/world", httpx.Handle(s.get))
	r.Handle("PUT /api/world", httpx.Handle(s.put))
	r.Handle("DELETE /api/world", httpx.Handle(s.delete))
	r.Handle("POST /api/world/server", httpx.Handle(s.bring))
}

// Run settles what was interrupted, then deletes old uploads from time to time.
func (s *Service) Run(ctx context.Context) error {
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	for {
		s.settle(ctx)
		select {
		case <-tick.C:
		case <-ctx.Done():
			s.wg.Wait() // the database closes next
			return nil
		}
	}
}

func (s *Service) settle(ctx context.Context) {
	s.mu.Lock()
	list := make([]*slot, 0, len(s.slots))
	for _, sl := range s.slots {
		list = append(list, sl)
	}
	s.mu.Unlock()
	for _, sl := range list {
		sl.mu.Lock()
		if sl.stop == nil && sl.upload == nil {
			if sl.saved.ServerID != "" || sl.saved.World.State == "running" {
				why := sl.saved.World.Error // of a try whose server could not be deleted yet
				if why == "" {
					why = "The panel was restarted while the world was brought over. Nothing was left behind; try again."
				}
				s.undo(ctx, sl, why)
			}
			if at := sl.saved.World.ExpiresAt; at != nil && sl.saved.ServerID == "" && time.Now().After(*at) {
				sl.clear()
			}
		}
		sl.mu.Unlock()
	}
}

// undo deletes the server of a try that failed. The caller holds sl.mu. When it
// does not work, the server stays locked and settle tries again.
func (s *Service) undo(ctx context.Context, sl *slot, why string) {
	w := &sl.saved.World
	done := false
	if id := sl.saved.ServerID; id != "" {
		var err error
		if done, err = s.Servers.DropWithoutWorld(ctx, sl.saved.Actor, id); err != nil {
			slog.Error("deleting a server without its world failed; it stays locked", "server", id, "err", err)
			w.State, w.Step, w.Percent, w.Error = "ready", "", -1, why
			sl.save()
			return
		}
	}
	if done { // it was stopped after the last step
		sl.finished(sl.saved.ServerID)
		return
	}
	sl.saved.ServerID = ""
	w.State, w.Step, w.Percent, w.Error = "ready", "", -1, why
	sl.save()
}

func (s *Service) slot(user string) *slot {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl := s.slots[user]
	if sl == nil {
		sl = &slot{dir: filepath.Join(s.Dir, user)}
		s.slots[user] = sl
	}
	return sl
}

// save and the other methods of slot are called with its lock held.
func (sl *slot) save() {
	if err := sl.note(); err != nil {
		slog.Error("saving the state of an uploaded world failed", "err", err)
	}
}

func (sl *slot) note() error {
	b, err := json.Marshal(sl.saved)
	if err != nil {
		return err
	}
	return replace(filepath.Join(sl.dir, jsonName), b)
}

func replace(name string, b []byte) error {
	f, err := os.OpenFile(name+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(name+".new", name)
}

func (sl *slot) clear() {
	sl.saved = saved{}
	if err := os.RemoveAll(sl.dir); err != nil {
		slog.Error("deleting an uploaded world failed", "err", err)
	}
}

// finished forgets the zip but not where its world went, for the page that waits for it.
func (sl *slot) finished(server string) {
	expires := time.Now().Add(keepZip).UTC()
	sl.saved = saved{World: api.World{State: "done", Percent: 100, ServerID: server, ExpiresAt: &expires}}
	sl.save()
	if err := os.Remove(filepath.Join(sl.dir, zipName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("deleting an uploaded world failed", "err", err)
	}
}

func (s *Service) view(sl *slot) api.World {
	w := sl.saved.World
	if w.State == "" {
		w = api.World{State: "none", Percent: -1}
	}
	w.MaxBytes = s.maxZip
	return w
}

// mine returns the slot of the caller.
func (s *Service) mine(r *http.Request) (*slot, core.Actor, error) {
	a, ok := core.ActorFrom(r.Context())
	if !ok || !userID.MatchString(a.UserID) {
		return nil, a, httpx.Unauthorized()
	}
	return s.slot(a.UserID), a, nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	sl, _, err := s.mine(r)
	if err != nil {
		return err
	}
	sl.mu.Lock()
	defer sl.mu.Unlock()
	return httpx.OK(w, s.view(sl))
}

var errRunning = httpx.Conflict("Your last world is still being brought over. Wait until that is done, or cancel it.")

// put receives a zip and answers with what is in it. One that arrived before is
// replaced; an upload that hangs gives way.
func (s *Service) put(w http.ResponseWriter, r *http.Request) error {
	sl, a, err := s.mine(r)
	if err != nil {
		return err
	}
	if !a.Admin {
		u, err := s.Store.GetUser(r.Context(), a.UserID)
		if err != nil {
			return err
		}
		if u.Quota.Servers == 0 {
			return httpx.QuotaExceeded("This account may not create servers. Ask an admin.")
		}
	}
	if r.ContentLength > s.maxZip {
		return s.tooBig()
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	rc := http.NewResponseController(w)
	mine := make(chan struct{})
	defer close(mine)
	end := func() {
		cancel()
		rc.SetReadDeadline(time.Now()) //nolint:errcheck // wakes a Read that waits
		<-mine
	}
	for {
		sl.mu.Lock()
		if sl.stop != nil || sl.saved.ServerID != "" {
			sl.mu.Unlock()
			return errRunning
		}
		if sl.upload == nil {
			sl.upload = end
			sl.clear()
			sl.mu.Unlock()
			break
		}
		other := sl.upload
		sl.mu.Unlock()
		other()
	}
	world, err := s.receive(ctx, sl.dir, r, rc)
	sl.mu.Lock()
	defer sl.mu.Unlock()
	sl.upload = nil
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		sl.clear()
		if ctx.Err() != nil {
			return refuse("The upload was interrupted. Nothing was kept of it; try again.")
		}
		return err
	}
	expires := time.Now().Add(keepZip).UTC()
	sl.saved = saved{World: api.World{State: "ready", Percent: -1, ExpiresAt: &expires, Preview: &world.WorldPreview}}
	sl.save()
	return httpx.OK(w, s.view(sl))
}

func (s *Service) tooBig() error {
	return refuse("This zip is too large. At most %d GB can be uploaded.", s.maxZip>>30)
}

func (s *Service) receive(ctx context.Context, dir string, r *http.Request, rc *http.ResponseController) (*world, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	free, err := platform.FreeDisk(dir)
	if err != nil {
		return nil, err
	}
	full := httpx.Conflict("The disk of the panel has no room for this. An admin has to make some first.")
	if free-max(r.ContentLength, 0) < s.keepFree {
		return nil, full
	}
	part := filepath.Join(dir, partName)
	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	size, checked := int64(0), int64(0)
	buf := make([]byte, 256<<10)
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// The deadline is for the next bytes, not for the whole zip.
		rc.SetReadDeadline(time.Now().Add(stallTime)) //nolint:errcheck // where there is none, none was set
		n, rerr := r.Body.Read(buf)
		if size += int64(n); size > s.maxZip {
			return nil, s.tooBig()
		}
		if size-checked > 64<<20 { // others fill the disk too
			checked = size
			if free, err := platform.FreeDisk(dir); err != nil || free < s.keepFree {
				return nil, errors.Join(full, err)
			}
		}
		if _, err := f.Write(buf[:n]); err != nil {
			return nil, errors.Join(full, err)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return nil, refuse("The upload was interrupted. Nothing was kept of it; try again.")
		}
	}
	rc.SetReadDeadline(time.Time{}) //nolint:errcheck
	select {
	case s.looking <- struct{}{}:
		defer func() { <-s.looking }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	world, err := read(f, size)
	if err != nil {
		return nil, err
	}
	world.Targets = s.catalog.targets(ctx, world.Version)
	if err := f.Sync(); err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil { // Windows renames no open file
		return nil, err
	}
	return world, os.Rename(part, filepath.Join(dir, zipName))
}

// delete cancels whatever goes on, an upload or a run, and forgets the zip,
// except that a cancelled run keeps it for another try.
func (s *Service) delete(w http.ResponseWriter, r *http.Request) error {
	sl, _, err := s.mine(r)
	if err != nil {
		return err
	}
	sl.mu.Lock()
	stop, done, upload := sl.stop, sl.done, sl.upload
	if stop == nil && upload == nil {
		if sl.saved.ServerID != "" {
			sl.mu.Unlock()
			return httpx.Conflict("The server of the last try is still being deleted. Try again in a few minutes.")
		}
		sl.clear()
	}
	sl.mu.Unlock()
	if upload != nil {
		upload()
	}
	if stop != nil {
		stop()
		select {
		case <-done:
		case <-r.Context().Done():
			return r.Context().Err()
		}
	}
	return httpx.NoContent(w)
}
