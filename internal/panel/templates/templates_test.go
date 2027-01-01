package templates

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/template"
)

const mine = `id: my-game
name: My game
game: My game
category: generic
description: A test.
version: 1
verified: true
evidence: joined
ports:
  - { name: game, protocol: udp, default: 7777 }
limits: { memory_mb: 512 }
install:
  script: |
    echo hi > run.sh
start: exec sh ./run.sh
stop: { signal: SIGINT, timeout_seconds: 10 }
`

const egg = `{
  "meta": {"version": "PTDL_v2"}, "name": "Echo Server", "author": "a@example.com", "description": "Echoes.",
  "docker_images": {"Debian": "ghcr.io/parkervcp/yolks:debian"}, "startup": "./echo -port {{SERVER_PORT}}",
  "config": {"files": "{}", "startup": "{\"done\": \"ready\"}", "logs": "{}", "stop": "^C"},
  "scripts": {"installation": {"script": "#!/bin/bash\ncd /mnt/server\ntouch echo\n", "container": "debian", "entrypoint": "bash"}},
  "variables": []
}`

type recorder []string

func (r *recorder) Record(_ context.Context, _ core.Actor, event string, _ *core.ServerRef, data map[string]any) {
	*r = append(*r, event+" "+data["template_id"].(string))
}

type fixture struct {
	*Service
	t   *testing.T
	mux *http.ServeMux
	rec *recorder
}

func setup(t *testing.T) fixture {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	rec := &recorder{}
	f := fixture{New(st, rec), t, http.NewServeMux(), rec}
	f.Routes(f.mux)
	return f
}

func (f fixture) call(admin bool, method, path string, body any, want int, out any) {
	f.t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, "/api/templates"+path, bytes.NewReader(b))
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, req.WithContext(core.WithActor(req.Context(), core.Actor{UserID: "u", Name: "u", Admin: admin})))
	if w.Code != want {
		f.t.Fatalf("%s %s = %d %s, want %d", method, path, w.Code, w.Body, want)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f fixture) list() map[string]api.TemplateSummary {
	f.t.Helper()
	var list []api.TemplateSummary
	f.call(false, "GET", "", nil, 200, &list)
	byID := map[string]api.TemplateSummary{}
	for _, t := range list {
		if _, dup := byID[t.ID]; dup {
			f.t.Fatalf("%s is listed twice", t.ID)
		}
		byID[t.ID] = t
	}
	return byID
}

func TestImportListDelete(t *testing.T) {
	f := setup(t)
	var res api.ImportTemplateResult
	f.call(true, "POST", "/import", api.ImportTemplateRequest{Content: mine, DryRun: true}, 200, &res)
	if res.Saved || res.Source != "gapura" || res.Template.ID != "my-game" || res.Warnings == nil || len(f.list()) != len(f.builtins()) {
		t.Fatalf("dry run: %+v", res)
	}
	f.call(true, "POST", "/import", api.ImportTemplateRequest{Content: mine}, 200, &res)
	if !res.Saved || res.Template.Verified || res.Template.Evidence != "" {
		t.Fatalf("import: %+v", res)
	}
	if again, err := template.Parse([]byte(res.YAML)); err != nil || again.Name != "My game" {
		t.Fatalf("the returned YAML does not parse: %v", err)
	}
	for _, q := range []string{
		"INSERT INTO users (id, username, email, password_hash, role, created_at) VALUES ('u','u','u','','user',0)",
		"INSERT INTO nodes (id, name, token_hash, public_host, port_start, port_end, created_at) VALUES ('n','n','','',1,2,0)",
		"INSERT INTO servers (id, emblem, name, owner_id, node_id, template_id, template, memory_mb, cpu_percent, disk_mb, created_at) VALUES ('s1','emblem01','S','u','n','my-game','{}',1,1,1,0)",
	} {
		if _, err := f.st.W.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	list := f.list()
	if s := list["my-game"]; s.Builtin || s.ServerCount != 1 || s.Limits.MemoryMB != 512 {
		t.Fatalf("summary %+v", s)
	}
	if s := list["generic"]; !s.Builtin || s.ServerCount != 0 {
		t.Fatalf("summary %+v", s)
	}

	f.call(true, "POST", "/import", api.ImportTemplateRequest{Content: strings.Replace(mine, "name: My game", "name: Better", 1), DryRun: true}, 200, &res)
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "replaces") {
		t.Fatalf("warnings %v", res.Warnings)
	}
	f.call(true, "POST", "/import", api.ImportTemplateRequest{Content: strings.Replace(mine, "name: My game", "name: Better", 1)}, 200, nil)
	var got template.Template
	f.call(false, "GET", "/my-game", nil, 200, &got)
	if got.Name != "Better" {
		t.Fatalf("got %q", got.Name)
	}

	f.call(true, "DELETE", "/my-game", nil, 204, nil) // although a server uses it
	f.call(true, "DELETE", "/my-game", nil, 404, nil)
	f.call(false, "GET", "/my-game", nil, 404, nil)
	if got := strings.Join(*f.rec, ","); got != "template.import my-game,template.import my-game,template.delete my-game" {
		t.Fatalf("events %s", got)
	}
}

func (f fixture) builtins() []template.Template {
	list, err := f.builtin()
	if err != nil {
		f.t.Fatal(err)
	}
	return list
}

func TestBuiltinsAreProtected(t *testing.T) {
	f := setup(t)
	shadow := strings.Replace(mine, "id: my-game", "id: generic", 1)
	var res api.ImportTemplateResult
	f.call(true, "POST", "/import", api.ImportTemplateRequest{Content: shadow, DryRun: true}, 200, &res)
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "built-in") {
		t.Fatalf("warnings %v", res.Warnings)
	}
	f.call(true, "POST", "/import", api.ImportTemplateRequest{Content: shadow}, 409, nil)
	f.call(true, "DELETE", "/generic", nil, 409, nil)
	// An update may bring a template whose id was imported before.
	if err := f.st.SaveTemplate(context.Background(), store.Template{ID: "generic", Body: shadow}); err != nil {
		t.Fatal(err)
	}
	if s := f.list()["generic"]; !s.Builtin {
		t.Fatal("an imported template shadows a built-in one")
	}
}

func TestWritesNeedAdmin(t *testing.T) {
	f := setup(t)
	f.call(false, "POST", "/import", api.ImportTemplateRequest{Content: mine}, 403, nil)
	f.call(false, "DELETE", "/generic", nil, 403, nil)
}

func TestInvalidContent(t *testing.T) {
	f := setup(t)
	for _, c := range []string{"", "id: x", "{", "[]", `{"meta": 3}`, mine + "\nunknown: 1"} {
		var e api.Error
		f.call(true, "POST", "/import", api.ImportTemplateRequest{Content: c}, 400, &e)
		if e.Fields["content"] == "" {
			t.Errorf("%q: %+v", c, e)
		}
	}
}

func TestStoredTemplateThatNoLongerParses(t *testing.T) {
	f := setup(t)
	if err := f.st.SaveTemplate(context.Background(), store.Template{ID: "old", Body: "id: old"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.list()["old"]; !ok {
		t.Fatal("not listed, so it could never be removed")
	}
	f.call(false, "GET", "/old", nil, 409, nil)
	f.call(true, "DELETE", "/old", nil, 204, nil)
}

func TestImportEgg(t *testing.T) {
	f := setup(t)
	var res api.ImportTemplateResult
	f.call(true, "POST", "/import", api.ImportTemplateRequest{Content: egg}, 200, &res)
	if res.Source != "pterodactyl" || !res.Saved || res.Template.Name != "Echo Server" {
		t.Fatalf("result %+v", res)
	}
	if _, err := f.Get(context.Background(), res.Template.ID); err != nil {
		t.Fatal(err)
	}
}
