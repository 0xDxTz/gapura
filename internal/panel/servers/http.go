package servers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/template"
)

const minMemoryMB = 64

func (s *Service) Routes(r core.Router) {
	r.Handle("GET /api/servers", httpx.Handle(s.list))
	r.Handle("POST /api/servers", httpx.Handle(s.create))
	r.Handle("GET /api/events", httpx.Handle(s.events))

	r.Handle("GET /api/servers/{id}", s.on("", s.get))
	r.Handle("PATCH /api/servers/{id}", s.on(api.PermSettingsWrite, s.update))
	r.Handle("DELETE /api/servers/{id}", s.on("", s.delete))
	r.Handle("POST /api/servers/{id}/power", s.on(api.PermPower, s.power))
	r.Handle("POST /api/servers/{id}/command", s.on(api.PermConsoleWrite, s.command))
	r.Handle("POST /api/servers/{id}/reinstall", s.on(api.PermSettingsWrite, s.reinstall))
	r.Handle("GET /api/servers/{id}/ws", s.on(api.PermConsoleRead, s.console))

	r.Handle("GET /api/servers/{id}/invite", s.on("", s.invite))
	r.Handle("POST /api/servers/{id}/invite/check", s.on("", s.checkInvite))

	r.Handle("GET /api/servers/{id}/report", s.on(api.PermConsoleRead, s.serverReport))
	r.Handle("GET /api/report", httpx.Handle(s.panelReport))

	r.Handle("POST /api/servers/{id}/transfer", s.on("", s.startTransfer))
	r.Handle("DELETE /api/servers/{id}/transfer", s.on("", s.stopTransfer))

	r.Handle("GET /api/servers/{id}/members", s.on(api.PermMembersManage, s.members))
	r.Handle("POST /api/servers/{id}/members", s.on(api.PermMembersManage, s.addMember))
	r.Handle("PATCH /api/servers/{id}/members/{uid}", s.on(api.PermMembersManage, s.updateMember))
	r.Handle("DELETE /api/servers/{id}/members/{uid}", s.on(api.PermMembersManage, s.removeMember))

	r.Handle("GET /api/servers/{id}/files", s.on(api.PermFilesRead, s.files))
	r.Handle("GET /api/servers/{id}/files/content", s.on(api.PermFilesRead, s.readFile))
	r.Handle("PUT /api/servers/{id}/files/content", s.on(api.PermFilesWrite, s.writeFile))
	r.Handle("POST /api/servers/{id}/files/ops", s.on(api.PermFilesWrite, s.fileOp))

	r.Handle("GET /api/servers/{id}/backups", s.on(api.PermBackupsRead, s.backups))
	r.Handle("POST /api/servers/{id}/backups", s.on(api.PermBackupsWrite, s.createBackup))
	r.Handle("PATCH /api/servers/{id}/backups/{bid}", s.on(api.PermBackupsWrite, s.updateBackup))
	r.Handle("DELETE /api/servers/{id}/backups/{bid}", s.on(api.PermBackupsWrite, s.deleteBackup))
	r.Handle("GET /api/servers/{id}/backups/{bid}/download", s.on(api.PermBackupsRead, s.downloadBackup))
	r.Handle("POST /api/servers/{id}/backups/{bid}/restore", s.on(api.PermBackupsWrite, s.restoreBackup))
}

// call is a request about one server that the actor is allowed to make.
type call struct {
	*http.Request
	actor core.Actor
	srv   store.Server
	perms []string
}

// on checks the permission before the handler sees anything of the request.
func (s *Service) on(perm string, h func(http.ResponseWriter, call) error) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		a, ok := core.ActorFrom(r.Context())
		if !ok {
			return httpx.Unauthorized()
		}
		srv, perms, err := s.access(r.Context(), a, r.PathValue("id"), perm)
		if err != nil {
			return err
		}
		// Some changes need no permission of their own. Deleting it always works,
		// and with the settings an admin releases one that no import owns.
		if r.Method != http.MethodGet && r.Method != http.MethodHead && awaitsWorld(srv) &&
			r.Pattern != "DELETE /api/servers/{id}" && (r.Pattern != "PATCH /api/servers/{id}" || s.getsWorld(srv)) {
			return s.whyLocked(srv)
		}
		return h(w, call{r, a, srv, perms})
	})
}

func (s *Service) record1(c call, event string, data map[string]any) {
	s.record(c.Context(), c.actor, event, c.srv, data)
}

func accepted(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusAccepted)
	return nil
}

// Visible lists the servers an actor can see; admins ask for everyone's with all.
func (s *Service) Visible(ctx context.Context, a core.Actor, all bool) ([]api.Server, error) {
	list, err := s.Store.ListServers(ctx, a.UserID, all && a.Admin)
	if err != nil {
		return nil, err
	}
	out := make([]api.Server, len(list))
	for i, srv := range list {
		if out[i], err = s.server(srv, permissions(a, srv)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	a, _ := core.ActorFrom(r.Context())
	list, err := s.Visible(r.Context(), a, r.URL.Query().Get("all") == "1")
	if err != nil {
		return err
	}
	return httpx.OK(w, list)
}

func (s *Service) get(w http.ResponseWriter, c call) error {
	return s.reply(w, c.Request, http.StatusOK, c.actor, c.srv.ID)
}

// reply reads the server again, as the actor sees it now.
func (s *Service) reply(w http.ResponseWriter, r *http.Request, status int, a core.Actor, id string) error {
	srv, perms, err := s.access(r.Context(), a, id, "")
	if err != nil {
		return err
	}
	d, err := s.detail(r, a, srv, perms)
	if err != nil {
		return err
	}
	return httpx.JSON(w, status, d)
}

// ---------- create ----------

// interrupted is what a server says when the panel died between saving it and
// handing it to the node. It is replaced or cleared moments after creation.
const interrupted = "The panel stopped before the install could start. Reinstall to try again."

// draft is a server that may be created: everything about the request was checked.
type draft struct {
	store.Server
	wishes []store.PortWish
	place  store.Place
}

// draft checks a request to create a server against everything but the quota
// and the free ports, which only count at the moment of saving.
func (s *Service) draft(ctx context.Context, a core.Actor, req api.CreateServerRequest) (d draft, err error) {
	if req.OwnerID == "" {
		req.OwnerID = a.UserID
	}
	if req.OwnerID != a.UserID && !a.Admin {
		return d, httpx.Forbidden("Only an admin can create a server for someone else.")
	}
	t, err := s.Templates.Get(ctx, req.TemplateID)
	if errors.Is(err, store.ErrNotFound) || isNotFound(err) {
		return d, httpx.Invalid("This template does not exist.", map[string]string{"template_id": "Unknown template."})
	}
	if err != nil {
		return d, err
	}
	fields := map[string]string{}
	name, msg := httpx.CleanName(req.Name)
	put(fields, "name", msg)
	put(fields, "description", descriptionProblem(req.Description))
	if req.Emblem != "" {
		put(fields, "emblem", emblemProblem(req.Emblem))
	}
	checkLimits(fields, req.Limits)
	vars, bad := t.CheckVariables(req.Variables, a.Admin)
	for k, msg := range bad {
		fields["variables."+k] = msg
	}
	d.wishes = make([]store.PortWish, len(t.Ports))
	unknown := maps.Clone(req.Ports)
	for i, p := range t.Ports {
		d.wishes[i] = store.PortWish{Name: p.Name, Protocol: p.Protocol, Default: p.Default, Want: req.Ports[p.Name], Offset: p.Offset}
		delete(unknown, p.Name)
	}
	for k := range unknown {
		fields["ports."+k] = "This template has no such port."
	}
	if len(fields) > 0 {
		return d, httpx.Invalid("Check the highlighted fields.", fields)
	}
	if d.place, err = s.place(ctx, a, t, req.NodeID); err != nil {
		return d, err
	}
	body, err := json.Marshal(t)
	if err != nil {
		return d, err
	}
	if req.Emblem == "" {
		req.Emblem = store.NewID() // not the id: the public status page shows it
	}
	d.Server = store.Server{ID: store.NewID(), Name: name, Description: req.Description, Emblem: req.Emblem,
		OwnerID: req.OwnerID, TemplateID: t.ID, TemplateJSON: body, Variables: vars, Limits: req.Limits, InstallError: interrupted,
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}
	return d, nil
}

func (s *Service) create(w http.ResponseWriter, r *http.Request) error {
	a, _ := core.ActorFrom(r.Context())
	var req api.CreateServerRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	d, err := s.draft(r.Context(), a, req)
	if err != nil {
		return err
	}
	if err := s.build(r.Context(), a, d, req.StartAfterInstall); err != nil {
		return err
	}
	return s.reply(w, r, http.StatusCreated, a, d.ID)
}

// build saves a drafted server and starts its installation.
func (s *Service) build(ctx context.Context, a core.Actor, d draft, startAfter bool) error {
	s.setInstalling(d.ID, true)
	defer s.setInstalling(d.ID, false)
	srv, err := s.Store.CreateServer(ctx, d.Server, d.wishes, d.place)
	if err != nil {
		s.forget(d.ID)
		return explain(err, d.Limits)
	}
	s.hub.created(s, srv.ID)
	s.record(ctx, a, "server.create", srv, map[string]any{"template_id": srv.TemplateID, "node_id": srv.NodeID, "owner_id": srv.OwnerID})

	// From here on the server exists. If the node cannot be reached, it stays
	// as "install failed" with the reason, and reinstalling tries again.
	if err := s.install(ctx, srv, nodeapi.InstallRequest{StartAfter: startAfter}); err != nil {
		slog.Warn("install did not start", "server", srv.ID, "node", srv.NodeName, "err", err)
		if err := s.Store.SetInstallError(context.WithoutCancel(ctx), srv.ID, reason(err)); err != nil {
			return err
		}
	}
	s.setInstalling(srv.ID, false)
	s.refreshState(srv.ID)
	return nil
}

func isNotFound(err error) bool {
	var e *httpx.Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

// reason is the sentence a person should read about an error.
func reason(err error) string {
	var e *httpx.Error
	if errors.As(err, &e) {
		return e.Body.Message
	}
	slog.Error("action on a server failed", "err", err)
	return "Something went wrong on the panel. The log has details."
}

func put(fields map[string]string, name, msg string) {
	if msg != "" {
		fields[name] = msg
	}
}

func descriptionProblem(v string) string {
	if utf8.RuneCountInString(v) > 1000 {
		return "Use at most 1000 characters."
	}
	return ""
}

var emblemPattern = regexp.MustCompile(`^[a-z0-9]{8,16}$`)

func emblemProblem(v string) string {
	if !emblemPattern.MatchString(v) {
		return "Use 8 to 16 lower-case letters and digits."
	}
	return ""
}

var slugPattern = regexp.MustCompile(`^[a-z0-9-]{3,40}$`)

// Addresses that could be mistaken for a page of the panel itself.
var reservedSlugs = []string{"admin", "api", "assets", "badge", "gapura", "help", "login", "new", "null", "panel", "public", "setup", "status", "support", "undefined"}

func slugProblem(v string) string {
	switch {
	case v == "":
		return ""
	case !slugPattern.MatchString(v):
		return "Use 3 to 40 lower-case letters, digits and dashes."
	case slices.Contains(reservedSlugs, v):
		return "This address is reserved. Choose another one."
	}
	return ""
}

func checkLimits(fields map[string]string, l template.Limits) {
	if l.MemoryMB < minMemoryMB || l.MemoryMB > 1<<24 {
		fields["limits.memory_mb"] = fmt.Sprintf("Must be at least %d MB.", minMemoryMB)
	}
	if l.CPUPercent < 0 || l.CPUPercent > 100_000 || (l.CPUPercent > 0 && l.CPUPercent < 5) {
		fields["limits.cpu_percent"] = "Must be 0 (no limit) or at least 5. 100 is one core."
	}
	if l.DiskMB < 0 || l.DiskMB > 1<<30 {
		fields["limits.disk_mb"] = "Must be 0 (no limit) or more."
	}
}

// place collects the nodes that may take a new server made from t.
func (s *Service) place(ctx context.Context, a core.Actor, t template.Template, nodeID string) (store.Place, error) {
	p := store.Place{Admin: a.Admin, Overcommit: a.Admin && nodeID != ""}
	list, err := s.Nodes.List(ctx)
	if err != nil {
		return p, err
	}
	unfit := "" // the system of a connected node that cannot run it
	for _, n := range list {
		if nodeID != "" && n.ID != nodeID {
			continue
		}
		if nodeID != "" && !n.Online {
			return p, httpx.NodeOffline(n.Name)
		}
		if n.Online && !t.RunsOn(n.System) {
			unfit = n.System
			continue
		}
		if n.Online {
			p.Candidates = append(p.Candidates, nodes.Candidate(n))
		}
	}
	if len(p.Candidates) == 0 && unfit != "" {
		var fields map[string]string
		if nodeID != "" {
			fields = map[string]string{"node_id": t.WhyNot(unfit)}
		}
		return p, httpx.Invalid(t.WhyNot(unfit), fields)
	}
	if len(p.Candidates) == 0 {
		if nodeID != "" {
			return p, httpx.Invalid("This node does not exist.", map[string]string{"node_id": "Unknown node."})
		}
		return p, &httpx.Error{Status: http.StatusServiceUnavailable, Body: api.Error{Code: "node_offline",
			Message: "No node is connected, so there is nowhere to put a server."}}
	}
	return p, nil
}

// explain turns the store's refusals into messages.
func explain(err error, l template.Limits) error {
	var taken *store.TakenError
	if errors.As(err, &taken) && taken.Field == "status_slug" {
		return &httpx.Error{Status: http.StatusConflict, Body: api.Error{Code: "conflict", Message: "Another server already uses this public address.",
			Fields: map[string]string{"public_status.slug": "Already in use."}}}
	}
	var q *store.QuotaError
	var p *store.PortError
	switch {
	case errors.As(err, &p):
		return httpx.Invalid(p.Message, map[string]string{"ports." + p.Name: p.Message})
	case errors.Is(err, store.ErrMoving):
		return httpx.Conflict("The server is moving to another node. Its ports can be changed when that is done.")
	case errors.Is(err, store.ErrAwaitsWorld):
		return errGetsWorld
	case errors.Is(err, store.ErrNoRoom):
		return httpx.Conflict("No connected node has %d MB of memory (and the disk space) free for this. Use less, or let an admin choose the node.", l.MemoryMB)
	case errors.Is(err, store.ErrNotFound):
		return httpx.Invalid("This owner does not exist.", map[string]string{"owner_id": "Unknown user."})
	case errors.As(err, &q):
		what := map[string]string{"servers": "servers", "memory_mb": "MB of memory", "cpu_percent": "% CPU", "disk_mb": "MB of disk"}[q.Resource]
		switch {
		case q.Resource == "servers" && q.Limit == 0:
			return httpx.QuotaExceeded("This account may not create servers. Ask an admin.")
		case q.Need == 0:
			return httpx.QuotaExceeded("The owner's quota is %d %s in total, so this server needs a limit too.", q.Limit, what)
		}
		return httpx.QuotaExceeded("The owner's quota is %d %s in total; this would need %d.", q.Limit, what, q.Need)
	}
	return err
}

// install hands the server to its node and starts the install there.
func (s *Service) install(ctx context.Context, srv store.Server, req nodeapi.InstallRequest) error {
	return s.Nodes.Push(ctx, srv.NodeID, srv.NodeName, callTimeout, func(ctx context.Context, c *nodes.Client) error {
		if err := s.send(ctx, c, srv.ID); err != nil {
			return err
		}
		// Set before asking: afterwards the node's own events are newer.
		old := s.setState(srv.ID, "installing")
		if err := c.Do(ctx, "POST", nodePath(srv.ID)+"/install", req, nil); err != nil {
			s.setState(srv.ID, old)
			return err
		}
		return s.Store.SetInstallError(ctx, srv.ID, "")
	})
}

// send PUTs the settings as saved now. It runs inside Nodes.Push.
func (s *Service) send(ctx context.Context, c *nodes.Client, id string) error {
	srv, err := s.Store.GetServer(ctx, id, "")
	if err != nil {
		return err
	}
	sp, err := s.spec(srv)
	if err != nil {
		return err
	}
	var res nodeapi.ServerStatus
	if err := c.Do(ctx, "PUT", nodePath(id), sp, &res); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status[id]
	if st == nil {
		st = &status{}
		s.status[id] = st
	}
	st.nodeID = srv.NodeID
	if st.State == "" {
		st.ServerStatus = res
	} else {
		st.RestartNeeded = res.RestartNeeded // the state itself may be older than the last event
	}
	return nil
}

func (s *Service) setState(id, state string) (old string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.status[id]; st != nil {
		old, st.State = st.State, state
	}
	return old
}

func (s *Service) setInstalling(id string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status[id]
	if st == nil && on {
		st = &status{}
		s.status[id] = st
	}
	if st != nil {
		st.installing = on
	}
}

func (s *Service) forget(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.status, id)
}

func (s *Service) refreshState(id string) {
	if srv, err := s.Store.GetServer(s.ctx, id, ""); err == nil {
		s.publishState(srv)
	}
}

// ---------- change ----------

func (s *Service) update(w http.ResponseWriter, c call) error {
	var req api.UpdateServerRequest
	if err := httpx.Decode(c.Request, &req); err != nil {
		return err
	}
	a := c.actor
	if (req.OwnerID != nil || req.Suspended != nil) && !a.Admin {
		return httpx.Forbidden("Only an admin can change the owner or suspend a server.")
	}
	if req.Relay != nil && !a.Admin { // it uses a machine and traffic that somebody pays for
		return httpx.Forbidden("Only an admin can publish a server through a relay.")
	}
	t, err := c.srv.Template()
	if err != nil {
		return err
	}
	if req.Relay != nil && *req.Relay && !c.srv.Relay && t.Bedrock() {
		return httpx.Conflict("Minecraft: Bedrock Edition cannot be played through a relay.")
	}
	fields := map[string]string{}
	if req.Name != nil {
		name, msg := httpx.CleanName(*req.Name)
		*req.Name = name
		put(fields, "name", msg)
	}
	if req.Description != nil {
		put(fields, "description", descriptionProblem(*req.Description))
	}
	if req.Emblem != nil {
		put(fields, "emblem", emblemProblem(*req.Emblem))
	}
	if req.Limits != nil {
		checkLimits(fields, *req.Limits)
	}
	if req.Start != nil {
		if *req.Start = strings.TrimSpace(*req.Start); len(*req.Start) > 8192 {
			fields["start"] = "This command is too long."
		}
		if *req.Start == t.Start {
			*req.Start = ""
		}
	}
	if m := req.SleepMinutes; m != nil && *m != 0 {
		if !t.CanSleep() {
			fields["sleep_minutes"] = "Servers of this template cannot sleep, because the node could not tell when somebody wants to join."
		} else if *m < 5 || *m > 1440 {
			fields["sleep_minutes"] = "Must be 0 (never) or between 5 and 1440 minutes."
		}
	}
	if req.PublicAddress != nil {
		address, err := cleanPublicAddress(*req.PublicAddress)
		if err != nil {
			fields["public_address"] = err.Error()
		}
		*req.PublicAddress = address
	}
	if p := req.PublicStatus; p != nil {
		p.Slug = strings.ToLower(strings.TrimSpace(p.Slug))
		put(fields, "public_status.slug", slugProblem(p.Slug))
	}
	for name, port := range req.Ports {
		if !slices.ContainsFunc(c.srv.Ports, func(p api.ServerPort) bool { return p.Name == name }) {
			fields["ports."+name] = "This server has no such port."
		} else if port < 1 || port > 65535 {
			fields["ports."+name] = "A port is a number from 1 to 65535."
		}
	}
	if len(fields) > 0 {
		return httpx.Invalid("Check the highlighted fields.", fields)
	}
	place := store.Place{Admin: a.Admin, Overcommit: a.Admin}
	if n, err := s.Store.GetNode(c.Context(), c.srv.NodeID); err == nil {
		place.Candidates = []store.Candidate{nodes.Candidate(s.Nodes.View(n))}
	}
	var changed, keys []string
	before := c.srv
	srv, err := s.Store.UpdateServer(c.Context(), c.srv.ID, req.Ports, place, func(srv *store.Server) error {
		before = *srv
		if req.Limits != nil && *req.Limits != srv.Limits && !a.Admin {
			// Without a quota of their own, people have what the admin gave them.
			owner, err := s.Store.GetUser(c.Context(), srv.OwnerID)
			if err != nil {
				return err
			}
			if owner.Quota.Servers == 0 && !owner.Admin() {
				return httpx.Forbidden("Only an admin can change the limits of this server.")
			}
		}
		if len(req.Variables) > 0 {
			vars, bad := t.WithDefaults(srv.Variables).CheckVariables(req.Variables, a.Admin)
			for k, msg := range bad {
				// Someone who never saw a value cannot be asked to fix it.
				if _, mine := req.Variables[k]; mine {
					fields["variables."+k] = msg
				} else {
					vars[k] = srv.Variables[k]
				}
			}
			if len(fields) > 0 {
				return httpx.Invalid("Check the highlighted fields.", fields)
			}
			for k, v := range vars {
				if srv.Variables[k] != v {
					keys = append(keys, k)
				}
			}
			if v := vars[srv.UnknownVersion]; v != srv.Variables[srv.UnknownVersion] && plainVersion.MatchString(v) {
				srv.UnknownVersion = "" // somebody does know
			}
			srv.Variables = vars
		}
		assign(&changed, "name", &srv.Name, req.Name)
		assign(&changed, "description", &srv.Description, req.Description)
		assign(&changed, "emblem", &srv.Emblem, req.Emblem)
		assign(&changed, "owner_id", &srv.OwnerID, req.OwnerID)
		if req.Suspended != nil && awaitsWorld(*srv) && !s.getsWorld(*srv) {
			// An admin decides what no import can tell any more. Until now the mark
			// suspended it; when a person does, nothing releases it by itself.
			srv.WorldImport, srv.Suspended = "", !*req.Suspended
		}
		assign(&changed, "suspended", &srv.Suspended, req.Suspended)
		assign(&changed, "limits", &srv.Limits, req.Limits)
		assign(&changed, "start", &srv.Start, req.Start)
		assign(&changed, "auto_start", &srv.AutoStart, req.AutoStart)
		assign(&changed, "crash_restart", &srv.CrashRestart, req.CrashRestart)
		assign(&changed, "sleep_minutes", &srv.SleepMinutes, req.SleepMinutes)
		assign(&changed, "relay", &srv.Relay, req.Relay)
		assign(&changed, "public_address", &srv.PublicAddress, req.PublicAddress)
		if p := req.PublicStatus; p != nil && (p.Slug != srv.StatusSlug || p.ShowPlayers != srv.StatusPlayers) {
			srv.StatusSlug, srv.StatusPlayers = p.Slug, p.ShowPlayers
			changed = append(changed, "public_status")
		}
		return nil
	})
	if err != nil {
		limits := c.srv.Limits
		if req.Limits != nil {
			limits = *req.Limits
		}
		return explain(err, limits)
	}
	if !slices.Equal(srv.Ports, before.Ports) {
		changed = append(changed, "ports")
	}
	if len(keys) > 0 {
		slices.Sort(keys)
		changed = append(changed, "variables")
	}
	c.srv = srv
	if i := slices.Index(changed, "suspended"); i >= 0 {
		changed = slices.Delete(changed, i, i+1)
		event := "server.unsuspend"
		if srv.Suspended {
			event = "server.suspend"
		}
		s.record1(c, event, nil)
	}
	if len(changed) > 0 {
		data := map[string]any{"changed": changed}
		if len(keys) > 0 {
			data["variables"] = keys
		}
		s.record1(c, "server.settings", data)
	}
	if srv.OwnerID != before.OwnerID {
		s.Recheck(before.OwnerID)
		s.Recheck(srv.OwnerID)
	}
	s.Nodes.RecheckRelay()
	if slices.Contains(changed, "public_address") {
		s.networkChanged(srv.ID)
	}
	if err := s.apply(c.Context(), srv, srv.Suspended && !before.Suspended); err != nil {
		return err
	}
	return s.reply(w, c.Request, http.StatusOK, a, srv.ID)
}

// apply brings the node up to date. An offline node gets everything when it
// comes back, so that is not an error.
func (s *Service) apply(ctx context.Context, srv store.Server, stop bool) error {
	err := s.Nodes.Push(ctx, srv.NodeID, srv.NodeName, callTimeout, func(ctx context.Context, c *nodes.Client) error {
		return s.send(ctx, c, srv.ID)
	})
	if nodes.IsOffline(err) {
		return nil
	}
	var e *httpx.Error
	if errors.As(err, &e) {
		return &httpx.Error{Status: e.Status, Body: api.Error{Code: e.Body.Code,
			Message: "The settings are saved, but the node did not accept them: " + e.Body.Message}}
	}
	if state := s.state(srv); err == nil && stop && (active(state) || state == "sleeping") {
		return s.post(context.WithoutCancel(ctx), srv, "/power", api.PowerRequest{Action: "stop"})
	}
	return err
}

func assign[T comparable](changed *[]string, name string, dst, src *T) {
	if src != nil && *src != *dst {
		*dst = *src
		*changed = append(*changed, name)
	}
}

func (s *Service) reinstall(w http.ResponseWriter, c call) error {
	var req api.ReinstallRequest
	if err := httpx.Decode(c.Request, &req); err != nil {
		return err
	}
	if c.srv.Suspended && !c.actor.Admin {
		return httpx.Conflict("This server is suspended. Only an admin can lift that.")
	}
	unknown := c.srv.UnknownVersion
	switch {
	case req.Version != "":
		if err := s.fixVersion(c, req); err != nil {
			return err
		}
	case unknown != "" && !req.Wipe && !req.AcceptUpdate:
		return &httpx.Error{Status: http.StatusConflict, Body: api.Error{Code: "version_unknown",
			Message: "Nobody knows which version of the game this server has, and a newer one would convert its world for good." + " " +
				"Say which version it has, or accept the update."}}
	}
	if err := s.install(c.Context(), c.srv, nodeapi.InstallRequest{Wipe: req.Wipe}); err != nil {
		return err
	}
	if unknown != "" && req.Version == "" {
		if _, err := s.Store.UpdateServer(c.Context(), c.srv.ID, nil, store.Place{Admin: true, Overcommit: true}, func(srv *store.Server) error {
			srv.UnknownVersion = ""
			return nil
		}); err != nil {
			return err
		}
	}
	s.refreshState(c.srv.ID)
	s.record1(c, "server.reinstall", map[string]any{"wipe": req.Wipe})
	return accepted(w)
}

// fixVersion saves which version a server has that nobody knew it of, before
// exactly that one is installed.
func (s *Service) fixVersion(c call, req api.ReinstallRequest) error {
	bad := func(message string) error {
		return httpx.Invalid(message, map[string]string{"version": message})
	}
	switch {
	case c.srv.UnknownVersion == "":
		return bad("The version of this server is known. Change it in its settings.")
	case req.Wipe || req.AcceptUpdate:
		return bad("Either say which version it has, or let it be replaced.")
	case !plainVersion.MatchString(req.Version):
		return bad("Enter a version such as 1.21.11.")
	}
	srv, err := s.Store.UpdateServer(c.Context(), c.srv.ID, nil, store.Place{Admin: true, Overcommit: true}, func(srv *store.Server) error {
		t, err := srv.Template()
		if err != nil {
			return err
		}
		key := c.srv.UnknownVersion
		// Only this one counts: another value may be from the old panel and not fit.
		vars, problems := t.CheckVariables(map[string]string{key: req.Version}, true)
		if msg := problems[key]; msg != "" {
			return bad(msg)
		}
		srv.Variables[key], srv.UnknownVersion = vars[key], ""
		return nil
	})
	if err != nil {
		return err
	}
	s.record1(c, "server.settings", map[string]any{"changed": []string{"variables"}, "variables": []string{c.srv.UnknownVersion}})
	c.srv = srv
	return nil
}

func (s *Service) delete(w http.ResponseWriter, c call) error {
	if !c.actor.Admin && c.actor.UserID != c.srv.OwnerID {
		return httpx.Forbidden("Only the owner or an admin can delete a server.")
	}
	if c.srv.Moving() {
		return httpx.Conflict("The server is moving to another node. Cancel that first.")
	}
	if err := s.erase(c.Context(), c.actor, c.srv); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (s *Service) erase(ctx context.Context, a core.Actor, srv store.Server) error {
	members, err := s.Store.ListMembers(ctx, srv.ID)
	if err != nil {
		return err
	}
	data := map[string]any{"node_id": srv.NodeID}
	err = s.Nodes.Push(ctx, srv.NodeID, srv.NodeName, deleteTimeout, func(ctx context.Context, n *nodes.Client) error {
		if err := s.remove(ctx, n, srv.ID); err != nil {
			return err
		}
		return s.Store.DeleteServer(ctx, srv.ID, false)
	})
	if nodes.IsOffline(err) {
		data["files"] = "deleted when the node is back"
		err = s.Store.DeleteServer(ctx, srv.ID, true)
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.forget(srv.ID)
	s.Nodes.RecheckRelay()
	s.hub.deleted(srv.ID)
	for _, m := range members {
		s.Recheck(m.UserID)
	}
	s.record(ctx, a, "server.delete", srv, data)
	if s.Deleted != nil {
		s.Deleted(srv.ID)
	}
	return nil
}

func (s *Service) power(w http.ResponseWriter, c call) error {
	var req api.PowerRequest
	if err := httpx.Decode(c.Request, &req); err != nil {
		return err
	}
	if err := s.Power(c.Context(), c.actor, c.srv.ID, req.Action); err != nil {
		return err
	}
	return accepted(w)
}

func (s *Service) command(w http.ResponseWriter, c call) error {
	var req api.CommandRequest
	if err := httpx.Decode(c.Request, &req); err != nil {
		return err
	}
	if err := s.Command(c.Context(), c.actor, c.srv.ID, req.Command); err != nil {
		return err
	}
	return accepted(w)
}
