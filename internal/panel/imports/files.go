package imports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/brand"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
)

const (
	packTime   = 16 * time.Minute // the panels themselves wait 15 for their node
	packWait   = 2 * time.Hour    // for an archive whose request a proxy has given up
	copyTries  = 3
	deleteTime = time.Minute
)

var stallTime = 2 * time.Minute // without a single byte; shorter in tests

// Archives of Wings are called archive-2026-12-29T041143+0100.tar.gz.
var wingsArchive = regexp.MustCompile(`^archive-[0-9T:+Z.-]+\.tar\.gz$`)

const ownArchive = brand.Slug + "-import-"

type remoteFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Link bool   `json:"is_symlink"`
}

func listRoot(ctx context.Context, r *remote, uuid string) ([]remoteFile, error) {
	var l list[remoteFile]
	if err := r.call(ctx, http.MethodGet, clientAPI, onServer(uuid, "files/list?directory=%2F"), nil, &l); err != nil {
		return nil, err
	}
	out := make([]remoteFile, len(l.Data))
	for i, d := range l.Data {
		out[i] = d.Attributes
	}
	return out, nil
}

// files brings the whole server directory over.
func (x *run) files(sourceID, id string) error {
	x.mu.Lock()
	src := *x.job.Servers[sourceID]
	kind := x.job.Flavour
	x.mu.Unlock()
	x.sweepOne(sourceID) // what an earlier try could not delete

	x.change(sourceID, func(o *api.ImportServer, _ *source) { o.State = "packing" })
	there, err := listRoot(x.ctx, x.remote, src.UUID)
	if err != nil {
		return err
	}
	var names, before []string
	for _, f := range there {
		if wingsArchive.MatchString(f.Name) {
			before = append(before, f.Name)
		}
		if !strings.HasPrefix(f.Name, ownArchive) {
			names = append(names, f.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	name := ""
	if kind.Panel == "pelican" {
		name = ownArchive + id
	}
	x.change(sourceID, func(_ *api.ImportServer, s *source) {
		s.Packing, s.Before, s.Archive = true, before, ""
		if name != "" {
			s.Archive = name + ".tar.gz"
		}
	})
	archive, err := x.pack(sourceID, src.UUID, name, names, before)
	if err != nil {
		if x.ctx.Err() == nil { // else pack sees to it
			x.sweepOne(sourceID)
		}
		return err
	}
	x.change(sourceID, func(_ *api.ImportServer, s *source) { s.Packing, s.Before, s.Archive = false, nil, archive })
	defer x.sweepOne(sourceID)

	x.change(sourceID, func(o *api.ImportServer, _ *source) { o.State = "copying" })
	if err := x.copy(sourceID, id, src, archive); err != nil {
		return err
	}
	for _, m := range matchFor(x.templateOf(id)).moves {
		if slices.ContainsFunc(names, func(n string) bool { return "/"+n == m[1] }) {
			continue // there is one from the old server already
		}
		if err := x.put(id, m[0], m[1]); err != nil {
			return err
		}
	}
	return nil
}

func (x *run) templateOf(id string) string {
	srv, err := x.s.Store.GetServer(x.ctx, id, "")
	if err != nil {
		return ""
	}
	return srv.TemplateID
}

// put moves something to where the template expects it.
func (x *run) put(id, from, to string) error {
	aside := to + ".old-panel"
	if err := x.s.Servers.FileOp(x.ctx, id, api.FileOp{Op: "rename", Path: from, To: aside}); isNotFound(err) {
		return nil // the old server had none
	} else if err != nil {
		return err
	}
	// The installation left an empty one.
	if err := x.s.Servers.FileOp(x.ctx, id, api.FileOp{Op: "delete", Paths: []string{to}}); err != nil && !isNotFound(err) {
		return err
	}
	return x.s.Servers.FileOp(x.ctx, id, api.FileOp{Op: "rename", Path: aside, To: to})
}

// pack has the old panel make the archive and returns its name. A cancelled
// import does not wait for it, but still deletes it as soon as it is there.
func (x *run) pack(sourceID, uuid, name string, names, before []string) (string, error) {
	body := map[string]any{"root": "/", "files": names}
	if name != "" { // Pelican
		body["name"], body["extension"] = name, "tar.gz"
	}
	type answer struct {
		file item[remoteFile]
		err  error
	}
	got := make(chan answer, 1)
	go func() {
		// Hanging up would not stop the old node, only hide the name from us.
		var a answer
		ctx, cancel := context.WithTimeout(context.WithoutCancel(x.ctx), packTime)
		defer cancel()
		defer context.AfterFunc(x.s.ctx, cancel)()
		var b []byte
		if b, a.err = x.remote.raw(ctx, http.MethodPost, clientAPI, onServer(uuid, "files/compress"), body, packTime); a.err == nil {
			a.err = decode(b, &a.file)
		}
		got <- a
	}()
	var a answer
	select {
	case a = <-got:
	case <-x.ctx.Done():
		go func() {
			<-got
			if x.s.ctx.Err() == nil {
				x.sweepOne(sourceID)
			}
		}()
		return "", x.ctx.Err()
	}
	if a.err == nil {
		if n := a.file.Attributes.Name; n != "" && !strings.ContainsAny(n, "/\\") {
			return n, nil
		}
		return "", &remoteError{0, "The old panel did not say how it named the archive."}
	}
	s := status(a.err)
	if strings.Contains(a.err.Error(), "disk space") {
		return "", &remoteError{s, "The old server has no room for the temporary archive. Raise its disk limit there, or delete files it does not need, and try again."}
	}
	if s == 0 || s >= 500 { // the panel or a proxy lost patience; the node goes on packing
		return x.await(uuid, name, before, a.err)
	}
	return "", a.err
}

func decode(b []byte, v any) error {
	if err := json.Unmarshal(b, v); err != nil {
		return &remoteError{0, "The old panel gave an answer that this version cannot read."}
	}
	return nil
}

// await watches the directory until an archive that was not there before stops
// growing.
func (x *run) await(uuid, name string, before []string, cause error) (string, error) {
	const every, calm = 10, 3
	var last remoteFile
	same, missing := 0, 0
	for end := time.Now().Add(packWait); time.Now().Before(end); {
		if err := sleep(x.ctx, every*x.s.pace*3); err != nil {
			return "", err
		}
		there, err := listRoot(x.ctx, x.remote, uuid)
		if err != nil {
			return "", err
		}
		f, ok := newArchive(there, name, before)
		switch {
		case !ok:
			if missing++; missing == calm {
				return "", cause // it never began, or failed and was removed
			}
			continue
		case f == last && f.Size > 0:
			same++
		default:
			last, same = f, 0
		}
		missing = 0
		if same == calm {
			return f.Name, nil
		}
	}
	return "", &remoteError{0, "The old panel needed more than two hours to pack the files."}
}

// newArchive finds the archive we asked for. Without a name of our own it must
// be the only new one, or it could be somebody else's.
func newArchive(there []remoteFile, name string, before []string) (remoteFile, bool) {
	var found []remoteFile
	for _, f := range there {
		if (name != "" && strings.HasPrefix(f.Name, name+".")) || (name == "" && wingsArchive.MatchString(f.Name) && !slices.Contains(before, f.Name)) {
			found = append(found, f)
		}
	}
	if len(found) != 1 {
		return remoteFile{}, false
	}
	return found[0], true
}

// ---------- download ----------

// copy streams the archive through the panel into the new server. Nothing is
// kept in memory or on the panel's disk. Every try needs a new link: they
// expire, and Wings takes each only once.
func (x *run) copy(sourceID, id string, src source, archive string) error {
	var last error
	for try := range copyTries {
		if try > 0 {
			slog.Info("downloading from the old panel again", "import", x.imp.ID, "server", id, "err", last)
			if err := sleep(x.ctx, time.Duration(try)*10*x.s.pace); err != nil {
				return err
			}
		}
		again, err := x.copyOnce(sourceID, id, src, archive)
		if err == nil || !again || x.ctx.Err() != nil {
			return err
		}
		last = err
	}
	return last
}

func (x *run) copyOnce(sourceID, id string, src source, archive string) (again bool, err error) {
	var link item[struct {
		URL string `json:"url"`
	}]
	if err := x.remote.call(x.ctx, http.MethodGet, clientAPI, onServer(src.UUID, "files/download?file="+url.QueryEscape("/"+archive)), nil, &link); err != nil {
		return false, err
	}
	ctx, cancel := context.WithCancel(x.ctx)
	defer cancel()
	late := time.AfterFunc(stallTime, cancel) // a node that takes the request and then says nothing
	res, err := x.remote.download(ctx, link.Attributes.URL)
	if !late.Stop() && x.ctx.Err() == nil {
		if err == nil {
			res.Body.Close()
		}
		return true, unreachable("The old node", context.DeadlineExceeded)
	}
	if err != nil {
		return true, err
	}
	defer res.Body.Close()
	size := res.ContentLength
	if limit := int64(src.Limits.DiskMB) << 20; limit > 0 && size > limit {
		return false, httpx.Conflict("Its files are larger than its disk limit of %d MB, even packed.", src.Limits.DiskMB)
	}
	body := &counter{r: res.Body, stop: cancel}
	body.timer = time.AfterFunc(stallTime, body.stall)
	defer body.timer.Stop()
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		x.watch(ctx, sourceID, body, size)
	}()
	result, err := x.s.Servers.Unpack(ctx, id, body)
	broken := body.failed() // before cancel, which breaks it too
	cancel()
	<-watched
	if err != nil {
		// When the download broke, the node only knows that something is missing.
		if x.ctx.Err() == nil && broken != nil {
			return true, unreachable("The old node", broken)
		}
		var e *httpx.Error
		if errors.As(err, &e) && e.Status == http.StatusBadRequest {
			return true, httpx.Conflict("The archive from the old panel arrived damaged. %s", e.Body.Message)
		}
		return false, err
	}
	if n := len(result.DroppedLinks); n > 0 {
		x.change(sourceID, func(o *api.ImportServer, _ *source) {
			addWarnings(&o.Warnings, fmt.Sprintf("%s out of the server directory and did not come along: %s.",
				count(n, "link leads", "links lead"), clip(strings.Join(result.DroppedLinks, ", "), 300)))
		})
	}
	return false, nil
}

// download opens a signed address of an old node. No key goes along.
func (r *remote) download(ctx context.Context, link string) (*http.Response, error) {
	bad := &remoteError{0, "The old panel gave no usable download address."}
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, bad
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, bad
	}
	req.Header.Set("Accept-Encoding", "identity")
	who := "The old node " + u.Host
	res, err := r.http.Do(req)
	if err != nil {
		return nil, unreachable(who, err)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, &remoteError{res.StatusCode, fmt.Sprintf("%s did not hand out the archive (%s).", who, res.Status)}
	}
	return res, nil
}

// counter counts what was read and notices when nothing comes any more.
type counter struct {
	r     io.Reader
	n     atomic.Int64
	err   atomic.Pointer[error]
	timer *time.Timer
	stop  context.CancelFunc
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	if n > 0 {
		c.timer.Reset(stallTime)
	}
	if err != nil && err != io.EOF {
		c.err.CompareAndSwap(nil, &err)
	}
	return n, err
}

func (c *counter) stall() {
	err := error(context.DeadlineExceeded)
	c.err.CompareAndSwap(nil, &err)
	c.stop()
}

func (c *counter) failed() error {
	if p := c.err.Load(); p != nil {
		return *p
	}
	return nil
}

func (x *run) watch(ctx context.Context, sourceID string, body *counter, size int64) {
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		percent := -1
		if size > 0 {
			percent = int(min(body.n.Load()*100/size, 99))
		}
		x.mu.Lock()
		x.server(sourceID).Percent = percent
		x.mu.Unlock()
		select {
		case <-tick.C:
		case <-ctx.Done():
			return
		}
	}
}

// ---------- cleaning up on the old side ----------

// sweepOne deletes the temporary archive of a server, also when the import was
// cancelled. If that fails, people are told its name.
func (x *run) sweepOne(sourceID string) {
	x.mu.Lock()
	src := *x.job.Servers[sourceID]
	x.mu.Unlock()
	name, err := x.s.remove(x.s.ctx, x.remote, &src)
	x.change(sourceID, func(o *api.ImportServer, s *source) {
		if err == nil {
			s.Packing, s.Archive, s.Before = false, "", nil
		} else if x.s.ctx.Err() == nil {
			addWarnings(&o.Warnings, leftover(name))
		}
	})
}

func leftover(name string) string {
	if name == "" {
		name = "archive-….tar.gz"
	}
	return fmt.Sprintf("The temporary archive %s could not be deleted on the old panel. Delete it there.", name)
}

// remove deletes the archive that src speaks of, if there is one.
func (s *Service) remove(ctx context.Context, r *remote, src *source) (name string, err error) {
	if name = src.Archive; name == "" && !src.Packing {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTime)
	defer cancel()
	there, err := listRoot(ctx, r, src.UUID)
	if err != nil {
		return name, err
	}
	if src.Packing { // it may not be there, or not be finished
		f, ok := newArchive(there, strings.TrimSuffix(name, ".tar.gz"), src.Before)
		if !ok {
			return name, nil
		}
		name = f.Name
	} else if !slices.ContainsFunc(there, func(f remoteFile) bool { return f.Name == name }) {
		return name, nil
	}
	err = r.call(ctx, http.MethodPost, clientAPI, onServer(src.UUID, "files/delete"), map[string]any{"root": "/", "files": []string{name}}, nil)
	if status(err) == http.StatusNotFound {
		err = nil
	}
	return name, err
}

// sweep deletes what an interrupted panel left on the old one, in the background.
func (s *Service) sweep(importID string, j *job) {
	left := false
	for _, src := range j.Servers {
		left = left || src.Packing || src.Archive != ""
	}
	if !left {
		return
	}
	go func() {
		imp, err := s.Store.GetImport(s.ctx, importID)
		if err != nil {
			return
		}
		base, err := url.Parse(imp.URL)
		if err != nil {
			return
		}
		r := newRemote(base, j.Keys, s.pace)
		defer r.close()
		for _, src := range j.Servers {
			if name, err := s.remove(s.ctx, r, src); err != nil && s.ctx.Err() == nil {
				slog.Warn("a temporary archive is left on the old panel", "import", importID, "file", name, "err", err)
			}
		}
	}()
}
