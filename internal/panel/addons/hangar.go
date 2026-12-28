package addons

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/brand"
	ver "github.com/0xDxTz/game-panel/internal/version"
)

// hangarPage is the most the API gives at once.
const hangarPage = 25

// hangar implements source with https://hangar.papermc.io/api-docs (v1).
// PaperMC asks for a User-Agent with a contact.
type hangar struct{ client }

func newHangar() *hangar {
	return &hangar{client{
		title: "Hangar", base: "https://hangar.papermc.io/api/v1", http: newHTTPClient("hangar.papermc.io"),
		agent: brand.Slug + "/" + ver.Version + " (" + brand.RepoURL + ")",
	}}
}

func (*hangar) id() string      { return "hangar" }
func (h *hangar) title() string { return h.client.title }

type hangarProject struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Namespace struct {
		Owner string `json:"owner"`
		Slug  string `json:"slug"`
	} `json:"namespace"`
	Stats struct {
		Downloads int `json:"downloads"`
	} `json:"stats"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	LastUpdated time.Time `json:"lastUpdated"`
	AvatarURL   string    `json:"avatarUrl"`
}

func (p hangarProject) convert() project {
	return project{
		ID: strconv.FormatInt(p.ID, 10), Slug: p.Namespace.Slug, Name: p.Name, Summary: p.Description, Author: p.Namespace.Owner,
		Icon: p.AvatarURL, URL: "https://hangar.papermc.io/" + url.PathEscape(p.Namespace.Owner) + "/" + url.PathEscape(p.Namespace.Slug),
		Downloads: p.Stats.Downloads, Categories: []string{strings.ReplaceAll(p.Category, "_", " ")}, Updated: p.LastUpdated,
	}
}

func (h *hangar) search(ctx context.Context, f fit, query, sort string, offset, limit int) ([]project, int, error) {
	q := url.Values{"platform": {f.Hangar}, "offset": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(limit)}}
	if query != "" {
		q.Set("query", query)
	}
	if f.Game != "" {
		q.Set("version", f.Game)
	}
	if s := map[string]string{"downloads": "-downloads", "updated": "-updated", "newest": "-newest"}[sort]; s != "" {
		q.Set("sort", s)
	}
	var res struct {
		Pagination struct {
			Count int `json:"count"`
		} `json:"pagination"`
		Result []hangarProject `json:"result"`
	}
	if err := h.call(ctx, "/projects?"+q.Encode(), nil, &res, searchTTL); err != nil {
		return nil, 0, err
	}
	list := make([]project, 0, len(res.Result))
	for _, p := range res.Result {
		list = append(list, p.convert())
	}
	return list, res.Pagination.Count, nil
}

func (h *hangar) project(ctx context.Context, id string) (project, error) {
	var p hangarProject
	if err := h.call(ctx, "/projects/"+url.PathEscape(id), nil, &p, projectTTL); err != nil {
		return project{}, err
	}
	return p.convert(), nil
}

type hangarVersion struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"projectId"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	Channel   struct {
		Name string `json:"name"`
	} `json:"channel"`
	Downloads map[string]struct {
		FileInfo struct {
			Name       string `json:"name"`
			SizeBytes  int64  `json:"sizeBytes"`
			SHA256Hash string `json:"sha256Hash"`
		} `json:"fileInfo"`
		ExternalURL string `json:"externalUrl"`
		DownloadURL string `json:"downloadUrl"`
	} `json:"downloads"`
	PluginDependencies map[string][]struct {
		Name        string `json:"name"`
		ProjectID   *int64 `json:"projectId"`
		Required    bool   `json:"required"`
		ExternalURL string `json:"externalUrl"`
	} `json:"pluginDependencies"`
	PlatformDependencies map[string][]string `json:"platformDependencies"`
}

// Authors name their channels freely; only "Release" exists everywhere.
func hangarChannel(name string) string {
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(strings.ToLower(name), w) })
	}
	switch {
	case has("alpha", "snapshot", "dev", "nightly", "experimental", "canary", "unstable"):
		return "alpha"
	case has("beta", "pre", "rc", "test", "candidate"):
		return "beta"
	}
	return "release"
}

func (f fit) hangar(v hangarVersion) version {
	games, here := v.PlatformDependencies[f.Hangar]
	d := v.Downloads[f.Hangar]
	out := version{
		ID: strconv.FormatInt(v.ID, 10), ProjectID: strconv.FormatInt(v.ProjectID, 10), Name: v.Name, Channel: hangarChannel(v.Channel.Name),
		Published: v.CreatedAt, Games: games, Compatible: here && slices.Contains(games, f.Game),
		File: jarName(d.FileInfo.Name), URL: d.DownloadURL, External: d.ExternalURL, Size: d.FileInfo.SizeBytes, SHA256: d.FileInfo.SHA256Hash,
	}
	for _, p := range v.PluginDependencies[f.Hangar] {
		if !p.Required {
			continue
		}
		n := need{Name: p.Name, URL: p.ExternalURL}
		if p.ProjectID != nil && p.ExternalURL == "" {
			n.ProjectID = strconv.FormatInt(*p.ProjectID, 10)
		}
		out.Needs = append(out.Needs, n)
	}
	return out
}

func (h *hangar) versions(ctx context.Context, f fit, projectID string, compatible bool) ([]version, error) {
	q := url.Values{"platform": {f.Hangar}, "limit": {strconv.Itoa(hangarPage)}}
	if compatible && f.Game != "" {
		q.Set("platformVersion", f.Game)
	}
	get := func() ([]version, error) {
		var res struct {
			Result []hangarVersion `json:"result"`
		}
		if err := h.call(ctx, "/projects/"+url.PathEscape(projectID)+"/versions?"+q.Encode(), nil, &res, projectTTL); err != nil {
			return nil, err
		}
		var list []version
		for _, v := range res.Result {
			if c := f.hangar(v); c.Compatible || !compatible {
				list = append(list, c)
			}
		}
		return list, nil
	}
	list, err := get()
	if err != nil {
		return nil, err
	}
	// Projects with a build for every commit have their releases far down.
	if !slices.ContainsFunc(list, func(v version) bool { return v.Channel == "release" }) {
		q.Set("channel", "Release")
		more, err := get()
		if err != nil && !errors.Is(err, errNotFound) {
			return nil, err
		}
		list = append(list, more...)
	}
	slices.SortStableFunc(list, func(a, b version) int { return b.Published.Compare(a.Published) })
	return list, nil
}

func (h *hangar) version(ctx context.Context, f fit, projectID, id string) (version, error) {
	var v hangarVersion
	if err := h.call(ctx, "/projects/"+url.PathEscape(projectID)+"/versions/"+url.PathEscape(id), nil, &v, projectTTL); err != nil {
		return version{}, err
	}
	if strconv.FormatInt(v.ProjectID, 10) != projectID {
		return version{}, errNotFound
	}
	return f.hangar(v), nil
}
