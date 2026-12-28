package webhooks

import (
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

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
		in, err := s.decode(req, true)
		if err != nil {
			return err
		}
		secret, shown := newSecret(), ""
		if in.Format == "telegram" {
			secret = in.BotToken
		} else {
			shown = secret
		}
		sealed, err := s.sealer.Seal(secret)
		if err != nil {
			return err
		}
		h := store.Webhook{SealedSecret: sealed, Webhook: api.Webhook{
			ID: store.NewID(), Name: in.Name, URL: in.URL, Format: in.Format, ChatID: in.ChatID, Events: in.Events, Enabled: in.Enabled,
			CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
		}}
		if err := s.st.CreateWebhook(req.Context(), h); err != nil {
			return err
		}
		record(req, a, "webhook.create", h.Webhook)
		return httpx.JSON(w, http.StatusCreated, api.CreatedWebhook{Webhook: h.Webhook, Secret: shown})
	})

	admin("PATCH /api/webhooks/{wid}", func(w http.ResponseWriter, req *http.Request, a core.Actor) error {
		in, err := s.decode(req, false)
		if err != nil {
			return err
		}
		h, err := s.st.GetWebhook(req.Context(), req.PathValue("wid"))
		if err != nil {
			return err
		}
		if (h.Format == "telegram") != (in.Format == "telegram") {
			// Its secret would have to change, and only a create can show a new one.
			return httpx.Invalid("The webhook is not valid.", map[string]string{"format": "Create a new webhook to switch to or from Telegram."})
		}
		sealed := ""
		if in.BotToken != "" {
			if sealed, err = s.sealer.Seal(in.BotToken); err != nil {
				return err
			}
		}
		if err := s.st.UpdateWebhook(req.Context(), h.ID, in, sealed); err != nil {
			return err
		}
		if h, err = s.st.GetWebhook(req.Context(), h.ID); err != nil {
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

// decode reads and checks a request. A new webhook needs everything; for an
// existing one no token means the saved one.
func (s *Service) decode(req *http.Request, fresh bool) (api.SaveWebhookRequest, error) {
	var in api.SaveWebhookRequest
	if err := httpx.Decode(req, &in); err != nil {
		return in, err
	}
	fields := map[string]string{}
	in.URL = strings.TrimSpace(in.URL)
	name, msg := httpx.CleanName(in.Name)
	if in.Name = name; msg != "" {
		fields["name"] = msg
	}
	switch in.Format {
	case "json", "discord":
		in.BotToken, in.ChatID = "", ""
		if problem := s.urlProblem(in.URL); problem != "" {
			fields["url"] = problem
		}
	case "telegram":
		in.URL, in.BotToken, in.ChatID = "", strings.TrimSpace(in.BotToken), strings.TrimSpace(in.ChatID)
		if in.BotToken == "" && fresh {
			fields["bot_token"] = "Enter the token you got from @BotFather."
		} else if in.BotToken != "" && !botTokenPattern.MatchString(in.BotToken) {
			fields["bot_token"] = "This does not look like a bot token. It has the form 123456:ABC-DEF…"
		}
		if !chatIDPattern.MatchString(in.ChatID) {
			fields["chat_id"] = "Must be a number, negative for groups, or the @name of a public channel."
		}
	default:
		fields["format"] = `Must be "json", "discord" or "telegram".`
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
