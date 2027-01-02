package imports

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/auth"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/servers"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/template"
)

const (
	atOnce      = 2 // servers
	installTime = 2 * time.Hour
	awayTime    = 3 * time.Minute // a node may lose its connection for a moment
	saveTime    = 10 * time.Second
	maxConfig   = 1 << 20
)

// run is one execution of a plan.
type run struct {
	s      *Service
	actor  core.Actor
	remote *remote
	ctx    context.Context
	stop   context.CancelFunc
	done   chan struct{}

	users   []string // source ids
	choices []api.ImportServerChoice

	mu  sync.Mutex // guards what follows
	imp api.Import
	job *job
}

func (s *Service) run(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	var req api.RunImportRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	saved, err := s.find(r)
	if err != nil {
		return err
	}
	if s.running(saved.ID) != nil {
		return httpx.Conflict("This import is running already.")
	}
	if saved.State != "planned" && saved.State != "failed" {
		return httpx.Conflict("This import is over and its keys are forgotten. Make a new plan to bring over more.")
	}
	j, err := s.open(saved)
	if err != nil {
		slog.Warn("the keys of an import cannot be read", "import", saved.ID, "err", err)
		return httpx.Conflict("The keys of this import cannot be read any more. Make a new plan.")
	}
	x := &run{s: s, actor: a, imp: saved.Import, job: j, done: make(chan struct{})}
	if err := x.choose(r.Context(), req); err != nil {
		return err
	}
	base, err := url.Parse(saved.URL)
	if err != nil {
		return err
	}
	x.remote = newRemote(base, j.Keys, s.pace)
	for _, h := range j.Hosts {
		x.remote.trust(h)
	}
	x.ctx, x.stop = context.WithCancel(s.ctx)

	s.mu.Lock()
	if s.runs[saved.ID] != nil {
		s.mu.Unlock()
		x.stop()
		return httpx.Conflict("This import is running already.")
	}
	x.imp.State, x.imp.Error = "running", "" // from here on others look at it
	s.runs[saved.ID] = x
	s.mu.Unlock()
	if err = s.unchanged(r, saved); err == nil {
		err = x.save()
	}
	if err != nil {
		s.drop(x)
		return err
	}
	s.record(r.Context(), a, "import.run", x.imp, map[string]any{"users": len(x.users), "servers": len(x.choices)})
	go x.work()
	w.WriteHeader(http.StatusAccepted)
	return nil
}

// unchanged makes sure that no other run came and went since the import was
// read, nor a delete. Every run seals the job anew.
func (s *Service) unchanged(r *http.Request, saved store.Import) error {
	now, err := s.find(r)
	if err == nil && now.SealedJob != saved.SealedJob {
		err = httpx.Conflict("This import was changed meanwhile. Look at it again.")
	}
	return err
}

func (s *Service) drop(x *run) {
	s.mu.Lock()
	delete(s.runs, x.imp.ID)
	s.mu.Unlock()
	x.stop()
	x.remote.close()
	close(x.done)
}

// choose checks a request against the plan. What is done already is left out.
func (x *run) choose(ctx context.Context, req api.RunImportRequest) error {
	fields := map[string]string{}
	for _, id := range req.Users {
		i := slices.IndexFunc(x.imp.Users, func(u api.ImportUser) bool { return u.SourceID == id })
		if i < 0 {
			fields["users."+id] = "The plan has no such user."
		} else if s := x.imp.Users[i].State; (s == "new" || s == "failed") && !slices.Contains(x.users, id) {
			x.users = append(x.users, id)
		}
	}
	for _, c := range req.Servers {
		at := "servers." + c.SourceID
		o := x.server(c.SourceID)
		if o == nil {
			fields[at] = "The plan has no such server."
			continue
		}
		if o.State == "done" || slices.ContainsFunc(x.choices, func(have api.ImportServerChoice) bool { return have.SourceID == c.SourceID }) {
			continue
		}
		if c.TemplateID == "" {
			c.TemplateID = o.TemplateID
		}
		if c.TemplateID == "" {
			fields[at] = "Choose a template for " + o.Name + "."
		} else if _, _, ok := x.s.proposal(ctx, x.job, c.TemplateID); !ok {
			fields[at] = "The template for " + o.Name + " does not exist."
		} else if c.Files && x.job.Keys.Client == "" {
			fields[at] = "Files can only be brought over with a client key. Make a new plan with one."
		}
		x.choices = append(x.choices, c)
	}
	if len(fields) > 0 {
		for _, k := range slices.Sorted(maps.Keys(fields)) {
			return httpx.Invalid(fields[k], fields)
		}
	}
	if len(x.users)+len(x.choices) == 0 {
		return httpx.Invalid("Choose at least one user or server that is not here yet.", nil)
	}
	for _, c := range x.choices {
		o := x.server(c.SourceID)
		o.State, o.Error, o.Percent = "waiting", "", -1
	}
	return nil
}

// server returns the entry of the plan; the caller holds x.mu once x runs.
func (x *run) server(id string) *api.ImportServer {
	i := slices.IndexFunc(x.imp.Servers, func(s api.ImportServer) bool { return s.SourceID == id })
	if i < 0 {
		return nil
	}
	return &x.imp.Servers[i]
}

func (x *run) view() api.Import {
	x.mu.Lock()
	defer x.mu.Unlock()
	out := x.imp
	out.Users, out.Servers, out.Warnings = slices.Clone(out.Users), slices.Clone(out.Servers), slices.Clone(out.Warnings)
	for i := range out.Servers {
		out.Servers[i].Warnings = slices.Clone(out.Servers[i].Warnings)
	}
	return out
}

// save writes the present state down, for a panel that is restarted. It also
// works while the run is being cancelled.
func (x *run) save() error {
	x.mu.Lock()
	defer x.mu.Unlock()
	saved := store.Import{Import: x.imp}
	if x.imp.State == "running" || x.imp.State == "failed" {
		var err error
		if saved.SealedJob, err = x.s.seal(x.job); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(x.s.ctx), saveTime)
	defer cancel()
	if err := x.s.Store.UpdateImport(ctx, saved); !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return nil // removed from the list since
}

// change edits the entry of a server and saves it.
func (x *run) change(id string, edit func(*api.ImportServer, *source)) {
	x.mu.Lock()
	edit(x.server(id), x.job.Servers[id])
	x.mu.Unlock()
	if err := x.save(); err != nil {
		slog.Error("saving the progress of an import failed", "import", x.imp.ID, "err", err)
	}
}

func (x *run) work() {
	defer x.s.drop(x)
	x.createUsers()
	var wg sync.WaitGroup
	slots := make(chan struct{}, atOnce)
	for _, c := range x.choices {
		slots <- struct{}{}
		if x.ctx.Err() != nil {
			<-slots
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			x.bring(c)
		})
	}
	wg.Wait()

	stopping := x.s.ctx.Err() != nil // the panel stops: recover tells the rest at the next start
	x.mu.Lock()
	if stopping {
		x.mu.Unlock()
		return
	}
	cancelled := x.ctx.Err() != nil
	failed, done := 0, 0
	for i := range x.imp.Servers {
		o := &x.imp.Servers[i]
		if o.State == "waiting" && cancelled {
			o.State, o.Percent = "skipped", -1
		}
		switch {
		case o.State == "failed": // also in an earlier run: as long as one is left, the keys are needed for another try
			failed++
		case o.State == "done" && slices.ContainsFunc(x.choices, func(c api.ImportServerChoice) bool { return c.SourceID == o.SourceID }):
			done++
		}
	}
	users := 0
	for _, u := range x.imp.Users {
		if u.State == "failed" && slices.Contains(x.users, u.SourceID) {
			users++
		}
	}
	event := ""
	switch {
	case cancelled:
		x.imp.State, x.imp.Error = "cancelled", ""
	case failed+users > 0:
		x.imp.State, event = "failed", "import.failed"
		var parts []string
		if failed > 0 {
			parts = append(parts, count(failed, "server", "servers"))
		}
		if users > 0 {
			parts = append(parts, count(users, "user", "users"))
		}
		x.imp.Error = fmt.Sprintf("%s could not be brought over. The others are fine. The reasons are below; run those again when they are solved.", strings.Join(parts, " and "))
	default:
		x.imp.State, x.imp.Error, event = "done", "", "import.done"
	}
	imp := x.imp
	x.mu.Unlock()
	if err := x.save(); err != nil {
		slog.Error("saving the end of an import failed", "import", imp.ID, "err", err)
	}
	if event != "" {
		x.s.record(x.s.ctx, x.actor, event, imp, map[string]any{"servers": done, "failed": failed + users})
	}
}

// ---------- users ----------

func (x *run) createUsers() {
	for _, id := range x.users {
		if x.ctx.Err() != nil {
			return
		}
		x.mu.Lock()
		i := slices.IndexFunc(x.imp.Users, func(u api.ImportUser) bool { return u.SourceID == id })
		u := x.imp.Users[i]
		x.mu.Unlock()
		userID, created, err := x.user(u)
		x.mu.Lock()
		have := &x.imp.Users[i]
		switch {
		case err != nil:
			have.State, have.Error = "failed", explain(err)
		case created:
			have.State, have.UserID, have.Error = "created", userID, ""
		default:
			have.State, have.UserID, have.Error = "exists", userID, ""
		}
		x.mu.Unlock()
	}
	if err := x.save(); err != nil {
		slog.Error("saving the progress of an import failed", "import", x.imp.ID, "err", err)
	}
}

// user finds the account with this email address or creates one that nobody
// can sign in to before an admin hands out a password link.
func (x *run) user(u api.ImportUser) (id string, created bool, err error) {
	if have, err := x.s.Store.FindUser(x.ctx, u.Email); err == nil && strings.Contains(u.Email, "@") {
		return have.ID, false, nil
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return "", false, err
	}
	name, err := x.freeName(u.Username)
	if err != nil {
		return "", false, err
	}
	made, err := auth.CreateUser(x.ctx, x.s.Store, api.CreateUserRequest{Username: name, Email: u.Email, Role: "user",
		Password: rand.Text() + rand.Text()})
	if err != nil {
		return "", false, err
	}
	x.s.Recorder.Record(x.ctx, x.actor, "user.create", nil, map[string]any{"user_id": made.ID, "username": made.Username, "role": made.Role})
	return made.ID, true, nil
}

var (
	notName   = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
	nameStart = regexp.MustCompile(`^[^A-Za-z0-9]+`)
)

// freeName makes a username that fits our rules and nobody has.
func (x *run) freeName(old string) (string, error) {
	name := nameStart.ReplaceAllString(notName.ReplaceAllString(old, "-"), "")
	name = strings.TrimRight(name[:min(len(name), 32)], "-.")
	if len(name) < 2 {
		name = "user-" + name
		name = strings.TrimRight(name, "-")
	}
	for n := 1; ; n++ {
		try := name
		if n > 1 {
			suffix := "-" + strconv.Itoa(n)
			try = name[:min(len(name), 32-len(suffix))] + suffix
		}
		if _, err := x.s.Store.FindUser(x.ctx, try); errors.Is(err, store.ErrNotFound) {
			return try, nil
		} else if err != nil {
			return "", err
		}
	}
}

// ---------- servers ----------

// explain is the sentence a person reads about an error.
func explain(err error) string {
	var h *httpx.Error
	var r *remoteError
	switch {
	case errors.As(err, &r):
		return r.Message
	case errors.As(err, &h):
		for _, k := range slices.Sorted(maps.Keys(h.Body.Fields)) {
			return h.Body.Message + " " + h.Body.Fields[k]
		}
		return h.Body.Message
	case errors.Is(err, context.DeadlineExceeded):
		return "It took too long."
	}
	slog.Error("an import failed", "err", err)
	return "Something went wrong on the panel. The log has details."
}

func (x *run) bring(c api.ImportServerChoice) {
	err := x.move(c)
	if err != nil && x.s.ctx.Err() != nil {
		return // recover tells what happened
	}
	cancelled := x.ctx.Err() != nil
	x.change(c.SourceID, func(o *api.ImportServer, _ *source) {
		if err == nil {
			o.State, o.Percent, o.Error = "done", 100, ""
			return
		}
		o.State, o.Percent = "failed", -1
		if o.Error = explain(err); cancelled {
			o.Error = "The import was cancelled."
		}
		if o.ServerID != "" {
			o.Error += " " + "The server exists here without all of its files and stays suspended."
		}
	})
}

func (x *run) move(c api.ImportServerChoice) error {
	x.mu.Lock()
	plan, src := *x.server(c.SourceID), *x.job.Servers[c.SourceID]
	t, names, ok := x.s.proposal(x.ctx, x.job, c.TemplateID)
	x.mu.Unlock()
	if !ok {
		return httpx.Conflict("The chosen template does not exist any more.")
	}
	converted, complete := names != nil, false
	m, key := matchFor(t.ID), ""
	var program remoteFile // as it is there
	if c.Files {           // before anything is made here
		there, err := listRoot(x.ctx, x.remote, src.UUID)
		if status(err) == http.StatusConflict && src.Suspended {
			return httpx.Conflict("The old panel hands out no files of a suspended server. Lift the suspension there and run it again; it will still be suspended here.")
		} else if err != nil {
			return err
		}
		// A template that only fetches the game would fetch one that the files
		// replace. With "latest" that is a newer one, which may not even install:
		// it can need a newer Java than the server had so far.
		// Its own egg names the JAR that it starts. That one is not always there:
		// newer versions of Forge start without it.
		name := cmp.Or(m.jar, m.program)
		if converted {
			name = ownJar(src)
		}
		if name != "" {
			if i := slices.IndexFunc(there, func(f remoteFile) bool { return f.Name == name && (f.Size > 0 || f.Link) }); i >= 0 {
				program = there[i]
			}
		}
		complete = !converted && m.jar != "" && program.Name != ""
		key = worldVersion(t, names)
		if key != "" && !converted && program.Name == "" && !fixed(settle(t, names, &src).variables[key]) {
			return httpx.Conflict("Nobody knows which version its world needs: its settings name none, and the program of this template is not among its files." + " " +
				"The newest version would convert the world for good." + " " + "Set the real version on the old panel and make a new plan.")
		}
	}
	// The image of an egg holds programs that are not in its files, but the
	// server itself is complete.
	prepared := c.Files && (converted || complete)
	id, err := x.create(c, plan, src, t, names, prepared, key)
	if err != nil {
		return err
	}
	if err := x.installed(id); err != nil {
		return err
	}
	variables := map[string]string{}
	if c.Files {
		// An earlier try without files, or of another choice, may have installed
		// one of its own. It must not pass for the one that comes along.
		if prepared && program.Name != "" {
			if err := x.s.Servers.FileOp(x.ctx, id, api.FileOp{Op: "delete", Paths: []string{"/" + program.Name}}); err != nil && !isNotFound(err) {
				return err
			}
		}
		if err := x.files(c.SourceID, id); err != nil {
			return err
		}
		if program.Name != "" {
			if err := x.arrived(id, program, prepared); err != nil {
				return err
			}
		}
		if !converted {
			if variables, err = x.settings(c.SourceID, id, t); err != nil {
				return err
			}
		}
		if key != "" {
			jar := m.jar
			if converted { // only the one that came along; another may be left from an earlier try
				jar = program.Name
			}
			if key, err = x.version(c.SourceID, id, key, jar, t, prepared, variables); err != nil {
				return err
			}
		}
	}
	return x.s.Servers.MoveInDone(x.ctx, id, variables, src.Suspended, key)
}

// ownJar returns the JAR that a server with an egg of its own starts, as a path
// in its directory, or "".
func ownJar(src source) string {
	return strings.TrimPrefix(path.Clean("/"+src.Env["SERVER_JARFILE"]), "/")
}

// arrived makes sure that the program of a server came along. Being in the list
// of the old panel is not enough: its egg may keep a file out of archives, and
// a link may lead out of the server's directory. alone says that nothing else
// can have put it there.
func (x *run) arrived(id string, program remoteFile, alone bool) error {
	_, size, err := x.s.Servers.OpenFile(x.ctx, id, "/"+program.Name)
	if err != nil {
		return err
	}
	if size == 0 || !alone && !program.Link && size != program.Size {
		return httpx.Conflict("%s did not come along, or not as it is there."+" "+
			"Without it the server would need a new one, and a newer version converts its world for good."+" "+
			"Look at the file on the old panel and run it again.", program.Name)
	}
	return nil
}

// version finds out which Minecraft the files are of, and has the server stay
// with that. It returns key as long as nobody knows, see api.ServerDetail.
func (x *run) version(sourceID, id, key, jar string, t template.Template, prepared bool, variables map[string]string) (unknown string, err error) {
	srv, err := x.s.Store.GetServer(x.ctx, id, "")
	if err != nil {
		return "", err
	}
	version := ""
	if jar != "" {
		r, size, err := x.s.Servers.OpenFile(x.ctx, id, "/"+jar)
		if err != nil {
			return "", err
		}
		if size > 0 {
			version = gameVersion(r, size)
		}
		if err := x.ctx.Err(); err != nil {
			return "", err
		}
	}
	say := func(w string) {
		x.change(sourceID, func(o *api.ImportServer, _ *source) { addWarnings(&o.Warnings, w) })
	}
	had := srv.Variables[key]
	if _, bad := t.CheckVariables(map[string]string{key: version}, true); version == "" || bad[key] != "" {
		if !prepared && fixed(had) {
			return "", nil // that one was installed here just now
		}
		say("Nobody can tell from its files which version of Minecraft it has. Fill it in when you reinstall the server; until then nothing newer is fetched without asking you.")
		return key, nil
	}
	if t.Addons != nil && t.Addons.VersionFile != "" {
		if err := x.s.Servers.WriteFile(x.ctx, id, "/"+t.Addons.VersionFile, version+"\n"); err != nil {
			return "", err
		}
	}
	if variables[key] = version; had != version {
		say(fmt.Sprintf("It has Minecraft %s, as its own files say. That is in its settings now instead of %q, so reinstalling it does not change the version.", version, had))
	}
	return "", nil
}

// create makes the server, or takes the one that an earlier try left.
func (x *run) create(c api.ImportServerChoice, plan api.ImportServer, src source, t template.Template, names map[string]string, prepared bool, version string) (string, error) {
	x.change(c.SourceID, func(o *api.ImportServer, _ *source) { o.State = "creating" })
	if plan.ServerID != "" {
		have, err := x.s.Store.GetServer(x.ctx, plan.ServerID, "")
		if err == nil {
			if have.TemplateID != t.ID {
				return "", httpx.Conflict("An earlier try made this server here with another template. Delete it first.")
			}
			// Some of its files may be here already, and an ordinary installation
			// would put the newest version next to them.
			if have.UnknownVersion != "" && !c.Files {
				return "", httpx.Conflict("An earlier try may have brought some of the files of this server already. Run it again with its files, or delete the server here first.")
			}
			if version != "" && have.UnknownVersion != version { // an earlier try was without files
				if err := x.s.Servers.VersionUnknown(x.ctx, have.ID, version); err != nil {
					return "", err
				}
			}
			if state, _, err := x.s.Servers.MoveInState(x.ctx, have.ID); err != nil {
				return "", err
			} else if state == "installing" {
				return have.ID, nil
			}
			return have.ID, x.s.Servers.InstallMoveIn(x.ctx, have.ID, prepared)
		}
		if !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
	}
	if names != nil {
		if err := x.saveTemplate(t); err != nil {
			return "", err
		}
	}
	owner, note, err := x.owner(src.OwnerID, plan.Owner)
	if err != nil {
		return "", err
	}
	set := settle(t, names, &src)
	name, problem := httpx.CleanName(plan.Name)
	if problem != "" {
		name = "Server " + plan.SourceID
	}
	m := servers.MoveIn{Template: t, Prepared: prepared, Version: version, CreateServerRequest: api.CreateServerRequest{
		Name: name, Description: src.Description, NodeID: c.NodeID, OwnerID: owner, Limits: src.Limits, Variables: set.variables, Ports: set.ports}}
	if names != nil {
		m.Start = src.OwnStart
	}
	id, lost, err := x.s.Servers.CreateMoveIn(x.ctx, x.actor, m)
	if id != "" {
		x.change(c.SourceID, func(o *api.ImportServer, _ *source) {
			o.ServerID = id
			addWarnings(&o.Warnings, set.warnings...)
			if note != "" {
				addWarnings(&o.Warnings, note)
			}
			for _, p := range lost {
				addWarnings(&o.Warnings, fmt.Sprintf("Its %s port %d is taken on the new node, so it got another one.", p, set.ports[p]))
			}
			addWarnings(&o.Warnings, x.strayPorts(id)...)
		})
	}
	return id, err
}

// strayPorts warns about ports that came along although the node keeps to
// others: its firewall may only let those in.
func (x *run) strayPorts(id string) (warnings []string) {
	srv, err := x.s.Store.GetServer(x.ctx, id, "")
	if err != nil {
		return nil // deleted meanwhile; the next step says so
	}
	n, err := x.s.Store.GetNode(x.ctx, srv.NodeID)
	if err != nil {
		return nil
	}
	for _, p := range srv.Ports {
		if p.Port < n.PortStart || p.Port > n.PortEnd {
			warnings = append(warnings, fmt.Sprintf("It kept its %s port %d, which is outside the range of the node, %d to %d. Make sure the firewall there lets it in.", p.Name, p.Port, n.PortStart, n.PortEnd))
		}
	}
	return warnings
}

// saveTemplate puts a converted egg among the templates, once.
func (x *run) saveTemplate(t template.Template) error {
	if _, err := x.s.Templates.Get(x.ctx, t.ID); err == nil {
		return nil // freeID made sure that it is the same, or an earlier server brought it
	} else if !isNotFound(err) {
		return err
	}
	body, err := template.Marshal(t)
	if err != nil {
		return err
	}
	if err := x.s.Store.SaveTemplate(x.ctx, store.Template{ID: t.ID, Body: string(body)}); err != nil {
		return err
	}
	x.s.Recorder.Record(x.ctx, x.actor, "template.import", nil, map[string]any{"template_id": t.ID, "name": t.Name})
	return nil
}

// owner is who gets the server: its owner there if that account is here by now.
func (x *run) owner(sourceID, name string) (id, note string, err error) {
	x.mu.Lock()
	i := slices.IndexFunc(x.imp.Users, func(u api.ImportUser) bool { return u.SourceID == sourceID })
	if i >= 0 {
		id = x.imp.Users[i].UserID
	}
	x.mu.Unlock()
	if id != "" {
		if _, err = x.s.Store.GetUser(x.ctx, id); err == nil {
			return id, "", nil
		} else if !errors.Is(err, store.ErrNotFound) {
			return "", "", err
		}
	}
	return x.actor.UserID, fmt.Sprintf("Its owner %q was not brought over, so the server belongs to %s.", name, x.actor.Name), nil
}

// installed waits until the node has installed the server.
func (x *run) installed(id string) error {
	ctx, cancel := context.WithTimeout(x.ctx, installTime)
	defer cancel()
	var away time.Time
	for {
		state, problem, err := x.s.Servers.MoveInState(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			return httpx.Conflict("The new server was deleted meanwhile.")
		}
		if err != nil {
			return err
		}
		switch state {
		case "installing":
			away = time.Time{}
		case "install_failed":
			return httpx.Conflict("The installation failed: %s", problem)
		case "unknown":
			if away.IsZero() {
				away = time.Now()
			} else if time.Since(away) > awayTime {
				return httpx.Conflict("The node of the new server is not connected.")
			}
		default:
			return nil
		}
		if err := sleep(ctx, 500*time.Millisecond); err != nil {
			return err
		}
	}
}

// settings reads the config files that came along, so that the first start does
// not replace what they say by the defaults of the template.
func (x *run) settings(sourceID, id string, t template.Template) (map[string]string, error) {
	values := map[string]string{}
	var warnings []string
	for _, f := range t.Files {
		content, err := x.s.Servers.ReadFile(x.ctx, id, "/"+f.Path, maxConfig)
		if isNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		found, more := adopt(t, f, content)
		maps.Copy(values, found)
		warnings = append(warnings, more...)
	}
	if len(warnings) > 0 {
		x.change(sourceID, func(o *api.ImportServer, _ *source) { addWarnings(&o.Warnings, warnings...) })
	}
	return values, nil
}
