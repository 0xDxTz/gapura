// Package templates serves the template catalog: the built-in one plus what
// admins imported.
package templates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/template"
)

type Service struct {
	st      *store.Store
	rec     core.Recorder
	builtin func() ([]template.Template, error) // parsed once
}

func New(st *store.Store, rec core.Recorder) *Service {
	return &Service{st: st, rec: rec, builtin: sync.OnceValues(template.Catalog)}
}

func (s *Service) findBuiltin(id string) (template.Template, bool, error) {
	list, err := s.builtin()
	for _, t := range list {
		if t.ID == id {
			return t, true, err
		}
	}
	return template.Template{}, false, err
}

// Builtin returns a template that comes with this version of the panel.
func (s *Service) Builtin(id string) (template.Template, bool) {
	t, ok, _ := s.findBuiltin(id) // nothing starts with a broken catalog
	return t, ok
}

// Get returns a template by id. A built-in one wins over an imported one of
// the same id, which can only exist when an update brought it.
func (s *Service) Get(ctx context.Context, id string) (template.Template, error) {
	t, ok, err := s.findBuiltin(id)
	if ok || err != nil {
		return t, err
	}
	row, err := s.st.GetTemplate(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return t, httpx.NotFound("Template")
	} else if err != nil {
		return t, err
	}
	if t, err = template.Parse([]byte(row.Body)); err != nil {
		slog.Error("stored template is not valid", "template", id, "err", err)
		return t, httpx.Conflict("The template %q does not work with this version of the panel. Import it again.", id)
	}
	return t, nil
}

func (s *Service) list(ctx context.Context) ([]api.TemplateSummary, error) {
	builtin, err := s.builtin()
	if err != nil {
		return nil, err
	}
	rows, err := s.st.ListTemplates(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := s.st.CountServersByTemplate(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]api.TemplateSummary, 0, len(builtin)+len(rows))
	seen := map[string]bool{}
	add := func(t template.Template, builtin bool) {
		seen[t.ID] = true
		out = append(out, api.TemplateSummary{
			ID: t.ID, Name: t.Name, Game: t.Game, Category: t.Category, Description: t.Description, Color: t.Color,
			Verified: t.Verified, Builtin: builtin, Systems: t.On(), Limits: t.Limits, ServerCount: counts[t.ID],
			Worlds: builtin && t.TakesWorld(),
		})
	}
	for _, t := range builtin {
		add(t, true)
	}
	for _, row := range rows {
		if seen[row.ID] {
			continue
		}
		t, err := template.Parse([]byte(row.Body))
		if err != nil {
			// Still listed, so that it can be deleted or imported again.
			slog.Error("stored template is not valid", "template", row.ID, "err", err)
			t = template.Template{ID: row.ID, Name: row.ID, Category: "generic",
				Description: "This template does not work with this version of the panel. Import it again."}
		}
		add(t, false)
	}
	return out, nil
}

// Routes registers the API.
func (s *Service) Routes(r core.Router) {
	r.Handle("GET /api/templates", httpx.Handle(func(w http.ResponseWriter, req *http.Request) error {
		list, err := s.list(req.Context())
		if err != nil {
			return err
		}
		return httpx.OK(w, list)
	}))
	r.Handle("GET /api/templates/{tid}", httpx.Handle(func(w http.ResponseWriter, req *http.Request) error {
		t, err := s.Get(req.Context(), req.PathValue("tid"))
		if err != nil {
			return err
		}
		return httpx.OK(w, t)
	}))
	r.Handle("POST /api/templates/import", httpx.Handle(s.importTemplate))
	r.Handle("DELETE /api/templates/{tid}", httpx.Handle(s.delete))
}

func (s *Service) importTemplate(w http.ResponseWriter, req *http.Request) error {
	a, err := core.RequireAdmin(req.Context())
	if err != nil {
		return err
	}
	var in api.ImportTemplateRequest
	if err := httpx.Decode(req, &in); err != nil {
		return err
	}
	res := api.ImportTemplateResult{Source: "gapura", Warnings: []string{}}
	var warnings []string
	if isEgg(in.Content) {
		res.Source = "pterodactyl"
		res.Template, warnings, err = template.ImportEgg([]byte(in.Content))
	} else {
		res.Template, err = template.Parse([]byte(in.Content))
	}
	if err != nil {
		return httpx.Invalid("This is not a template the panel can use.", map[string]string{"content": err.Error()})
	}
	res.Warnings = append(res.Warnings, warnings...)
	// Those words belong to the maintainers' own tests.
	res.Template.Verified, res.Template.Evidence = false, ""

	_, builtin, err := s.findBuiltin(res.Template.ID)
	if err != nil {
		return err
	}
	if builtin {
		msg := fmt.Sprintf("The id %q belongs to a built-in template. Change the id to import this one.", res.Template.ID)
		if !in.DryRun {
			return httpx.Conflict("%s", msg)
		}
		res.Warnings = append(res.Warnings, msg) // a preview still helps: it carries the YAML to edit
	} else if in.DryRun {
		if _, err := s.st.GetTemplate(req.Context(), res.Template.ID); err == nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("This replaces the imported template %q. Existing servers keep the version they were created with.", res.Template.ID))
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	body, err := template.Marshal(res.Template)
	if err != nil {
		return err
	}
	res.YAML = string(body)
	if !in.DryRun {
		if err := s.st.SaveTemplate(req.Context(), store.Template{ID: res.Template.ID, Body: res.YAML}); err != nil {
			return err
		}
		res.Saved = true
		s.rec.Record(req.Context(), a, "template.import", nil, map[string]any{"template_id": res.Template.ID, "name": res.Template.Name})
	}
	return httpx.OK(w, res)
}

// delete is safe at any time: servers keep a snapshot of their template.
func (s *Service) delete(w http.ResponseWriter, req *http.Request) error {
	a, err := core.RequireAdmin(req.Context())
	if err != nil {
		return err
	}
	id := req.PathValue("tid")
	if _, builtin, err := s.findBuiltin(id); err != nil {
		return err
	} else if builtin {
		return httpx.Conflict("Built-in templates cannot be deleted.")
	}
	name := id
	if t, err := s.Get(req.Context(), id); err == nil {
		name = t.Name
	}
	if err := s.st.DeleteTemplate(req.Context(), id); errors.Is(err, store.ErrNotFound) {
		return httpx.NotFound("Template")
	} else if err != nil {
		return err
	}
	s.rec.Record(req.Context(), a, "template.delete", nil, map[string]any{"template_id": id, "name": name})
	return httpx.NoContent(w)
}

// isEgg recognises a Pterodactyl or Pelican export. Any other JSON is read as
// our own format, of which YAML is a superset.
func isEgg(content string) bool {
	if !strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(content, "\ufeff")), "{") {
		return false
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal([]byte(strings.TrimPrefix(content, "\ufeff")), &keys) != nil {
		return false
	}
	_, meta := keys["meta"]
	_, startup := keys["startup"]
	return meta || startup
}
