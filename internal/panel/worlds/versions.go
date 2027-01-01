package worlds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/brand"
	"github.com/0xDxTz/gapura/internal/version"
)

const (
	vanilla = "minecraft-vanilla"
	paper   = "minecraft-paper"
)

// Java returns the oldest Java that the game and Paper support for a release,
// as the templates describe it. An older game may not start with a newer one.
func java(release string) string {
	switch {
	case compare(release, "26.1") >= 0:
		return "25"
	case compare(release, "1.20.5") >= 0:
		return "21"
	case compare(release, "1.17") >= 0:
		return "17"
	}
	return "8"
}

// catalog asks Mojang and PaperMC which servers there are, the same addresses
// as the install scripts.
type catalog struct {
	client http.Client
	mojang string
	paper  string
}

func newCatalog() *catalog {
	return &catalog{http.Client{Timeout: 10 * time.Second}, "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json",
		"https://fill.papermc.io/v3/projects/paper/versions/"}
}

var errMissing = errors.New("not found")

func (c *catalog) get(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", brand.Slug+"/"+version.Version+" (https://github.com/0xDxTz/gapura)")
	res, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out)
	case http.StatusNotFound:
		return errMissing
	}
	return errors.New(url + " answered " + res.Status)
}

// targets says which templates can take a world of this release. When nobody
// answers, the installation finds out.
func (c *catalog) targets(ctx context.Context, release string) []api.WorldTarget {
	out := []api.WorldTarget{{TemplateID: paper}, {TemplateID: vanilla}}
	var builds []struct{}
	if err := c.get(ctx, c.paper+release+"/builds?channel=STABLE", &builds); errors.Is(err, errMissing) || err == nil && len(builds) == 0 {
		out[0].Problem = fmt.Sprintf("There is no stable Paper for Minecraft %s. A newer version would convert the world for good. Take the template Vanilla, or wait for Paper.", release)
	} else if err != nil {
		slog.Warn("asking for the builds of Paper failed", "err", err)
	}
	var manifest struct {
		Versions []struct{ ID, Type string }
	}
	if err := c.get(ctx, c.mojang, &manifest); err != nil {
		slog.Warn("asking for the versions of Minecraft failed", "err", err)
	} else if !slices.ContainsFunc(manifest.Versions, func(v struct{ ID, Type string }) bool { return v.ID == release && v.Type == "release" }) {
		for i := range out {
			out[i].Problem = fmt.Sprintf("Mojang knows no Minecraft %s.", release)
		}
	}
	return out
}
