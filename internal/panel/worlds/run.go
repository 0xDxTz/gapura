package worlds

import (
	"archive/tar"
	"archive/zip"
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"time"

	"github.com/klauspost/compress/gzip"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/servers"
	"github.com/0xDxTz/gapura/internal/panel/store"
)

const (
	checkTime   = time.Hour
	installTime = time.Hour
	copyTime    = 6 * time.Hour
	awayTime    = 3 * time.Minute // a node may lose its connection for a moment
	// serverMB is what a server needs on the disk besides its world.
	serverMB = 512
)

// bring creates a server with the uploaded world. What a person could have got
// wrong is answered at once; the rest takes minutes and is told by get.
func (s *Service) bring(w http.ResponseWriter, r *http.Request) error {
	sl, a, err := s.mine(r)
	if err != nil {
		return err
	}
	var req api.BringWorldRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	sl.mu.Lock()
	defer sl.mu.Unlock()
	switch {
	case sl.stop != nil || sl.saved.ServerID != "":
		return sl.occupied()
	case sl.upload != nil || sl.saved.World.State != "ready":
		return httpx.Conflict("Upload the zip with your world first.")
	case req.Revision != sl.saved.World.Revision:
		return httpx.Conflict("This is not the world you looked at: another one was uploaded since, maybe in another tab. Look at it again before you go on.")
	}
	p := *sl.saved.World.Preview
	i := slices.IndexFunc(p.Targets, func(t api.WorldTarget) bool { return t.TemplateID == req.Server.TemplateID })
	if i < 0 {
		return httpx.Invalid("Servers of this template cannot start with a world.", map[string]string{"template_id": "Choose Paper or Vanilla."})
	}
	if problem := p.Targets[i].Problem; problem != "" {
		return httpx.Conflict("%s", problem)
	}
	fields := map[string]string{}
	if p.DataPackCount > 0 && !req.AcceptDataPacks {
		fields["accept_data_packs"] = "You need to accept this to continue."
	}
	if p.Loader != "" && !req.AcceptLoader {
		fields["accept_loader"] = "You need to accept this to continue."
	}
	size := p.Targets[i].SizeBytes
	need := int(megabytes(size)) + serverMB
	if d := req.Server.Limits.DiskMB; d > 0 && d < need {
		fields["limits.disk_mb"] = refuseText("With this world the server needs at least %d MB.", need)
	}
	// The one thing that the archive decides.
	if req.Server.Variables = maps.Clone(req.Server.Variables); req.Server.Variables == nil {
		req.Server.Variables = map[string]string{}
	}
	req.Server.Variables["VERSION"], req.Server.Variables["JAVA_VERSION"] = p.Version, java(p.Version)
	if err := s.Servers.CheckForWorld(r.Context(), a, req.Server); err != nil {
		var e *httpx.Error
		if !errors.As(err, &e) || e.Body.Fields == nil {
			return err
		}
		maps.Copy(fields, e.Body.Fields)
	}
	if len(fields) > 0 {
		return httpx.Invalid("Check the highlighted fields.", fields)
	}
	if shared, err := s.sharesDisk(r.Context(), req.Server.NodeID); err != nil {
		return err
	} else if shared {
		// Nothing is reserved yet: it may wait for hours until its turn comes.
		s.mu.Lock()
		err := s.fits(serverRoom(size))
		s.mu.Unlock()
		if err != nil {
			return err
		}
	}

	before := sl.saved
	sl.saved.Actor, sl.saved.Import, sl.saved.Began = a, store.NewID(), time.Now().UTC()
	world := &sl.saved.World
	world.State, world.Step, world.Percent, world.Error = "running", "waiting", -1, ""
	if err := sl.note(); err != nil { // without it nobody could clean up after a crash
		sl.saved = before
		return err
	}
	ctx, stop := context.WithCancel(s.ctx)
	sl.stop, sl.done = stop, make(chan struct{})
	importID := sl.saved.Import
	sl.owns.Store(importID)
	sl.ours = true
	s.wg.Go(func() { s.work(ctx, sl, a, req.Server, importID) })
	out, err := s.view(r.Context(), sl, a)
	if err != nil {
		out = sl.saved.World // it runs all the same
	}
	return httpx.JSON(w, http.StatusAccepted, out)
}

// sharesDisk tells whether the node is the one in the panel, which writes to the
// same disk. Without a name the panel chooses later, so only when there is no other.
func (s *Service) sharesDisk(ctx context.Context, nodeID string) (bool, error) {
	list, err := s.Store.ListNodes(ctx)
	if err != nil {
		return false, err
	}
	return !slices.ContainsFunc(list, func(n store.Node) bool { return !n.Local && (nodeID == "" || n.ID == nodeID) }), nil
}

// serverRoom is what an unpacked world of that size needs with its server.
func serverRoom(size int64) int64 { return size + serverMB<<20 }

// fits makes sure that there is room for need more bytes beside what others were
// promised. The caller holds s.mu. The node unpacks a world into its final
// place in all but name, so there is no third copy.
func (s *Service) fits(need int64) error {
	var others int64 // before asking what is free: see slot
	for _, sl := range s.slots {
		others += sl.held.Load() - sl.written.Load()
	}
	free, err := s.free(s.Dir)
	if err != nil {
		return err
	}
	if room := free - s.unpacking - s.keepFree - others; need > room {
		return httpx.Conflict("This world needs %d MB more on the disk of the panel, and there is room for %d MB. An admin has to make some first.", megabytes(need), max(0, room)>>20)
	}
	return nil
}

// promise is the room that a world was given while it is unpacked.
type promise struct {
	s         *Service
	size      int64 // of the world
	need      int64 // with its server
	sent      int64
	left      int64 // of need; part of s.unpacking. s.mu guards it.
	nodeLocal bool
	turn      bool // it is the one import that works; the next waits for release
}

// inFlight is how much of a world may be sent and not on the disk yet.
const inFlight = 64 << 20

// take reserves the room or says why not, in one step: whoever asks at the
// same moment sees either all of it or nothing.
func (p *promise) take() error {
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	if err := p.s.fits(p.need); err != nil {
		return err
	}
	p.left, p.nodeLocal = p.need, true
	p.s.unpacking += p.left
	return nil
}

// progress gives back what has become files. The part for the server stays.
func (p *promise) progress(n int64) {
	if !p.nodeLocal {
		return
	}
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	p.sent += n
	p.set(min(p.left, p.need-max(0, min(p.sent, p.size)-inFlight)))
}

func (p *promise) set(left int64) {
	p.s.unpacking += left - p.left
	p.left = left
}

// release gives back the rest, and then lets the next import begin. It may be
// called without either.
func (p *promise) release() {
	p.s.mu.Lock()
	p.set(0)
	p.s.mu.Unlock()
	if p.turn {
		<-p.s.turn
	}
}

func refuseText(format string, a ...any) string {
	return refuse(format, a...).(*httpx.Error).Body.Message
}

func (s *Service) work(ctx context.Context, sl *slot, a core.Actor, req api.CreateServerRequest, importID string) {
	p := &promise{s: s}
	id, err := s.inTurn(ctx, sl, a, req, importID, p)
	sl.mu.Lock()
	defer sl.mu.Unlock()
	defer close(sl.done)
	defer p.release() // what it wrote is in place by then, or deleted
	defer sl.stop()
	defer func() { sl.stop = nil }()
	if err == nil {
		s.finished(sl, id)
		return
	}
	if s.ctx.Err() != nil {
		return // the panel stops; its next start cleans up, when there is time for it
	}
	why := "Cancelled. Nothing was left behind."
	if ctx.Err() == nil {
		why = explain(err)
	}
	s.undo(s.ctx, sl, why)
}

func (s *Service) inTurn(ctx context.Context, sl *slot, a core.Actor, req api.CreateServerRequest, importID string, p *promise) (string, error) {
	select {
	case s.turn <- struct{}{}:
		p.turn = true
	case <-ctx.Done():
		return "", ctx.Err()
	}
	a, err := s.may(ctx, a)
	if err != nil {
		return "", err
	}
	s.step(sl, "checking", 0)
	return s.carry(ctx, sl, a, req, importID, p)
}

// carry does the steps in an order in which a server that could start is the
// very last thing that happens.
func (s *Service) carry(ctx context.Context, sl *slot, a core.Actor, req api.CreateServerRequest, importID string, p *promise) (id string, err error) {
	f, err := os.Open(filepath.Join(sl.dir, zipName))
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	world, err := read(ctx, f, info.Size()) // again, rather than trusting notes about it
	if err != nil {
		return "", err
	}
	if world.Version != req.Variables["VERSION"] {
		return "", errBroken
	}
	items, total := world.plans[req.TemplateID], world.sizes[req.TemplateID]

	check, cancel := context.WithTimeout(ctx, checkTime)
	defer cancel()
	if err := verify(check, items, s.meter(sl, total)); err != nil {
		return "", err
	}

	s.step(sl, "installing", -1)
	err = s.Servers.CreateForWorld(ctx, a, req, importID, func(server string) error {
		id = server
		sl.mu.Lock()
		defer sl.mu.Unlock()
		sl.saved.ServerID = id
		// Without this a panel that is killed would not know about the server.
		return sl.note()
	})
	if err != nil {
		return "", err
	}
	p.size, p.need = total, serverRoom(total)
	if err := s.occupy(ctx, id, p); err != nil {
		return "", err
	}
	if err := s.installed(ctx, id); err != nil {
		return "", err
	}

	s.step(sl, "copying", 0)
	percent := s.meter(sl, total)
	if err := s.send(ctx, id, importID, items, func(n int64) { percent(n); p.progress(n) }); err != nil {
		return "", err
	}
	s.step(sl, "finishing", -1)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if a, err = s.may(ctx, a); err != nil {
		return "", err
	}
	// From here on it is a server like any other, so an error is not about the world.
	if err := s.Servers.WorldDone(ctx, id, importID); err != nil {
		if state, gone := s.released(id); gone != nil || !state {
			return "", err
		}
		slog.Warn("the node did not take the settings of a server with its world yet", "server", id, "err", err)
	}
	s.Recorder.Record(context.WithoutCancel(ctx), a, "server.world", &core.ServerRef{ID: id, Name: req.Name, OwnerID: req.OwnerID},
		map[string]any{"world": world.Name, "version": world.Version})
	if req.StartAfterInstall {
		if err := s.Servers.Power(context.WithoutCancel(ctx), a, id, "start"); err != nil {
			slog.Warn("a server with its world did not start", "server", id, "err", err)
		}
	}
	return id, nil
}

// occupy reserves the room of an unpacked world when its node writes to the
// disk of the panel.
func (s *Service) occupy(ctx context.Context, id string, p *promise) error {
	srv, err := s.Store.GetServer(ctx, id, "")
	if errors.Is(err, store.ErrNotFound) {
		return servers.ErrWorldDeleted
	}
	if err != nil || !srv.NodeLocal {
		return err
	}
	return p.take()
}

// released tells whether the last step was saved, whatever came after it.
func (s *Service) released(id string) (bool, error) {
	srv, err := s.Store.GetServer(context.WithoutCancel(s.ctx), id, "")
	return err == nil && srv.WorldImport == "", err
}

func (s *Service) step(sl *slot, step string, percent int) {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	sl.saved.World.Step, sl.saved.World.Percent = step, percent
}

// meter turns bytes into the percentage of the present step.
func (s *Service) meter(sl *slot, total int64) func(int64) {
	var done int64
	last := 0
	return func(n int64) {
		done += n
		if p := int(done * 100 / max(total, 1)); p != last {
			last = p
			sl.mu.Lock()
			sl.saved.World.Percent = min(p, 100)
			sl.mu.Unlock()
		}
	}
}

// installed waits until the node has installed the server.
func (s *Service) installed(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, installTime)
	defer cancel()
	var away time.Time
	for {
		state, problem, err := s.Servers.MoveInState(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			return servers.ErrWorldDeleted
		}
		if err != nil {
			return err
		}
		switch state {
		case "installing":
			away = time.Time{}
		case "install_failed":
			return httpx.Conflict("The installation failed: %s", problem)
		case "unknown":
			if away.IsZero() {
				away = time.Now()
			} else if time.Since(away) > awayTime {
				return httpx.Conflict("The node of the new server is not connected.")
			}
		default:
			return nil
		}
		select {
		case <-time.After(s.poll):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// send packs the files anew while the node unpacks them.
func (s *Service) send(ctx context.Context, id, importID string, items []item, progress func(int64)) error {
	ctx, cancel := context.WithTimeout(ctx, copyTime)
	defer cancel()
	r, w := io.Pipe()
	packed := make(chan error, 1)
	go func() {
		err := pack(ctx, w, items, progress)
		w.CloseWithError(err)
		packed <- err
	}()
	err := s.Servers.PutWorld(ctx, id, importID, r)
	r.Close() // ends pack when the node gave up
	if perr := <-packed; perr != nil && !errors.Is(perr, io.ErrClosedPipe) {
		return perr // why the node saw a broken archive
	}
	return err
}

func pack(ctx context.Context, w io.Writer, items []item, progress func(int64)) error {
	zw, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(zw)
	buf := make([]byte, 256<<10)
	for _, i := range items {
		if err := packOne(ctx, tw, i, buf, progress); err != nil {
			return err
		}
	}
	return errors.Join(tw.Close(), zw.Close())
}

func packOne(ctx context.Context, tw *tar.Writer, i item, buf []byte, progress func(int64)) error {
	h := &tar.Header{Typeflag: tar.TypeReg, Name: path.Clean(i.to), Size: int64(i.file.UncompressedSize64), Mode: 0o644}
	if t := i.file.Modified; t.Year() > 1980 && t.Year() < 2200 {
		h.ModTime = t
	}
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	r, err := i.file.Open()
	if err != nil {
		return blame(ctx, err)
	}
	defer r.Close()
	_, err = io.CopyBuffer(struct{ io.Writer }{tw}, reader{ctx, r, progress}, buf)
	if errors.Is(err, zip.ErrChecksum) || errors.Is(err, zip.ErrFormat) {
		return errBroken
	}
	return err
}

// explain is the sentence a person reads about an error.
func explain(err error) string {
	var h *httpx.Error
	switch {
	case errors.As(err, &h):
		for _, k := range slices.Sorted(maps.Keys(h.Body.Fields)) {
			return h.Body.Message + " " + h.Body.Fields[k]
		}
		return h.Body.Message
	case errors.Is(err, context.DeadlineExceeded):
		return "It took too long."
	}
	slog.Error("bringing a world failed", "err", err)
	return "Something went wrong on the panel. The log has details."
}
