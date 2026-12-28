package addons

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/brand"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	ver "github.com/0xDxTz/game-panel/internal/version"
)

const (
	pageSize    = 20
	maxOffset   = 5000
	maxVersions = 50
)

var errNoIcon = httpx.NotFound("Picture")

// newAgent is for file servers, which ask for no contact.
func newAgent() string { return brand.Slug + "/" + ver.Version }

func (s *Service) Routes(r core.Router) {
	r.Handle("GET /api/servers/{id}/addons", httpx.Handle(s.list))
	r.Handle("GET /api/servers/{id}/addons/search", httpx.Handle(s.search))
	r.Handle("GET /api/servers/{id}/addons/projects/{source}/{pid}", httpx.Handle(s.detail))
	r.Handle("POST /api/servers/{id}/addons", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var req api.InstallAddonRequest
		if err := httpx.Decode(r, &req); err != nil {
			return err
		}
		res, err := s.install(r.Context(), r.PathValue("id"), req)
		if err != nil {
			return err
		}
		return httpx.OK(w, res)
	}))
	r.Handle("PATCH /api/servers/{id}/addons/{aid}", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var req api.UpdateAddonRequest
		if err := httpx.Decode(r, &req); err != nil {
			return err
		}
		res, err := s.update(r.Context(), r.PathValue("id"), r.PathValue("aid"), req)
		if err != nil {
			return err
		}
		return httpx.OK(w, res)
	}))
	r.Handle("DELETE /api/servers/{id}/addons/{aid}", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		if err := s.remove(r.Context(), r.PathValue("id"), r.PathValue("aid")); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))
	r.Handle("GET /api/addon-icons/{key}", httpx.Handle(s.icons.serve))
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	ctx, id := r.Context(), r.PathValue("id")
	t, err := s.open(ctx, id, api.PermFilesRead)
	if err != nil {
		return err
	}
	out := api.AddonList{Sources: []string{}, Items: []api.Addon{}, Unmanaged: []string{}}
	if t.node == nil {
		return httpx.OK(w, out)
	}
	out.Supported, out.Kind, out.GameVersion = true, t.fit.Kind, t.fit.Game
	for _, src := range s.sources(t) {
		out.Sources = append(out.Sources, src.id())
	}
	var newer map[string]version
	if r.URL.Query().Get("updates") == "1" {
		// It writes to the books. While something is being installed, the
		// files just stay unknown until next time.
		if l := s.lock(id); l.TryLock() {
			if err = s.look(ctx, t); err == nil {
				_ = s.recognise(ctx, t)
			}
			l.Unlock()
			if err != nil {
				return err
			}
		}
		if newer, err = s.updates(ctx, t); err != nil {
			return err
		}
	}
	for _, a := range t.rows {
		v := s.view(t, a)
		if n, ok := newer[a.ID]; ok {
			v.Update = &api.AddonUpdate{VersionID: n.ID, Version: cmp(tidy(n.Name, 100), n.ID)}
		}
		out.Items = append(out.Items, v)
	}
	out.Unmanaged = t.unmanaged()
	if out.RestartNeeded, err = s.restartNeeded(ctx, id); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (s *Service) search(w http.ResponseWriter, r *http.Request) error {
	t, err := s.open(r.Context(), r.PathValue("id"), api.PermFilesRead)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	id := q.Get("source")
	if id == "" {
		id = s.modrinth.id()
	}
	src, err := s.source(t, id)
	if err != nil {
		return err
	}
	offset := 0
	if c := q.Get("cursor"); c != "" {
		if offset, err = strconv.Atoi(c); err != nil || offset < 0 || offset > maxOffset {
			return httpx.Invalid("The cursor is not valid.", map[string]string{"cursor": "Not valid."})
		}
	}
	query := strings.TrimSpace(tidy(q.Get("q"), 100))
	list, total, err := src.search(r.Context(), t.fit, query, q.Get("sort"), offset, pageSize)
	if err != nil {
		return s.explain(err, src, "")
	}
	page := api.Page[api.AddonProject]{Items: []api.AddonProject{}}
	for _, p := range list {
		page.Items = append(page.Items, s.show(t, src, p))
	}
	if next := offset + pageSize; next < total && next <= maxOffset {
		page.NextCursor = strconv.Itoa(next)
	}
	return httpx.OK(w, page)
}

func (s *Service) show(t *target, src source, p project) api.AddonProject {
	out := api.AddonProject{Source: src.id(), ID: p.ID, Slug: tidy(p.Slug, 100), Name: cmp(tidy(p.Name, 100), p.ID), Summary: tidy(p.Summary, 500),
		Author: tidy(p.Author, 100), Downloads: p.Downloads, Icon: s.icons.link(p.Icon), URL: p.URL, Categories: []string{}, UpdatedAt: p.Updated}
	for _, c := range p.Categories {
		if c = tidy(c, 40); c != "" && len(out.Categories) < 10 {
			out.Categories = append(out.Categories, c)
		}
	}
	if a, ok := t.installed(src.id(), p.ID); ok {
		out.InstalledID = a.ID
	}
	return out
}

func (s *Service) detail(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	t, err := s.open(ctx, r.PathValue("id"), api.PermFilesRead)
	if err != nil {
		return err
	}
	src, err := s.source(t, r.PathValue("source"))
	if err != nil {
		return err
	}
	pid := r.PathValue("pid")
	if !idRe.MatchString(pid) {
		return httpx.NotFound("Project")
	}
	p, err := src.project(ctx, pid)
	if err != nil {
		return s.explain(err, src, "")
	}
	list, err := src.versions(ctx, t.fit, p.ID, false)
	if err != nil {
		return s.explain(err, src, "")
	}
	out := api.AddonProjectDetail{AddonProject: s.show(t, src, p), Versions: []api.AddonVersion{}}
	for _, v := range shorten(list) {
		out.Versions = append(out.Versions, api.AddonVersion{ID: v.ID, Version: cmp(tidy(v.Name, 100), v.ID), Channel: v.Channel,
			GameVersions: append([]string{}, v.Games...), Compatible: v.Compatible, SizeBytes: v.Size, PublishedAt: v.Published})
	}
	return httpx.OK(w, out)
}

// shorten keeps the newest versions, but always some that fit this server: for
// an older game they can be far down.
func shorten(list []version) []version {
	if len(list) <= maxVersions {
		return list
	}
	fits := func(v version) bool { return v.Compatible }
	short := slices.Clone(list[:maxVersions])
	if slices.ContainsFunc(short, fits) {
		return short
	}
	rest := slices.DeleteFunc(slices.Clone(list[maxVersions:]), func(v version) bool { return !v.Compatible })
	n := min(len(rest), 10)
	return append(short[:maxVersions-n], rest[:n]...)
}
