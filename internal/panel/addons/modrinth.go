package addons

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/brand"
	ver "github.com/0xDxTz/game-panel/internal/version"
)

// modrinth implements source with https://docs.modrinth.com/api/ (v2). The
// limit is 300 requests a minute; a User-Agent that names the program is
// required, a contact is not.
type modrinth struct{ client }

func newModrinth() *modrinth {
	return &modrinth{client{
		title: "Modrinth", base: "https://api.modrinth.com/v2", http: newHTTPClient("api.modrinth.com"),
		agent: brand.Slug + "/" + ver.Version,
	}}
}

func (*modrinth) id() string      { return "modrinth" }
func (m *modrinth) title() string { return m.client.title }

func jsonList(list ...string) string {
	b, _ := json.Marshal(list) // strings always encode
	return string(b)
}

func (f fit) modrinthGame() string {
	if f.proxy() {
		return ""
	}
	return f.Game
}

func (m *modrinth) search(ctx context.Context, f fit, query, sort string, offset, limit int) ([]project, int, error) {
	var facets [][]string
	loaders := []string{}
	for _, l := range f.Loaders {
		loaders = append(loaders, "categories:"+l)
	}
	facets = append(facets, loaders)
	if g := f.modrinthGame(); g != "" {
		facets = append(facets, []string{"versions:" + g})
	}
	if f.Kind == "mod" { // shaders and minimaps do nothing on a server
		facets = append(facets, []string{"server_side:required", "server_side:optional"})
	}
	b, err := json.Marshal(facets)
	if err != nil {
		return nil, 0, err
	}
	index := map[string]string{"downloads": "downloads", "updated": "updated", "newest": "newest"}[sort]
	if index == "" {
		index = "relevance"
	}
	q := url.Values{"query": {query}, "facets": {string(b)}, "index": {index}, "offset": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(limit)}}
	var res struct {
		Hits []struct {
			ProjectID         string    `json:"project_id"`
			Slug              string    `json:"slug"`
			Title             string    `json:"title"`
			Description       string    `json:"description"`
			Author            string    `json:"author"`
			DisplayCategories []string  `json:"display_categories"`
			Downloads         int       `json:"downloads"`
			IconURL           string    `json:"icon_url"`
			DateModified      time.Time `json:"date_modified"`
		} `json:"hits"`
		Total int `json:"total_hits"`
	}
	if err := m.call(ctx, "/search?"+q.Encode(), nil, &res, searchTTL); err != nil {
		return nil, 0, err
	}
	list := make([]project, 0, len(res.Hits))
	for _, h := range res.Hits {
		if !idRe.MatchString(h.ProjectID) {
			continue
		}
		list = append(list, project{ID: h.ProjectID, Slug: h.Slug, Name: h.Title, Summary: h.Description, Author: h.Author, Icon: h.IconURL,
			URL: m.page(h.ProjectID, h.Slug), Downloads: h.Downloads, Categories: topics(h.DisplayCategories), Updated: h.DateModified})
	}
	return list, res.Total, nil
}

func (m *modrinth) page(id, slug string) string {
	if slug == "" {
		slug = id
	}
	return "https://modrinth.com/project/" + url.PathEscape(slug)
}

// topics leaves out the loaders, which Modrinth files under categories too.
func topics(categories []string) []string {
	loaders := []string{"bukkit", "bungeecord", "fabric", "folia", "forge", "liteloader", "neoforge", "paper", "purpur", "quilt", "spigot", "sponge", "velocity", "waterfall"}
	return slices.DeleteFunc(slices.Clone(categories), func(c string) bool { return slices.Contains(loaders, c) })
}

type modrinthProject struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Categories  []string  `json:"categories"`
	Downloads   int       `json:"downloads"`
	IconURL     string    `json:"icon_url"`
	Updated     time.Time `json:"updated"`
}

func (m *modrinth) convert(p modrinthProject) project {
	return project{ID: p.ID, Slug: p.Slug, Name: p.Title, Summary: p.Description, Icon: p.IconURL, URL: m.page(p.ID, p.Slug),
		Downloads: p.Downloads, Categories: topics(p.Categories), Updated: p.Updated}
}

func (m *modrinth) project(ctx context.Context, id string) (project, error) {
	var p modrinthProject
	if err := m.call(ctx, "/project/"+url.PathEscape(id), nil, &p, projectTTL); err != nil {
		return project{}, err
	}
	out := m.convert(p)
	var team []struct {
		Role string `json:"role"`
		User struct {
			Username string `json:"username"`
		} `json:"user"`
	}
	// Only for show, so an error here does not matter.
	if m.call(ctx, "/project/"+url.PathEscape(id)+"/members", nil, &team, projectTTL) == nil && len(team) > 0 {
		out.Author = team[0].User.Username
		for _, t := range team {
			if strings.EqualFold(t.Role, "owner") {
				out.Author = t.User.Username
			}
		}
	}
	return out, nil
}

type modrinthVersion struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"project_id"`
	VersionNumber string    `json:"version_number"`
	VersionType   string    `json:"version_type"`
	Published     time.Time `json:"date_published"`
	GameVersions  []string  `json:"game_versions"`
	Loaders       []string  `json:"loaders"`
	Files         []struct {
		URL      string `json:"url"`
		Filename string `json:"filename"`
		Primary  bool   `json:"primary"`
		Size     int64  `json:"size"`
		Hashes   struct {
			SHA512 string `json:"sha512"`
		} `json:"hashes"`
	} `json:"files"`
	Dependencies []struct {
		VersionID string `json:"version_id"`
		ProjectID string `json:"project_id"`
		FileName  string `json:"file_name"`
		Type      string `json:"dependency_type"`
	} `json:"dependencies"`
}

func (f fit) modrinth(v modrinthVersion) version {
	out := version{ID: v.ID, ProjectID: v.ProjectID, Name: v.VersionNumber, Channel: v.VersionType, Published: v.Published, Games: v.GameVersions, Loaders: v.Loaders}
	if out.Channel != "release" && out.Channel != "beta" {
		out.Channel = "alpha"
	}
	fits := slices.ContainsFunc(v.Loaders, func(l string) bool { return slices.Contains(f.Loaders, l) })
	out.Compatible = fits && (f.proxy() || slices.Contains(v.GameVersions, f.Game))
	for i, file := range v.Files {
		if name := jarName(file.Filename); name != "" && (out.File == "" || file.Primary) {
			out.File, out.URL, out.Size, out.SHA512 = name, v.Files[i].URL, file.Size, file.Hashes.SHA512
		}
	}
	for _, d := range v.Dependencies {
		switch d.Type {
		case "required":
			out.Needs = append(out.Needs, need{ProjectID: d.ProjectID, Name: d.FileName})
		case "incompatible":
			out.Conflicts = append(out.Conflicts, d.ProjectID)
		}
	}
	return out
}

func (m *modrinth) versions(ctx context.Context, f fit, projectID string, compatible bool) ([]version, error) {
	q := url.Values{"include_changelog": {"false"}, "loaders": {jsonList(f.Loaders...)}}
	if g := f.modrinthGame(); compatible && g != "" {
		q.Set("game_versions", jsonList(g))
	}
	var res []modrinthVersion
	if err := m.call(ctx, "/project/"+url.PathEscape(projectID)+"/version?"+q.Encode(), nil, &res, projectTTL); err != nil {
		return nil, err
	}
	list := make([]version, 0, len(res))
	for _, v := range res {
		if c := f.modrinth(v); c.Compatible || !compatible {
			list = append(list, c)
		}
	}
	slices.SortStableFunc(list, func(a, b version) int { return b.Published.Compare(a.Published) })
	return list, nil
}

func (m *modrinth) version(ctx context.Context, f fit, projectID, id string) (version, error) {
	var v modrinthVersion
	if err := m.call(ctx, "/version/"+url.PathEscape(id), nil, &v, projectTTL); err != nil {
		return version{}, err
	}
	if v.ProjectID != projectID {
		return version{}, errNotFound
	}
	return f.modrinth(v), nil
}

// updates asks for the newest fitting versions of many files in one request,
// by the SHA-512 sum of the installed file.
func (m *modrinth) updates(ctx context.Context, f fit, sums, channels []string) (map[string]version, error) {
	in := map[string]any{"hashes": sums, "algorithm": "sha512", "loaders": f.Loaders, "version_types": channels}
	if g := f.modrinthGame(); g != "" {
		in["game_versions"] = []string{g}
	}
	var res map[string]modrinthVersion
	if err := m.call(ctx, "/version_files/update", in, &res, projectTTL); err != nil {
		return nil, err
	}
	out := map[string]version{}
	for sum, v := range res {
		out[sum] = f.modrinth(v)
	}
	return out, nil
}

// identify tells which versions files belong to, by their SHA-512 sum.
func (m *modrinth) identify(ctx context.Context, f fit, sums []string) (map[string]version, map[string]project, error) {
	var found map[string]modrinthVersion
	if err := m.call(ctx, "/version_files", map[string]any{"hashes": sums, "algorithm": "sha512"}, &found, projectTTL); err != nil {
		return nil, nil, err
	}
	if len(found) == 0 {
		return nil, nil, nil
	}
	versions, ids := map[string]version{}, []string{}
	for sum, v := range found {
		versions[sum] = f.modrinth(v)
		ids = append(ids, v.ProjectID)
	}
	slices.Sort(ids) // for the cache
	var list []modrinthProject
	if err := m.call(ctx, "/projects?"+url.Values{"ids": {jsonList(slices.Compact(ids)...)}}.Encode(), nil, &list, projectTTL); err != nil {
		return nil, nil, err
	}
	projects := map[string]project{}
	for _, p := range list {
		projects[p.ID] = m.convert(p)
	}
	return versions, projects, nil
}
