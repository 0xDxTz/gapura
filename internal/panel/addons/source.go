package addons

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/template"
)

// fit is what an add-on has to match on one server.
type fit struct {
	template.Addons
	Game string // version of the game, or of the proxy; "" = unknown
}

// proxy servers have versions of their own, which only Hangar knows about;
// Modrinth lists the Minecraft versions that players may use.
func (f fit) proxy() bool {
	return slices.ContainsFunc(f.Loaders, func(l string) bool {
		return l == "velocity" || l == "waterfall" || l == "bungeecord"
	})
}

type project struct {
	ID, Slug, Name, Summary, Author string
	Icon                            string // address at the source
	URL                             string
	Downloads                       int
	Categories                      []string
	Updated                         time.Time
}

type version struct {
	ID, ProjectID, Name string
	Channel             string // release|beta|alpha
	Published           time.Time
	Games               []string
	Loaders             []string
	Compatible          bool
	Needs               []need
	Conflicts           []string // project ids

	// The file for this server. External is set instead when the author keeps it elsewhere.
	File           string
	URL            string
	External       string
	Size           int64
	SHA512, SHA256 string
}

// need is a required dependency. Without a project it is not at the source.
type need struct{ ProjectID, Name, URL string }

type source interface {
	id() string
	title() string
	// search returns one page and the number of all results.
	search(ctx context.Context, f fit, query, sort string, offset, limit int) ([]project, int, error)
	project(ctx context.Context, id string) (project, error)
	// versions lists the newest first; with compatible, only those for f.
	versions(ctx context.Context, f fit, projectID string, compatible bool) ([]version, error)
	version(ctx context.Context, f fit, projectID, id string) (version, error)
}

// ids of projects and versions go into addresses at the source.
var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._+()\[\] -]+`)

// jarName turns the name a source gives into one that is safe on every file
// system and in every shell, or "" when it is not a .jar at all.
func jarName(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	if !strings.EqualFold(path.Ext(name), ".jar") {
		return ""
	}
	name = strings.Trim(unsafeName.ReplaceAllString(name[:len(name)-4], "_"), " .-")
	if len(name) > 120 {
		name = name[:120]
	}
	if strings.Trim(name, "_") == "" {
		return ""
	}
	return name + ".jar"
}

// channels that somebody who has a version of channel c wants to hear about.
func channels(c string) []string {
	switch c {
	case "alpha":
		return []string{"release", "beta", "alpha"}
	case "beta":
		return []string{"release", "beta"}
	}
	return []string{"release"}
}

// newest picks from compatible versions, newest first: a release if there is
// one. Projects often publish one file per loader within minutes, so among the
// versions of one day the best loader wins.
func newest(f fit, list []version, allowed []string) (version, bool) {
	list = slices.DeleteFunc(slices.Clone(list), func(v version) bool { return !v.Compatible || !slices.Contains(allowed, v.Channel) })
	if len(list) == 0 {
		return version{}, false
	}
	best := list[0]
	for _, v := range list[1:] {
		if best.Published.Sub(v.Published) < 24*time.Hour && rank(f, v) < rank(f, best) {
			best = v
		}
	}
	return best, true
}

func rank(f fit, v version) int {
	for i, l := range f.Loaders {
		if slices.Contains(v.Loaders, l) {
			return i
		}
	}
	return len(f.Loaders)
}
