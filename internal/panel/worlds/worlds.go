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
	"sync/atomic"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/servers"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/platform"
)

const (
	maxZip    = 16 << 30 // however large the disk is
	keepZip   = 24 * time.Hour
	stallTime = time.Minute
	// All uploads together may take half of what is free beyond keepFree. The
	// other half is for unpacking them: regions of a world are compressed in
	// themselves, so a zip is about as large as what is in it.
	uploadShare = 2
	keepFree    = 2 << 30 // or the database of the panel could not be written
)

type Options struct {
	Dir      string // for the uploads; made when needed
	Store    *store.Store
	Recorder core.Recorder
	Servers  Servers
	Accounts interface {
		Refresh(ctx context.Context, a core.Actor) (core.Actor, error)
	}
}

// Servers is implemented by internal/panel/servers.
type Servers interface {
	OwnWorlds(owned func(importID string) bool)
	CheckForWorld(ctx context.Context, a core.Actor, req api.CreateServerRequest) error
	CreateForWorld(ctx context.Context, a core.Actor, req api.CreateServerRequest, importID string, note func(id string) error) error
	MoveInState(ctx context.Context, id string) (state api.ServerState, installError string, err error)
	PutWorld(ctx context.Context, id, importID string, archive io.Reader) error
	WorldDone(ctx context.Context, id, importID string) error
	DropWithoutWorld(ctx context.Context, a core.Actor, id, importID string) (done bool, err error)
	SettleWorld(ctx context.Context, a core.Actor, id, importID string, began time.Time, may servers.MayCreate) (string, error)
	SettleStrays(ctx context.Context, may servers.MayCreate) (later bool)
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
	free     func(dir string) (int64, error)
	poll     time.Duration
	retry    time.Duration // of what a node has to answer first
	looking  chan struct{} // how many archives are read at once
	turn     chan struct{} // one world is brought at a time

	mu        sync.Mutex
	slots     map[string]*slot // by user id
	unpacking int64            // reserved for worlds that a node on this disk unpacks
	wg        sync.WaitGroup
}

// slot is the room that one person has for a world.
type slot struct {
	dir string
	// held is the announced size of the zip, reserved before its first byte
	// arrives, and written what of it is there. They and Service.unpacking are
	// compared with the free disk and taken in one step under Service.mu.
	// written grows after the bytes are on the disk and is taken back before they
	// are deleted, held only afterwards: whoever looks in between sees too
	// little room, never too much.
	held, written atomic.Int64
	// owns is the import under way, or one that is not settled yet.
	owns atomic.Value // string

	mu     sync.Mutex // guards what follows
	saved  saved
	upload func()             // ends the one that is arriving
	stop   context.CancelFunc // ends the run
	done   chan struct{}      // closed when the run is over
	ours   bool               // this panel, not an earlier run of it, made saved.ServerID
}

// saved is kept beside the zip, so that a panel that was killed knows what it
// was doing. ServerID is written before that server exists, and Import is on the
// server too: without that mark it is not ours to delete.
type saved struct {
	World    api.World  `json:"world"`
	Import   string     `json:"import,omitempty"`
	Began    time.Time  `json:"began,omitzero"`
	ServerID string     `json:"server_id,omitempty"`
	Actor    core.Actor `json:"actor"`
}

const (
	zipName  = "world.zip"
	partName = "world.zip.part"
	jsonName = "world.json"
)

// New reads what the last run of the panel left behind; Run cleans it up.
func New(ctx context.Context, o Options) *Service {
	s := &Service{Options: o, ctx: ctx, catalog: newCatalog(), maxZip: maxZip, keepFree: keepFree, free: platform.FreeDisk, poll: 500 * time.Millisecond, retry: 10 * time.Second,
		looking: make(chan struct{}, 2), turn: make(chan struct{}, 1), slots: map[string]*slot{}}
	err := os.MkdirAll(o.Dir, 0o700)
	list, rerr := os.ReadDir(o.Dir)
	if err = errors.Join(err, rerr); err != nil {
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
			s.clear(sl)
			continue
		}
		sl.owns.Store(sl.saved.Import)
		if info, err := os.Stat(filepath.Join(sl.dir, zipName)); err == nil {
			sl.held.Store(info.Size())
			sl.written.Store(info.Size())
		}
	}
	o.Servers.OwnWorlds(s.owned)
	return s
}

func (s *Service) owned(importID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sl := range s.slots {
		if id, _ := sl.owns.Load().(string); id != "" && id == importID {
			return true
		}
	}
	return false
}

var userID = regexp.MustCompile(`^[a-z0-9]{1,64}$`)

func (s *Service) Routes(r core.Router) {
	r.Handle("GET /api/world", httpx.Handle(s.get))
	r.Handle("PUT /api/world", httpx.Handle(s.put))
	r.Handle("DELETE /api/world", httpx.Handle(s.delete))
	r.Handle("POST /api/world/server", httpx.Handle(s.bring))
}

// Run settles what was interrupted, sooner again while a node is away, and
// deletes old uploads.
func (s *Service) Run(ctx context.Context) error {
	for {
		next := 10 * time.Minute
		if s.settle(ctx) {
			next = s.retry
		}
		select {
		case <-time.After(next):
		case <-ctx.Done():
			s.wg.Wait() // the database closes next
			return nil
		}
	}
}

// settle finds out how interrupted imports ended, and says whether something
// has to wait for a node.
func (s *Service) settle(ctx context.Context) (later bool) {
	s.mu.Lock()
	list := make([]*slot, 0, len(s.slots))
	for _, sl := range s.slots {
		list = append(list, sl)
	}
	s.mu.Unlock()
	for _, sl := range list {
		sl.mu.Lock()
		idle := sl.stop == nil && sl.upload == nil
		switch {
		case !idle:
		case sl.ours && sl.saved.ServerID != "":
			s.undo(ctx, sl, sl.saved.World.Error) // its server could not be deleted then
			later = later || sl.saved.ServerID != ""
		case sl.saved.ServerID != "" || sl.saved.World.State == "running":
			sl.saved.World.State, sl.saved.World.Step, sl.saved.World.Percent = "running", "settling", -1
			sl.saved.World.ServerID = sl.saved.ServerID // for who wants to delete it rather than wait for its node
			was := sl.saved
			sl.mu.Unlock() // everybody else leaves it alone in this state
			end, err := s.ask(ctx, was)
			sl.mu.Lock()
			if err != nil {
				later = true
				break
			}
			s.settled(sl, end)
		}
		if at := sl.saved.World.ExpiresAt; idle && at != nil && sl.saved.ServerID == "" && time.Now().After(*at) {
			s.clear(sl)
		}
		sl.mu.Unlock()
	}
	return s.Servers.SettleStrays(ctx, s.mayCreate) || later
}

// ask finds out what an earlier run of the panel left. Its note may also come
// from a backup of the panel, so it decides nothing.
func (s *Service) ask(ctx context.Context, was saved) (string, error) {
	if was.ServerID == "" {
		return servers.WorldGone, nil
	}
	return s.Servers.SettleWorld(ctx, was.Actor, was.ServerID, was.Import, was.Began, s.mayCreate)
}

func (s *Service) settled(sl *slot, end string) {
	w := &sl.saved.World
	if end == servers.WorldReady {
		s.finished(sl, sl.saved.ServerID)
		return
	}
	w.State, w.Step, w.Percent = "ready", "", -1
	w.Error = "The panel was restarted while the world was brought over. Nothing was left behind; try again."
	if end == servers.WorldKept {
		w.Error = "The panel was restarted while the world was brought over, and it cannot tell whether the server got it. The server was kept and is locked; an admin can look at its files and release it."
	}
	sl.saved.ServerID, sl.saved.Import, w.ServerID = "", "", ""
	sl.owns.Store("")
	sl.save()
}

// may makes sure that somebody can still create servers: an import may have
// waited for hours. It returns them with the rights they have now.
func (s *Service) may(ctx context.Context, a core.Actor) (core.Actor, error) {
	now, err := s.Accounts.Refresh(ctx, a)
	if err == nil {
		_, err = s.quotaLeft(ctx, now)
	}
	if e := (*httpx.Error)(nil); errors.As(err, &e) {
		return now, httpx.Forbidden("This account may not create servers any more, so the world was not brought over.")
	}
	return now, err
}

// mayCreate is may for a yes or no; an error means that nobody knows now.
func (s *Service) mayCreate(ctx context.Context, a core.Actor) (bool, error) {
	_, err := s.may(ctx, a)
	if e := (*httpx.Error)(nil); errors.As(err, &e) {
		return false, nil
	}
	return err == nil, err
}

// undo deletes the server of a try of this panel that failed. The caller holds
// sl.mu. When it does not work, the server stays locked and settle tries again.
func (s *Service) undo(ctx context.Context, sl *slot, why string) {
	w := &sl.saved.World
	done := false
	if id := sl.saved.ServerID; id != "" {
		var err error
		if done, err = s.Servers.DropWithoutWorld(ctx, sl.saved.Actor, id, sl.saved.Import); err != nil {
			slog.Error("deleting a server without its world failed; it stays locked", "server", id, "err", err)
			w.State, w.Step, w.Percent, w.Error = "ready", "", -1, why
			sl.save()
			return
		}
	}
	if done { // it was stopped after the last step
		s.finished(sl, sl.saved.ServerID)
		return
	}
	sl.saved.ServerID, sl.saved.Import = "", ""
	sl.owns.Store("")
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

// clear empties a slot. It is called with the lock of the slot held.
func (s *Service) clear(sl *slot) { s.empty(sl, 0) } //nolint:errcheck // it is in the log

// empty clears a slot and leaves it with a reservation for what comes next.
func (s *Service) empty(sl *slot, next int64) error {
	sl.saved = saved{}
	sl.owns.Store("")
	return s.giveBack(sl, next, func() error { return os.RemoveAll(sl.dir) })
}

// finished forgets the zip but not where its world went, for the page that waits for it.
func (s *Service) finished(sl *slot, server string) {
	expires := time.Now().Add(keepZip).UTC()
	sl.saved = saved{World: api.World{State: "done", Percent: 100, ServerID: server, ExpiresAt: &expires}}
	sl.owns.Store("")
	sl.save()
	s.giveBack(sl, 0, func() error { //nolint:errcheck // it is in the log
		if err := os.Remove(filepath.Join(sl.dir, zipName)); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	})
}

// giveBack deletes a zip and its reservation, in the order that slot describes.
// Of what the slot holds, next stays.
func (s *Service) giveBack(sl *slot, next int64, remove func() error) error {
	s.mu.Lock()
	written := sl.written.Swap(0)
	s.mu.Unlock()
	if err := remove(); err != nil {
		slog.Error("deleting an uploaded world failed", "err", err)
		sl.written.Store(written) // it still takes its room
		sl.held.Add(-next)
		return err
	}
	sl.held.Store(next)
	return nil
}

func (s *Service) view(ctx context.Context, sl *slot, a core.Actor) (api.World, error) {
	w := sl.saved.World
	if w.State == "" {
		w = api.World{State: "none", Percent: -1}
	}
	s.mu.Lock()
	room, err := s.room(sl)
	s.mu.Unlock()
	if err != nil {
		return w, err
	}
	left, err := s.quotaLeft(ctx, a)
	w.MaxBytes = min(room, left)
	return w, err
}

// room is how large a zip in this slot may be. The caller holds s.mu. What the
// uploads have written already is not free any more, but it is theirs.
func (s *Service) room(mine *slot) (int64, error) {
	var held, written int64 // before asking what is free: see slot
	for _, sl := range s.slots {
		written += sl.written.Load()
		if sl != mine {
			held += sl.held.Load()
		}
	}
	free, err := s.free(s.Dir)
	if err != nil {
		return 0, err
	}
	return max(0, min(s.maxZip, (free+written-s.unpacking-s.keepFree)/uploadShare-held)), nil
}

// quotaLeft is the disk that an account may still give to servers. A world that
// does not fit into it could not become one.
func (s *Service) quotaLeft(ctx context.Context, a core.Actor) (int64, error) {
	if a.Admin {
		return s.maxZip, nil
	}
	u, err := s.Store.GetUser(ctx, a.UserID)
	if err != nil {
		return 0, err
	}
	if u.Quota.Servers == 0 {
		return 0, httpx.QuotaExceeded("This account may not create servers. Ask an admin.")
	}
	if u.Quota.DiskMB == 0 {
		return s.maxZip, nil
	}
	used, err := s.Store.UsageOf(ctx, a.UserID)
	return max(0, int64(u.Quota.DiskMB-used.DiskMB)) << 20, err
}

// megabytes rounds up, so that a limit is never shown as reached by itself.
func megabytes(n int64) int64 { return (n + 1<<20 - 1) >> 20 }

// mine returns the slot of the caller.
func (s *Service) mine(r *http.Request) (*slot, core.Actor, error) {
	a, ok := core.ActorFrom(r.Context())
	if !ok || !userID.MatchString(a.UserID) {
		return nil, a, httpx.Unauthorized()
	}
	return s.slot(a.UserID), a, nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	sl, a, err := s.mine(r)
	if err != nil {
		return err
	}
	return s.reply(w, r, http.StatusOK, sl, a)
}

func (s *Service) reply(w http.ResponseWriter, r *http.Request, status int, sl *slot, a core.Actor) error {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	world, err := s.view(r.Context(), sl, a)
	if e := (*httpx.Error)(nil); errors.As(err, &e) { // who may not create servers has no room
		err = nil
	}
	if err != nil {
		return err
	}
	return httpx.JSON(w, status, world)
}

var errRunning = httpx.Conflict("Your last world is still being brought over. Wait until that is done, or cancel it.")

var errSettling = httpx.Conflict("What became of your last try is not settled yet, because its node has to answer first. It goes on by itself. If you are sure that you do not need that server, delete it, and you can upload again at once.")

// occupied says why the slot takes nothing new.
func (sl *slot) occupied() error {
	if sl.stop != nil {
		return errRunning
	}
	return errSettling
}

// put receives a zip and answers with what is in it. One that arrived before is
// replaced; an upload that hangs gives way.
func (s *Service) put(w http.ResponseWriter, r *http.Request) error {
	sl, a, err := s.mine(r)
	if err != nil {
		return err
	}
	size := r.ContentLength
	if size <= 0 {
		return &httpx.Error{Status: http.StatusLengthRequired, Body: api.Error{Code: "invalid", Message: "The upload has to say how large it is."}}
	}
	if size > s.maxZip {
		return refuse("This zip is too large. At most %d GB can be uploaded.", s.maxZip>>30)
	}
	left, err := s.quotaLeft(r.Context(), a)
	if err != nil {
		return err
	}
	if size > left {
		return httpx.QuotaExceeded("This zip has %d MB, and your quota leaves %d MB of disk for new servers. Ask an admin for more.", megabytes(size), left>>20)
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
		if sl.stop != nil || sl.saved.ServerID != "" || sl.saved.World.State == "running" {
			err := sl.occupied()
			sl.mu.Unlock()
			return err
		}
		if sl.upload == nil {
			if err := s.reserve(sl, size); err != nil {
				sl.mu.Unlock()
				return err
			}
			sl.upload = end
			sl.mu.Unlock()
			break
		}
		other := sl.upload
		sl.mu.Unlock()
		other()
	}
	world, err := s.receive(ctx, sl, r, rc)
	sl.mu.Lock()
	sl.upload = nil
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		s.clear(sl)
		sl.mu.Unlock()
		if ctx.Err() != nil {
			return refuse("The upload was interrupted. Nothing was kept of it; try again.")
		}
		return err
	}
	expires := time.Now().Add(keepZip).UTC()
	sl.saved = saved{World: api.World{Revision: store.NewID(), State: "ready", Percent: -1, ExpiresAt: &expires, Preview: &world.WorldPreview}}
	sl.save()
	sl.mu.Unlock()
	return s.reply(w, r, http.StatusOK, sl, a)
}

// reserve makes room for a zip in the place of the last one, or leaves that as
// it is when there is none.
func (s *Service) reserve(sl *slot, size int64) error {
	s.mu.Lock()
	room, err := s.room(sl)
	if err != nil || size > room {
		s.mu.Unlock()
		if err != nil {
			return err
		}
		return httpx.Conflict("This zip has %d MB, and the panel has room for %d MB right now. An admin can make some on its disk; uploads of others are also deleted after a day.", megabytes(size), room>>20)
	}
	sl.held.Add(size) // beside the old one, until that is gone
	s.mu.Unlock()
	return s.empty(sl, size)
}

func (s *Service) receive(ctx context.Context, sl *slot, r *http.Request, rc *http.ResponseController) (*world, error) {
	dir := sl.dir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	full := httpx.Conflict("The disk of the panel became full meanwhile. An admin has to make room first.")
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
		size += int64(n)           // never more than announced; the HTTP server sees to that
		if size-checked > 64<<20 { // games and backups fill the disk too
			checked = size
			if free, err := s.free(dir); err != nil || free < s.keepFree {
				return nil, errors.Join(full, err)
			}
		}
		if _, err := f.Write(buf[:n]); err != nil {
			return nil, errors.Join(full, err)
		}
		sl.written.Add(int64(n))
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
	world, err := read(ctx, f, size)
	if err != nil {
		return nil, err
	}
	world.Targets = s.catalog.targets(ctx, world.Version)
	for i, t := range world.Targets {
		world.Targets[i].SizeBytes = world.sizes[t.TemplateID]
	}
	if err := f.Sync(); err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil { // Windows renames no open file
		return nil, err
	}
	return world, os.Rename(part, filepath.Join(dir, zipName))
}

// delete cancels whatever goes on, an upload or a run, and forgets the zip,
// except that a cancelled run keeps it for another try. ?revision= names the
// upload that was looked at, so that an old page does not end a newer one.
func (s *Service) delete(w http.ResponseWriter, r *http.Request) error {
	sl, _, err := s.mine(r)
	if err != nil {
		return err
	}
	sl.mu.Lock()
	stop, done, upload := sl.stop, sl.done, sl.upload
	if seen, now := r.URL.Query().Get("revision"), sl.saved.World.Revision; seen != now {
		sl.mu.Unlock()
		if now == "" && upload == nil { // it is gone already
			return httpx.NoContent(w)
		}
		return httpx.Conflict("Another world was uploaded since, maybe in another tab, so nothing was deleted. Look at it again first.")
	}
	if stop == nil && upload == nil {
		if sl.saved.ServerID != "" || sl.saved.World.State == "running" {
			sl.mu.Unlock()
			return errSettling
		}
		s.clear(sl)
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
