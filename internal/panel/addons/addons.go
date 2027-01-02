// Package addons finds plugins and mods on Modrinth and Hangar and installs
// them on game servers. The panel chooses versions and keeps the books; the
// node downloads the files and checks their sums.
package addons

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/template"
)

const (
	nodeTimeout  = 30 * time.Second
	fetchTimeout = 11 * time.Minute // the node gives up a little earlier
	maxJar       = 512 << 20
	maxSums      = 5000
)

// Node is one connected node, see nodes.Client.
type Node interface {
	Do(ctx context.Context, method, path string, in, out any) error
	Read(ctx context.Context, path string, limit int64) ([]byte, error)
}

type Options struct {
	Store     *store.Store
	Servers   core.Servers
	Recorder  core.Recorder
	Templates interface {
		Get(ctx context.Context, id string) (template.Template, error)
	}
	Node    func(nodeID, nodeName string) (Node, error)
	Started func(serverID string) time.Time // zero = not running
	Publish func(api.Frame)                 // to everybody who has the server open
}

type Service struct {
	Options
	modrinth *modrinth
	hangar   *hangar
	icons    *icons

	mu    sync.Mutex
	locks map[string]*sync.Mutex // one change per server at a time
	sums  map[string]string      // of files by server, name, size and time
	last  map[string]time.Time   // when the panel last changed what a server loads
}

func New(o Options) *Service {
	return &Service{Options: o, modrinth: newModrinth(), hangar: newHangar(), icons: newIcons(),
		locks: map[string]*sync.Mutex{}, sums: map[string]string{}, last: map[string]time.Time{}}
}

func (s *Service) lock(serverID string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.locks[serverID]
	if l == nil {
		l = &sync.Mutex{}
		s.locks[serverID] = l
	}
	return l
}

// target is one server with everything a request needs to know about it.
type target struct {
	ref  core.ServerRef
	srv  store.Server
	fit  fit
	node Node

	rows  []store.Addon
	files map[string]api.FileEntry // .jar and .jar.disabled in the folder, by name
}

func unsupported() error {
	return httpx.Conflict("The template of this server does not say which plugins or mods it takes.")
}

// open checks access and reads what is on disk. The target has no node when
// the template knows no add-ons.
func (s *Service) open(ctx context.Context, serverID, perm string) (*target, error) {
	a, _ := core.ActorFrom(ctx)
	ref, err := s.Servers.Authorize(ctx, a, serverID, perm)
	if err != nil {
		return nil, err
	}
	t := &target{ref: ref, files: map[string]api.FileEntry{}}
	if t.srv, err = s.Store.GetServer(ctx, serverID, ""); err != nil {
		return nil, err
	}
	tpl, err := t.srv.Template()
	if err != nil {
		return nil, err
	}
	if tpl.Addons == nil {
		// Servers keep the template they were made from; one from before
		// add-ons existed gets by with what the template says today.
		if now, err := s.Templates.Get(ctx, t.srv.TemplateID); err == nil {
			tpl.Addons = now.Addons
		}
	}
	if tpl.Addons == nil {
		return t, nil
	}
	t.fit.Addons = *tpl.Addons
	if t.node, err = s.Node(t.srv.NodeID, t.srv.NodeName); err != nil {
		return nil, err
	}
	if t.fit.Game, err = t.gameVersion(ctx); err != nil {
		return nil, err
	}
	return t, s.look(ctx, t)
}

// look reads the books and the folder again.
func (s *Service) look(ctx context.Context, t *target) (err error) {
	if t.rows, err = s.Store.ListAddons(ctx, t.srv.ID); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, nodeTimeout)
	defer cancel()
	var list api.FileList
	err = t.node.Do(ctx, "GET", t.path("?"+url.Values{"path": {"/" + t.fit.Dir}}.Encode()), nil, &list)
	if err != nil && !isNotFound(err) { // no folder yet: nothing is installed
		return err
	}
	clear(t.files)
	for _, e := range list.Entries {
		if low := strings.ToLower(e.Name); e.Type != "dir" && (strings.HasSuffix(low, ".jar") || strings.HasSuffix(low, ".jar"+off)) {
			t.files[e.Name] = e
		}
	}
	return nil
}

func isNotFound(err error) bool {
	var e *httpx.Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

func (t *target) path(suffix string) string {
	return "/v1/servers/" + url.PathEscape(t.srv.ID) + "/files" + suffix
}

var gameRe = regexp.MustCompile(`^[0-9]+(\.[0-9]+)+[A-Za-z0-9._+-]*$`)

// gameVersion prefers what the install script wrote down over the setting,
// which may say "latest". It is empty when nobody knows.
func (t *target) gameVersion(ctx context.Context) (string, error) {
	if t.srv.UnknownVersion != "" { // then neither of the two is about its files
		return "", nil
	}
	if t.fit.VersionFile != "" {
		ctx, cancel := context.WithTimeout(ctx, nodeTimeout)
		defer cancel()
		b, err := t.node.Read(ctx, t.path("/content?"+url.Values{"path": {"/" + t.fit.VersionFile}}.Encode()), 65)
		if v := strings.TrimSpace(string(b)); err == nil && len(v) <= 64 && gameRe.MatchString(v) {
			return v, nil
		}
		if err != nil && !isNotFound(err) {
			return "", err
		}
	}
	if v := t.srv.Variables["VERSION"]; len(v) <= 64 && gameRe.MatchString(v) {
		return v, nil
	}
	return "", nil
}

func (t *target) unknownGame() error {
	if t.srv.UnknownVersion != "" {
		return httpx.Conflict("This server came from another panel, and nobody knows which version of the game it has, so the panel cannot tell what fits." + " " +
			"Open Reinstall in its settings and enter the version it really has, or choose a version of the add-on yourself.")
	}
	// Not by reinstalling: that could fetch a newer version, which converts the world.
	return httpx.Conflict("The panel does not know which version of the game this server has, so it cannot tell what fits." + " " +
		"Write the version it has into its settings, or choose a version of the add-on yourself.")
}

func (s *Service) sources(t *target) []source {
	list := []source{s.modrinth}
	if t.fit.Hangar != "" {
		list = append(list, s.hangar)
	}
	return list
}

func (s *Service) source(t *target, id string) (source, error) {
	if t.node == nil {
		return nil, unsupported()
	}
	for _, src := range s.sources(t) {
		if src.id() == id {
			return src, nil
		}
	}
	return nil, httpx.Invalid("This server cannot take add-ons from there.", map[string]string{"source": "Unknown source."})
}

// ---------- what is installed ----------

// off marks a file that the game does not load.
const off = ".disabled"

// find returns the name of an add-on's file as it is now.
func (t *target) find(a store.Addon) (name string, enabled, ok bool) {
	base := path.Base(a.File)
	for _, name := range []string{base, base + off} {
		if e, there := t.files[name]; there {
			return name, name == base, e.Type != "file" || e.Size == a.SizeBytes
		}
	}
	return "", false, false
}

// unmanaged lists files nobody installed here, or that took the place of one
// that was.
func (t *target) unmanaged() []string {
	names := []string{}
	for name := range t.files {
		if !slices.ContainsFunc(t.rows, func(a store.Addon) bool { have, _, ok := t.find(a); return ok && have == name }) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func (s *Service) view(t *target, a store.Addon) api.Addon {
	name, enabled, ok := t.find(a)
	if name == "" {
		name, enabled = path.Base(a.File), true
	}
	return api.Addon{
		ID: a.ID, Source: a.Source, ProjectID: a.ProjectID, Slug: a.Slug, Name: a.Name, Icon: s.icons.link(a.IconURL), URL: a.URL,
		VersionID: a.VersionID, Version: a.Version, File: path.Join(t.fit.Dir, name), Enabled: enabled, Dependency: a.Dependency,
		Missing: !ok, InstalledAt: a.InstalledAt, NeededBy: t.neededBy(a),
	}
}

// neededBy lists the add-ons that would break without this one. One whose file
// is gone needs nothing.
func (t *target) neededBy(a store.Addon) []string {
	names := []string{}
	for _, other := range t.rows {
		if file, _, _ := t.find(other); file != "" && other.ID != a.ID && slices.Contains(other.Needs, a.Key()) {
			names = append(names, other.Name)
		}
	}
	return names
}

func (t *target) installed(src, projectID string) (store.Addon, bool) {
	i := slices.IndexFunc(t.rows, func(a store.Addon) bool { return a.Source == src && a.ProjectID == projectID })
	if i < 0 {
		return store.Addon{}, false
	}
	return t.rows[i], true
}

// twin finds the same add-on installed from another source. There is no common
// id, but authors use the same name.
func (t *target) twin(src string, names ...string) (store.Addon, bool) {
	for _, a := range t.rows {
		if _, _, ok := t.find(a); a.Source == src || !ok {
			continue
		}
		for _, n := range names {
			if n != "" && (strings.EqualFold(a.Name, n) || strings.EqualFold(a.Slug, n)) {
				return a, true
			}
		}
	}
	return store.Addon{}, false
}

// recognise takes files into the books that somebody put there by hand, when
// Modrinth knows them. It is a convenience: errors are for the caller to ignore.
func (s *Service) recognise(ctx context.Context, t *target) error {
	strangers := t.unmanaged()
	if len(strangers) == 0 || len(strangers) > 300 {
		return nil
	}
	sums, err := s.hash(ctx, t, strangers)
	if err != nil || len(sums) == 0 {
		return err
	}
	list := []string{}
	for _, sum := range sums {
		list = append(list, sum)
	}
	slices.Sort(list)
	versions, projects, err := s.modrinth.identify(ctx, t.fit, slices.Compact(list))
	if err != nil {
		return err
	}
	changed := false
	for _, name := range strangers {
		v, ok := versions[sums[name]]
		p, known := projects[v.ProjectID]
		if !ok || !known {
			continue
		}
		old, had := t.installed("modrinth", p.ID)
		if _, _, fine := t.find(old); had && fine {
			continue // a second copy; the person has to decide
		}
		if _, dup := t.twin("modrinth", p.Slug, p.Name); dup {
			continue
		}
		row := row(t, s.modrinth, p, v)
		row.File, row.SizeBytes, row.SHA512 = path.Join(t.fit.Dir, strings.TrimSuffix(name, off)), t.files[name].Size, sums[name]
		row.Dependency = had && old.Dependency
		for _, n := range v.Needs {
			if n.ProjectID != "" {
				row.Needs = append(row.Needs, "modrinth:"+n.ProjectID)
			}
		}
		if _, err := s.Store.SaveAddon(ctx, row); err != nil {
			return err
		}
		changed = true
		if t.rows, err = s.Store.ListAddons(ctx, t.srv.ID); err != nil {
			return err
		}
	}
	if changed {
		s.changed(t)
	}
	return nil
}

// hash asks the node for the sums of files it was not asked about before.
func (s *Service) hash(ctx context.Context, t *target, names []string) (map[string]string, error) {
	key := func(name string) string {
		e := t.files[name]
		return strings.Join([]string{t.srv.ID, name, e.Modified.String(), strconv.FormatInt(e.Size, 10)}, "\x00")
	}
	out, ask := map[string]string{}, []string{}
	s.mu.Lock()
	for _, n := range names {
		if sum := s.sums[key(n)]; sum != "" {
			out[n] = sum
		} else if t.files[n].Type == "file" {
			ask = append(ask, "/"+path.Join(t.fit.Dir, n))
		}
	}
	s.mu.Unlock()
	if len(ask) == 0 {
		return out, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var res nodeapi.HashResponse
	if err := t.node.Do(ctx, "POST", t.path("/hash"), nodeapi.HashRequest{Paths: ask}, &res); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.sums) > maxSums {
		clear(s.sums)
	}
	for _, n := range names {
		if sum := res.SHA512["/"+path.Join(t.fit.Dir, n)]; len(sum) == 128 {
			out[n], s.sums[key(n)] = sum, sum
		}
	}
	return out, nil
}

func row(t *target, src source, p project, v version) store.Addon {
	return store.Addon{
		ServerID: t.srv.ID, Source: src.id(), ProjectID: p.ID, Slug: tidy(p.Slug, 100), Name: cmp(tidy(p.Name, 100), p.ID), IconURL: p.Icon, URL: p.URL,
		VersionID: v.ID, Version: cmp(tidy(v.Name, 100), v.ID), Channel: v.Channel, PublishedAt: v.Published,
		File: path.Join(t.fit.Dir, v.File), SizeBytes: v.Size, SHA512: v.SHA512, InstalledAt: time.Now(),
	}
}

func cmp(s, or string) string {
	if strings.TrimSpace(s) == "" {
		return or
	}
	return s
}

func (s *Service) changed(t *target) {
	s.Publish(api.Frame{Type: "addons", ServerID: t.srv.ID})
}

// touched notes that the game would load something else now.
func (s *Service) touched(serverID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last[serverID] = time.Now()
}

// restartNeeded reports whether that happened after the game started. What was
// changed before the panel started stands in the activity log.
func (s *Service) restartNeeded(ctx context.Context, serverID string) (bool, error) {
	started := s.Started(serverID)
	if started.IsZero() {
		return false, nil
	}
	s.mu.Lock()
	last, known := s.last[serverID]
	s.mu.Unlock()
	if !known {
		log, err := s.Store.ListActivity(ctx, store.ActivityFilter{ServerID: serverID, Event: "addon.", Limit: 1})
		if err != nil {
			return false, err
		}
		if len(log) > 0 {
			last = log[0].At
		}
		s.mu.Lock()
		if now, ok := s.last[serverID]; ok {
			last = now // changed meanwhile
		}
		s.last[serverID] = last
		s.mu.Unlock()
	}
	return last.After(started), nil
}

// updates finds newer versions: one request for everything from Modrinth, one
// per project for Hangar, which has nothing better.
func (s *Service) updates(ctx context.Context, t *target) (map[string]version, error) {
	out := map[string]version{}
	if t.fit.Game == "" && !t.fit.proxy() {
		return out, nil
	}
	offer := func(a store.Addon, v version) {
		if v.ID != "" && v.ID != a.VersionID && v.Published.After(a.PublishedAt) && v.Compatible && v.File != "" {
			out[a.ID] = v
		}
	}
	groups := map[string][]store.Addon{}
	for _, a := range t.rows {
		if a.Source == "modrinth" && a.SHA512 != "" {
			groups[a.Channel] = append(groups[a.Channel], a)
		}
	}
	for channel, list := range groups {
		sums := make([]string, len(list))
		for i, a := range list {
			sums[i] = a.SHA512
		}
		slices.Sort(sums) // for the cache
		found, err := s.modrinth.updates(ctx, t.fit, sums, channels(channel))
		if err != nil {
			return nil, s.explain(err, s.modrinth, "")
		}
		for _, a := range list {
			offer(a, found[a.SHA512])
		}
	}
	if t.fit.Hangar == "" || t.fit.Game == "" {
		return out, nil
	}
	for _, a := range t.rows {
		if a.Source != "hangar" {
			continue
		}
		list, err := s.hangar.versions(ctx, t.fit, a.ProjectID, true)
		if errors.Is(err, errNotFound) {
			continue // the project was deleted
		}
		if err != nil {
			return nil, s.explain(err, s.hangar, a.Name)
		}
		if v, ok := newest(t.fit, list, channels(a.Channel)); ok && v.External == "" {
			offer(a, v)
		}
	}
	return out, nil
}

// explain turns "not found" into a sentence; other errors already are one.
func (s *Service) explain(err error, src source, name string) error {
	if errors.Is(err, errNotFound) {
		if name == "" {
			name = "This project or version"
		}
		return &httpx.Error{Status: http.StatusNotFound, Body: api.Error{Code: "not_found", Message: name + " does not exist on " + src.title() + " any more."}}
	}
	return err
}
