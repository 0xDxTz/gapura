package webhooks

import (
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/brand"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

// Routes registers the admin API.
func (s *Service) Routes(r core.Router, rec core.Recorder) {
	admin := func(pattern string, h func(http.ResponseWriter, *http.Request, core.Actor) error) {
		r.Handle(pattern, httpx.Handle(func(w http.ResponseWriter, req *http.Request) error {
			a, err := core.RequireAdmin(req.Context())
			if err != nil {
				return err
			}
			return h(w, req, a)
		}))
	}
	record := func(req *http.Request, a core.Actor, event string, h api.Webhook) {
		// Not the URL: for Discord and friends it is itself a credential.
		rec.Record(req.Context(), a, event, nil, map[string]any{"webhook_id": h.ID, "name": h.Name})
	}

	admin("GET /api/webhooks", func(w http.ResponseWriter, req *http.Request, _ core.Actor) error {
		hooks, err := s.st.ListWebhooks(req.Context())
		if err != nil {
			return err
		}
		list := make([]api.Webhook, len(hooks))
		for i, h := range hooks {
			list[i] = h.Webhook
		}
		return httpx.OK(w, list)
	})

	admin("POST /api/webhooks", func(w http.ResponseWriter, req *http.Request, a core.Actor) error {
		in, err := s.decode(req)
		if err != nil {
			return err
		}
		secret := newSecret()
		sealed, err := s.sealer.Seal(secret)
		if err != nil {
			return err
		}
		h := store.Webhook{SealedSecret: sealed, Webhook: api.Webhook{
			ID: store.NewID(), Name: in.Name, URL: in.URL, Format: in.Format, Events: in.Events, Enabled: in.Enabled,
			CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
		}}
		if err := s.st.CreateWebhook(req.Context(), h); err != nil {
			return err
		}
		record(req, a, "webhook.create", h.Webhook)
		return httpx.JSON(w, http.StatusCreated, api.CreatedWebhook{Webhook: h.Webhook, Secret: secret})
	})

	admin("PATCH /api/webhooks/{wid}", func(w http.ResponseWriter, req *http.Request, a core.Actor) error {
		in, err := s.decode(req)
		if err != nil {
			return err
		}
		id := req.PathValue("wid")
		if err := s.st.UpdateWebhook(req.Context(), id, in); err != nil {
			return err
		}
		h, err := s.st.GetWebhook(req.Context(), id)
		if err != nil {
			return err
		}
		record(req, a, "webhook.update", h.Webhook)
		return httpx.OK(w, h.Webhook)
	})

	admin("DELETE /api/webhooks/{wid}", func(w http.ResponseWriter, req *http.Request, a core.Actor) error {
		h, err := s.st.GetWebhook(req.Context(), req.PathValue("wid"))
		if err != nil {
			return err
		}
		if err := s.st.DeleteWebhook(req.Context(), h.ID); err != nil {
			return err
		}
		record(req, a, "webhook.delete", h.Webhook)
		return httpx.NoContent(w)
	})

	// One attempt, also for a disabled webhook; the answer carries last_status.
	admin("POST /api/webhooks/{wid}/test", func(w http.ResponseWriter, req *http.Request, a core.Actor) error {
		h, err := s.st.GetWebhook(req.Context(), req.PathValue("wid"))
		if err != nil {
			return err
		}
		res := s.attempt(req.Context(), h, delivery{store.NewID(), api.Activity{
			Event: "webhook.test", ActorID: a.UserID, ActorName: a.Name, At: time.Now().UTC(),
			Data: map[string]any{"message": "This is a test from " + brand.Name + "."},
		}})
		s.saveStatus(req.Context(), h.ID, res.status)
		if h, err = s.st.GetWebhook(req.Context(), h.ID); err != nil {
			return err
		}
		return httpx.OK(w, h.Webhook)
	})
}

var eventPattern = regexp.MustCompile(`^(\*|[a-z0-9_]+(\.[a-z0-9_]+)*(\.\*)?)$`)

func (s *Service) decode(req *http.Request) (api.SaveWebhookRequest, error) {
	var in api.SaveWebhookRequest
	if err := httpx.Decode(req, &in); err != nil {
		return in, err
	}
	fields := map[string]string{}
	in.Name, in.URL = strings.TrimSpace(in.Name), strings.TrimSpace(in.URL)
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 100 {
		fields["name"] = "Must have 1 to 100 characters."
	}
	if problem := s.urlProblem(in.URL); problem != "" {
		fields["url"] = problem
	}
	if in.Format != "json" && in.Format != "discord" {
		fields["format"] = `Must be "json" or "discord".`
	}
	if len(in.Events) < 1 || len(in.Events) > 100 {
		fields["events"] = "Choose between 1 and 100 events."
	}
	for _, e := range in.Events {
		if !eventPattern.MatchString(e) {
			fields["events"] = `"` + e + `" is not an event name, a group such as "server.*", or "*".`
			break
		}
	}
	if len(fields) > 0 {
		return in, httpx.Invalid("The webhook is not valid.", fields)
	}
	return in, nil
}

// urlProblem catches mistakes early; what protects the network is the check
// at connection time in client.go.
func (s *Service) urlProblem(raw string) string {
	u, err := url.Parse(raw)
	switch {
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || len(raw) > 2000:
		return "Must be a complete http:// or https:// address."
	case u.User != nil:
		return "Must not contain a username or password."
	case s.allowPrivate:
		return ""
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if strings.EqualFold(u.Hostname(), "localhost") || (err == nil && isPrivate(ip)) {
		return "Private addresses are not allowed on this panel."
	}
	return ""
}
