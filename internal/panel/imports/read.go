package imports

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// The three panels share most of their API because they share an ancestor:
//
//	Pterodactyl 1.x  eggs live in nests; what an egg inherits comes as "config" and "script"
//	Pterodactyl 2.x  no nests; an empty "relationships" is [] and not {}
//	Pelican          no nests; inherited values are filled in; an archive can be named
//
// Read from the sources of 1.15.3, 2.0.0 and 1.0.1.
type flavour struct {
	Panel   string `json:"panel"`   // pterodactyl|pelican
	Version string `json:"version"` // main version, as far as the API tells
}

func (f flavour) nests() bool { return f.Panel == "pterodactyl" && f.Version == "1" }

type item[T any] struct {
	Object     string `json:"object"` // "null_resource": the key may not read this
	Attributes T      `json:"attributes"`
}

type list[T any] struct {
	Object string    `json:"object"`
	Data   []item[T] `json:"data"`
	Meta   struct {
		Pagination struct {
			CurrentPage int `json:"current_page"`
			TotalPages  int `json:"total_pages"`
		} `json:"pagination"`
	} `json:"meta"`
}

type remoteUser struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Admin    bool   `json:"root_admin"`
}

type remoteNode struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	FQDN string `json:"fqdn"`
}

type remoteServer struct {
	ID          int    `json:"id"`
	UUID        string `json:"uuid"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"` // null = fine
	Suspended   bool   `json:"suspended"`
	Limits      struct {
		Memory int `json:"memory"`
		Disk   int `json:"disk"`
		CPU    int `json:"cpu"`
	} `json:"limits"`
	User       int `json:"user"`
	Node       int `json:"node"`
	Allocation int `json:"allocation"`
	Nest       int `json:"nest"`
	Egg        int `json:"egg"`
	Container  struct {
		Startup     string      `json:"startup_command"`
		Image       string      `json:"image"`
		Environment environment `json:"environment"`
	} `json:"container"`
	Relationships serverRelations `json:"relationships"`
}

type serverRelations struct {
	Allocations list[struct {
		ID   int `json:"id"`
		Port int `json:"port"`
	}] `json:"allocations"`
	Subusers  list[struct{}] `json:"subusers"`
	Databases list[struct{}] `json:"databases"`
}

// UnmarshalJSON copes with PHP, where an empty object is an empty list.
func (r *serverRelations) UnmarshalJSON(b []byte) error {
	type plain serverRelations
	if len(b) == 0 || b[0] != '{' {
		return nil
	}
	return json.Unmarshal(b, (*plain)(r))
}

// environment takes any scalar: numbers and null appear among the values.
type environment map[string]string

func (e *environment) UnmarshalJSON(b []byte) error {
	*e = environment{}
	if len(b) == 0 || b[0] != '{' {
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	for k, v := range raw {
		var s string
		switch {
		case string(v) == "null", v[0] == '{', v[0] == '[':
		case json.Unmarshal(v, &s) == nil:
			(*e)[k] = s
		default:
			(*e)[k] = string(v)
		}
	}
	return nil
}

// remoteEgg keeps most of an egg as it came; template.ImportEgg reads it.
type remoteEgg struct {
	ID           int             `json:"id"`
	Name         string          `json:"name"`
	Author       string          `json:"author"`
	Description  string          `json:"description"`
	Features     json.RawMessage `json:"features"`
	Tags         json.RawMessage `json:"tags"`
	Image        string          `json:"docker_image"`
	DockerImages json.RawMessage `json:"docker_images"`
	Startup      string          `json:"startup"`
	Commands     json.RawMessage `json:"startup_commands"`
	Config       eggConfig       `json:"config"`
	Script       eggScript       `json:"script"`

	Relationships json.RawMessage `json:"relationships"`
}

type eggConfig struct {
	Files   json.RawMessage `json:"files,omitempty"`
	Startup json.RawMessage `json:"startup,omitempty"`
	Stop    string          `json:"stop"`
}

type eggScript struct {
	Install string `json:"install"`
}

// file writes the egg the way the panels export it. startup replaces the egg's
// own command unless it is empty.
func (e remoteEgg) file(startup string) ([]byte, error) {
	config, script := e.Config, e.Script
	variables := []json.RawMessage{}
	var rel struct {
		Config    item[*eggConfig]      `json:"config"`
		Script    item[*eggScript]      `json:"script"`
		Variables list[json.RawMessage] `json:"variables"`
	}
	if b := bytes.TrimSpace(e.Relationships); len(b) > 0 && b[0] == '{' {
		if err := json.Unmarshal(b, &rel); err != nil {
			return nil, fmt.Errorf("its parts cannot be read: %w", err)
		}
	}
	// What an egg inherits from another one.
	if c := rel.Config.Attributes; c != nil {
		config = *c
	}
	if s := rel.Script.Attributes; s != nil {
		script = *s
	}
	for _, v := range rel.Variables.Data {
		variables = append(variables, v.Attributes)
	}
	images := e.DockerImages
	if b := bytes.TrimSpace(images); (len(b) == 0 || b[0] != '{') && e.Image != "" {
		images, _ = json.Marshal(map[string]string{e.Image: e.Image})
	}
	if startup == "" {
		startup = e.Startup
	}
	out := map[string]any{
		"meta": map[string]string{"version": "PTDL_v2"}, "name": e.Name, "author": e.Author, "description": e.Description,
		"startup": startup, "config": config, "variables": variables,
		"scripts": map[string]any{"installation": map[string]string{"script": script.Install}},
	}
	for k, v := range map[string]json.RawMessage{"features": e.Features, "tags": e.Tags, "docker_images": images, "startup_commands": e.Commands} {
		if len(v) > 0 {
			out[k] = v
		}
	}
	return json.Marshal(out)
}

// maxPages is far beyond any real panel; it ends a loop that a broken one starts.
const maxPages = 2000

func pages[T any](ctx context.Context, r *remote, path string) ([]T, error) {
	all := []T{}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	for page := 1; ; page++ {
		var l list[T]
		if err := r.call(ctx, http.MethodGet, application, fmt.Sprintf("%s%sper_page=100&page=%d", path, sep, page), nil, &l); err != nil {
			return nil, err
		}
		for _, d := range l.Data {
			all = append(all, d.Attributes)
		}
		// A list without paging has no such block.
		if len(l.Data) == 0 || page >= l.Meta.Pagination.TotalPages || page == maxPages {
			return all, nil
		}
	}
}

// exists asks for an address that only some panels have. A key that may not
// read it still tells that it is there.
func exists(ctx context.Context, r *remote, path string) (bool, error) {
	err := r.call(ctx, http.MethodGet, application, path+"?per_page=1", nil, nil)
	switch status(err) {
	case http.StatusNotFound:
		return false, nil
	case http.StatusForbidden:
		return true, nil
	}
	return err == nil, err
}

func detect(ctx context.Context, r *remote) (flavour, error) {
	if yes, err := exists(ctx, r, "nests"); err != nil {
		return flavour{}, err
	} else if yes {
		return flavour{"pterodactyl", "1"}, nil
	}
	if yes, err := exists(ctx, r, "roles"); err != nil {
		return flavour{}, err
	} else if yes {
		return flavour{"pelican", "1"}, nil
	}
	return flavour{"pterodactyl", "2"}, nil
}

func readEgg(ctx context.Context, r *remote, f flavour, nest, id int) (remoteEgg, error) {
	path := "eggs/" + strconv.Itoa(id)
	if f.nests() {
		path = "nests/" + strconv.Itoa(nest) + "/" + path
	}
	var e item[remoteEgg]
	err := r.call(ctx, http.MethodGet, application, path+"?include=config,script,variables", nil, &e)
	return e.Attributes, err
}

// ---------- client API, one server ----------

func onServer(uuid, path string) string { return "servers/" + url.PathEscape(uuid) + "/" + path }

// checkClientKey makes sure that the key can see everybody's servers.
func checkClientKey(ctx context.Context, r *remote) error {
	var me item[struct {
		Username string `json:"username"`
		Admin    bool   `json:"admin"`
	}]
	if err := r.call(ctx, http.MethodGet, clientAPI, "account", nil, &me); err != nil {
		return err
	}
	if !me.Attributes.Admin {
		return &remoteError{http.StatusForbidden, fmt.Sprintf("The client key belongs to %s, who is not an administrator of the old panel. Create it as an administrator.", clip(me.Attributes.Username, 64))}
	}
	return nil
}

func isRunning(ctx context.Context, r *remote, uuid string) (bool, error) {
	var stats item[struct {
		State string `json:"current_state"`
	}]
	err := r.call(ctx, http.MethodGet, clientAPI, onServer(uuid, "resources"), nil, &stats)
	return stats.Attributes.State == "running" || stats.Attributes.State == "starting", err
}

func countSchedules(ctx context.Context, r *remote, uuid string) (int, error) {
	var l list[struct{}]
	err := r.call(ctx, http.MethodGet, clientAPI, onServer(uuid, "schedules"), nil, &l)
	return len(l.Data), err
}

// eulaAccepted looks whether somebody accepted the Minecraft EULA there.
func eulaAccepted(ctx context.Context, r *remote, uuid string) (bool, error) {
	b, err := r.raw(ctx, http.MethodGet, clientAPI, onServer(uuid, "files/contents?file=%2Feula.txt"), nil, apiTimeout)
	if s := status(err); s >= 400 && s != http.StatusUnauthorized && s != http.StatusTooManyRequests {
		return false, nil // no such file, or none that can be read
	}
	for line := range strings.Lines(string(b)) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		if strings.TrimSpace(key) == "eula" {
			return strings.EqualFold(strings.TrimSpace(value), "true"), err
		}
	}
	return false, err
}
