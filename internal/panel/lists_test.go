package panel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/template"
)

// The generated TypeScript says T[] and Record<…>, so a null there breaks the UI.
func TestListsAreNeverNull(t *testing.T) {
	e := start(t, true)
	get := func(path string, as any) {
		t.Helper()
		res := e.admin.send("GET", path, nil)
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, res.StatusCode, b)
		}
		noNulls(t, "GET "+path, b, reflect.TypeOf(as))
	}
	everywhere := func() {
		t.Helper()
		get("/api/bootstrap", api.Bootstrap{})
		get("/api/account", api.User{})
		get("/api/account/sessions", []api.Session{})
		get("/api/account/keys", []api.APIKey{})
		get("/api/overview", api.Overview{})
		get("/api/users", []api.User{})
		get("/api/nodes", []api.Node{})
		get("/api/placements", []api.Node{})
		get("/api/activity", api.Page[api.Activity]{})
		get("/api/webhooks", []api.Webhook{})
		get("/api/database-hosts", []api.DatabaseHost{})
		get("/api/templates", []api.TemplateSummary{})
		get("/api/servers?all=1", []api.Server{})
	}
	everywhere()
	var templates []api.TemplateSummary
	e.admin.must(200, "GET", "/api/templates", nil, &templates)
	for _, s := range templates {
		get("/api/templates/"+s.ID, template.Template{})
	}

	// An egg-like template that leaves out every optional list.
	const bare = "id: bare\nname: Bare\ngame: Test\ncategory: generic\ndescription: Bare.\nversion: 1\n" +
		"ports: [{ name: game, protocol: tcp, default: 27016 }]\nlimits: { memory_mb: 128 }\ninstall: { script: \"true\" }\n" +
		"start: exec sleep 1000\nstop: { signal: SIGTERM }\n"
	post := func(status int, path string, body, as any) []byte {
		t.Helper()
		res := e.admin.send("POST", path, body)
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != status {
			t.Fatalf("POST %s: %d %s", path, res.StatusCode, b)
		}
		noNulls(t, "POST "+path, b, reflect.TypeOf(as))
		return b
	}
	post(200, "/api/templates/import", api.ImportTemplateRequest{Content: bare}, api.ImportTemplateResult{})
	req := generic("s")
	req.TemplateID, req.Variables = "bare", nil
	var d api.ServerDetail
	if err := json.Unmarshal(post(201, "/api/servers", req, api.ServerDetail{}), &d); err != nil {
		t.Fatal(err)
	}
	e.eventually("installed", func() bool { return e.state(d.ID) == "offline" })
	path := "/api/servers/" + d.ID
	server := func() {
		t.Helper()
		get(path, api.ServerDetail{})
		get(path+"/members", []api.Member{})
		get(path+"/backups", []api.Backup{})
		get(path+"/schedules", []api.Schedule{})
		get(path+"/databases", api.DatabaseList{})
		get(path+"/activity", api.Page[api.Activity]{})
		get(path+"/files?path=/", api.FileList{})
	}
	server()
	_, u := e.user("ayu", api.Quota{})
	post(201, path+"/members", api.SaveMemberRequest{Login: "ayu"}, api.Member{}) // permissions left out
	post(201, path+"/backups", api.CreateBackupRequest{}, api.Backup{})
	post(201, path+"/schedules", map[string]any{"name": "n", "cron": "0 4 * * *", "timezone": "UTC",
		"steps": []api.ScheduleStep{{Action: "power", Payload: "stop"}}}, api.Schedule{})
	post(201, "/api/webhooks", map[string]any{"name": "w", "url": "https://example.com/x", "format": "json", "events": []string{"*"}}, api.CreatedWebhook{})
	post(201, "/api/nodes", api.CreateNodeRequest{Name: "second", PublicHost: "example.com"}, api.NodeJoin{})
	server()
	get("/api/users/"+u.ID, api.User{})
	everywhere()
}

func noNulls(t *testing.T, at string, body []byte, typ reflect.Type) {
	t.Helper()
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("%s: %v", at, err)
	}
	walkNulls(t, at, v, typ)
}

func walkNulls(t *testing.T, at string, v any, typ reflect.Type) {
	t.Helper()
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	switch typ.Kind() {
	case reflect.Slice, reflect.Map:
		if v == nil {
			t.Errorf("%s is null", at)
		}
		if list, ok := v.([]any); ok {
			for i, x := range list {
				walkNulls(t, fmt.Sprintf("%s[%d]", at, i), x, typ.Elem())
			}
		}
		if m, ok := v.(map[string]any); ok && typ.Kind() == reflect.Map {
			for k, x := range m {
				walkNulls(t, at+"."+k, x, typ.Elem())
			}
		}
	case reflect.Struct:
		m, ok := v.(map[string]any)
		if !ok {
			return // e.g. a time
		}
		for i := range typ.NumField() {
			f := typ.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if f.Anonymous && name == "" {
				walkNulls(t, at, v, f.Type)
			} else if x, sent := m[name]; sent {
				walkNulls(t, at+"."+name, x, f.Type)
			}
		}
	}
}
