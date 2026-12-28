package addons

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

const (
	maxDepth = 8
	maxSteps = 40
)

// plan is everything one install or update will do. It is complete before the
// first file is touched.
type plan struct {
	s        *Service
	t        *target
	steps    []step // dependencies first
	seen     map[string]bool
	warnings []string
}

type step struct {
	src        source
	project    project
	version    version
	dependency bool
	needs      []string // keys of store.Addon
}

func (p *plan) warn(format string, a ...any) {
	if w := fmt.Sprintf(format, a...); !slices.Contains(p.warnings, w) {
		p.warnings = append(p.warnings, w)
	}
}

// choose returns the named version, or the newest one that fits. allowed are
// the channels to look in first; an unfinished version is better than none.
func (p *plan) choose(ctx context.Context, src source, pr project, versionID string, allowed []string) (version, error) {
	f := p.t.fit
	if versionID != "" {
		v, err := src.version(ctx, f, pr.ID, versionID)
		if err != nil {
			return v, p.s.explain(err, src, "")
		}
		if !v.Compatible && f.Game != "" {
			p.warn("%s %s was not made for this server (%s).", pr.Name, v.Name, f.Game)
		}
		return v, nil
	}
	if f.Game == "" && (src.id() != "modrinth" || !f.proxy()) {
		return version{}, p.t.unknownGame()
	}
	list, err := src.versions(ctx, f, pr.ID, true)
	if err != nil {
		return version{}, p.s.explain(err, src, pr.Name)
	}
	if v, ok := newest(f, list, allowed); ok {
		return v, nil
	}
	if v, ok := newest(f, list, channels("alpha")); ok {
		p.warn("%s has no finished release for this server yet, so the %s version %s was used.", pr.Name, v.Channel, v.Name)
		return v, nil
	}
	return version{}, httpx.Conflict("%s has no version for %s %s on %s.", pr.Name, f.Loaders[0], f.Game, src.title())
}

func (p *plan) add(ctx context.Context, src source, pr project, v version, dependency bool, depth int) error {
	if v.External != "" || v.File == "" || v.URL == "" {
		if v.External != "" {
			return httpx.Conflict("%s %s is not kept on %s but on another website, which the panel does not download from. "+
				"Download it there and upload it to the %s folder: %s", pr.Name, v.Name, src.title(), p.t.fit.Dir, tidy(v.External, 300))
		}
		return httpx.Conflict("%s %s has no .jar file for this server.", pr.Name, v.Name)
	}
	if v.Size > maxJar {
		return httpx.Conflict("%s %s is larger than %d MB.", pr.Name, v.Name, maxJar>>20)
	}
	key := src.id() + ":" + pr.ID
	p.seen[key] = true
	if depth > maxDepth || len(p.seen) > maxSteps {
		return httpx.Conflict("%s needs more other add-ons than the panel installs at once.", pr.Name)
	}
	for _, id := range v.Conflicts {
		if a, ok := p.t.installed(src.id(), id); ok {
			p.warn("%s says that it does not work together with %s.", pr.Name, a.Name)
		}
	}
	var needs []string
	for _, n := range v.Needs {
		key, err := p.need(ctx, src, pr, n, depth)
		if err != nil {
			return err
		}
		if key != "" {
			needs = append(needs, key)
		}
	}
	p.steps = append(p.steps, step{src, pr, v, dependency, needs})
	return nil
}

// need plans one dependency unless it is there already, and returns the key of
// what fulfils it: possibly the same add-on from another source.
func (p *plan) need(ctx context.Context, src source, by project, n need, depth int) (key string, err error) {
	name := cmp(tidy(n.Name, 100), "another add-on")
	if !idRe.MatchString(n.ProjectID) {
		if a, ok := p.t.twin("", n.Name); ok {
			return a.Key(), nil
		}
		where := ""
		if strings.HasPrefix(n.URL, "https://") {
			where = " You find it at " + tidy(n.URL, 300) + "."
		}
		p.warn("%s also needs %s, which the panel cannot install.%s", by.Name, name, where)
		return "", nil
	}
	key = src.id() + ":" + n.ProjectID
	if p.seen[key] {
		return key, nil // on its way, or part of a circle
	}
	if a, ok := p.t.installed(src.id(), n.ProjectID); ok {
		file, enabled, _ := p.t.find(a)
		if file != "" {
			if !enabled {
				p.warn("%s needs %s, which is turned off.", by.Name, a.Name)
			}
			return key, nil
		}
	}
	pr, err := src.project(ctx, n.ProjectID)
	if err != nil {
		return "", p.s.explain(err, src, name)
	}
	if a, ok := p.t.twin(src.id(), pr.Name, pr.Slug); ok {
		return a.Key(), nil
	}
	v, err := p.choose(ctx, src, pr, "", channels("release"))
	var e *httpx.Error
	if errors.As(err, &e) && e.Status == 409 {
		return "", httpx.Conflict("%s needs %s. %s", by.Name, pr.Name, e.Body.Message)
	}
	if err != nil {
		return "", err
	}
	return key, p.add(ctx, src, pr, v, true, depth+1)
}

// run downloads the files, dependencies first, and enters each one in the
// books as soon as it is in place.
func (p *plan) run(ctx context.Context) ([]api.Addon, error) {
	t := p.t
	type job struct {
		step
		row   store.Addon
		on    bool
		fetch nodeapi.FetchRequest
	}
	var jobs []job
	taken := map[string]string{}
	for _, st := range p.steps {
		row := row(t, st.src, st.project, st.version)
		row.Dependency, row.Needs = st.dependency, st.needs
		name, old, on := st.version.File, "", true
		if had, ok := t.installed(st.src.id(), st.project.ID); ok {
			row.Dependency = had.Dependency && st.dependency // once chosen by a person, always so
			if old, on, _ = t.find(had); old == "" {
				on = true
			}
		}
		if !on {
			name += off // an update must not turn it on again
		}
		for _, n := range []string{st.version.File, st.version.File + off} {
			if _, there := t.files[n]; there && n != old {
				return nil, httpx.Conflict("A file named %s is already in the %s folder. Delete or rename it first.", n, t.fit.Dir)
			}
		}
		if other := taken[strings.ToLower(name)]; other != "" {
			return nil, httpx.Conflict("%s and %s both come as %s.", other, st.project.Name, name)
		}
		taken[strings.ToLower(name)] = st.project.Name
		f := nodeapi.FetchRequest{URL: st.version.URL, SHA512: st.version.SHA512, SHA256: st.version.SHA256,
			Path: "/" + path.Join(t.fit.Dir, name), MaxBytes: st.version.Size}
		if f.MaxBytes <= 0 {
			f.MaxBytes = maxJar
		}
		if old != "" {
			f.Replace = "/" + path.Join(t.fit.Dir, old)
		}
		jobs = append(jobs, job{st, row, on, f})
	}

	items := []api.Addon{}
	var ids []string
	for _, j := range jobs {
		var e api.FileEntry
		if err := t.node.Do(ctx, "POST", t.path("/fetch"), j.fetch, &e); err != nil {
			return items, p.failed(j.project.Name, len(ids), err)
		}
		if j.on {
			p.s.touched(t.srv.ID)
		}
		j.row.SizeBytes = e.Size
		id, err := p.s.Store.SaveAddon(ctx, j.row)
		if err != nil {
			return items, err
		}
		ids = append(ids, id)
	}
	if err := p.s.look(ctx, t); err != nil {
		return items, err
	}
	for _, id := range slices.Backward(ids) { // what was asked for comes first
		if i := slices.IndexFunc(t.rows, func(a store.Addon) bool { return a.ID == id }); i >= 0 {
			items = append(items, p.s.view(t, t.rows[i]))
		}
	}
	return items, nil
}

func (p *plan) failed(name string, done int, err error) error {
	var e *httpx.Error
	if !errors.As(err, &e) {
		return err
	}
	msg := name + " could not be installed. " + e.Body.Message
	if done > 0 {
		msg += " What it needs is already in place, so trying again continues from here."
	}
	return &httpx.Error{Status: e.Status, Body: api.Error{Code: e.Body.Code, Message: msg}}
}

// restart reminds of what a game only does when it starts.
func (p *plan) restart() {
	if s := p.t.ref.State; s == "running" || s == "starting" {
		p.warn("Restart the server to load the change.")
	}
}

// change prepares a mutation: access, a lock, and a context that a browser
// tab closed too early does not end.
func (s *Service) change(ctx context.Context, serverID string) (*target, context.Context, func(), error) {
	a, _ := core.ActorFrom(ctx)
	if _, err := s.Servers.Authorize(ctx, a, serverID, api.PermFilesWrite); err != nil {
		return nil, nil, nil, err // before anybody can make others wait for the lock
	}
	l := s.lock(serverID)
	l.Lock()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fetchTimeout)
	done := func() { cancel(); l.Unlock() }
	t, err := s.open(ctx, serverID, api.PermFilesWrite)
	switch {
	case err != nil:
	case t.node == nil:
		err = unsupported()
	case t.ref.State == "installing":
		err = httpx.Conflict("The server is being installed. Wait until that is done.")
	}
	if err != nil {
		done()
		return nil, nil, nil, err
	}
	return t, ctx, done, nil
}

func (s *Service) install(ctx context.Context, serverID string, req api.InstallAddonRequest) (api.AddonChange, error) {
	none := api.AddonChange{}
	if !idRe.MatchString(req.ProjectID) || (req.VersionID != "" && !idRe.MatchString(req.VersionID)) {
		return none, httpx.Invalid("This is not a project or version id.", map[string]string{"project_id": "Unknown project."})
	}
	t, ctx, done, err := s.change(ctx, serverID)
	if err != nil {
		return none, err
	}
	defer done()
	src, err := s.source(t, req.Source)
	if err != nil {
		return none, err
	}
	_ = s.recognise(ctx, t) // so that what is there already is not installed twice

	pr, err := src.project(ctx, req.ProjectID)
	if err != nil {
		return none, s.explain(err, src, "")
	}
	if a, ok := t.installed(src.id(), pr.ID); ok {
		if file, _, _ := t.find(a); file != "" {
			return none, httpx.Conflict("%s is already installed.", a.Name)
		}
	}
	if a, ok := t.twin(src.id(), pr.Name, pr.Slug); ok {
		return none, httpx.Conflict("%s is already installed from the other source. Remove that one first.", a.Name)
	}
	p := &plan{s: s, t: t, seen: map[string]bool{}, warnings: []string{}}
	v, err := p.choose(ctx, src, pr, req.VersionID, channels("release"))
	if err != nil {
		return none, err
	}
	if err := p.add(ctx, src, pr, v, false, 0); err != nil {
		return none, err
	}
	defer s.changed(t) // also after an error: some of it may be there
	items, err := p.run(ctx)
	if err != nil {
		return none, err
	}
	p.restart()
	data := map[string]any{"name": items[0].Name, "version": items[0].Version, "source": src.id()}
	if len(items) > 1 {
		data["dependencies"] = names(items[1:])
	}
	s.record(ctx, t, "addon.install", data)
	return api.AddonChange{Items: items, Warnings: p.warnings}, nil
}

func names(items []api.Addon) []string {
	list := make([]string, len(items))
	for i, a := range items {
		list[i] = a.Name + " " + a.Version
	}
	return list
}

func (s *Service) record(ctx context.Context, t *target, event string, data map[string]any) {
	a, _ := core.ActorFrom(ctx)
	s.Recorder.Record(ctx, a, event, &t.ref, data)
}

func (s *Service) update(ctx context.Context, serverID, id string, req api.UpdateAddonRequest) (api.AddonChange, error) {
	none := api.AddonChange{}
	if req.VersionID != nil && *req.VersionID != "" && !idRe.MatchString(*req.VersionID) {
		return none, httpx.Invalid("This is not a version id.", map[string]string{"version_id": "Unknown version."})
	}
	t, ctx, done, err := s.change(ctx, serverID)
	if err != nil {
		return none, err
	}
	defer done()
	a, err := s.Store.GetAddon(ctx, serverID, id)
	if err != nil {
		return none, addonGone(err)
	}
	p := &plan{s: s, t: t, seen: map[string]bool{}, warnings: []string{}}
	items := []api.Addon{}
	if req.VersionID != nil {
		if items, err = p.update(ctx, a, *req.VersionID); err != nil {
			return none, err
		}
	}
	if req.Enabled != nil {
		if a, err = s.Store.GetAddon(ctx, serverID, id); err != nil {
			return none, addonGone(err)
		}
		if err := s.enable(ctx, t, a, *req.Enabled); err != nil {
			return none, err
		}
	}
	if !slices.ContainsFunc(items, func(i api.Addon) bool { return i.ID == id }) || req.Enabled != nil {
		items = slices.DeleteFunc(items, func(i api.Addon) bool { return i.ID == id })
		items = slices.Insert(items, 0, s.view(t, a))
	}
	p.restart()
	return api.AddonChange{Items: items, Warnings: p.warnings}, nil
}

func addonGone(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return httpx.NotFound("Add-on")
	}
	return err
}

func (p *plan) update(ctx context.Context, a store.Addon, versionID string) ([]api.Addon, error) {
	s, t := p.s, p.t
	src, err := s.source(t, a.Source)
	if err != nil {
		return nil, err
	}
	pr, err := src.project(ctx, a.ProjectID)
	if err != nil {
		return nil, s.explain(err, src, a.Name)
	}
	v, err := p.choose(ctx, src, pr, versionID, channels(a.Channel))
	if err != nil {
		return nil, err
	}
	_, _, there := t.find(a)
	if there && (v.ID == a.VersionID || versionID == "" && !v.Published.After(a.PublishedAt)) {
		p.warnings = []string{}
		p.warn("%s is already up to date.", a.Name)
		return []api.Addon{}, nil
	}
	if err := p.add(ctx, src, pr, v, a.Dependency, 0); err != nil {
		return nil, err
	}
	defer s.changed(t)
	items, err := p.run(ctx)
	if err != nil {
		return nil, err
	}
	data := map[string]any{"name": a.Name, "from": a.Version, "to": items[0].Version}
	if len(items) > 1 {
		data["dependencies"] = names(items[1:])
	}
	s.record(ctx, t, "addon.update", data)
	return items, nil
}

func (s *Service) enable(ctx context.Context, t *target, a store.Addon, on bool) error {
	name, is, _ := t.find(a)
	if name == "" {
		return httpx.Conflict("The file of %s is gone. Update or remove it.", a.Name)
	}
	if is == on {
		return nil
	}
	to, event := path.Base(a.File), "addon.enable"
	if !on {
		to, event = to+off, "addon.disable"
	}
	op := api.FileOp{Op: "rename", Path: "/" + path.Join(t.fit.Dir, name), To: "/" + path.Join(t.fit.Dir, to)}
	if err := t.node.Do(ctx, "POST", t.path("/ops"), op, nil); err != nil {
		return err
	}
	s.touched(t.srv.ID)
	s.record(ctx, t, event, map[string]any{"name": a.Name})
	s.changed(t)
	return s.look(ctx, t)
}

func (s *Service) remove(ctx context.Context, serverID, id string) error {
	t, ctx, done, err := s.change(ctx, serverID)
	if err != nil {
		return err
	}
	defer done()
	a, err := s.Store.GetAddon(ctx, serverID, id)
	if err != nil {
		return addonGone(err)
	}
	// A file that somebody replaced is theirs and stays.
	if name, on, ours := t.find(a); ours {
		op := api.FileOp{Op: "delete", Paths: []string{"/" + path.Join(t.fit.Dir, name)}}
		if err := t.node.Do(ctx, "POST", t.path("/ops"), op, nil); err != nil && !isNotFound(err) {
			return err
		}
		if on {
			s.touched(serverID)
		}
	}
	if err := s.Store.DeleteAddon(ctx, serverID, id); err != nil {
		return addonGone(err)
	}
	s.record(ctx, t, "addon.remove", map[string]any{"name": a.Name, "version": a.Version})
	s.changed(t)
	return nil
}

func iconPath(key string) string { return "/api/addon-icons/" + url.PathEscape(key) }
