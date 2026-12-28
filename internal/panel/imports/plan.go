package imports

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
	"github.com/0xDxTz/game-panel/internal/template"
)

// lookTime bounds how long a plan looks at each server through the client API.
// Somebody waits for the answer, and proxies give up after a minute.
const lookTime = 40 * time.Second

// job is what an import needs besides the plan people see. Settings of servers
// contain passwords, so it is stored sealed as a whole.
type job struct {
	Flavour flavour            `json:"flavour"`
	Keys    keys               `json:"keys"`
	Hosts   []string           `json:"hosts"` // of the old panel's nodes
	Eggs    map[string]ownEgg  `json:"eggs"`  // converted ones, by the template id they would get
	Servers map[string]*source `json:"servers"`
}

// ownEgg is a converted egg that is not saved as a template until it is used.
type ownEgg struct {
	Template template.Template `json:"template"`
	Names    map[string]string `json:"names"` // see template.ImportServerEgg
}

type source struct {
	UUID        string            `json:"uuid"`
	Description string            `json:"description"`
	OwnerID     string            `json:"owner"` // user there
	Suspended   bool              `json:"suspended"`
	Limits      template.Limits   `json:"limits"`
	Env         map[string]string `json:"env"`
	Port        int               `json:"port"`
	Extra       []int             `json:"extra"` // further ports
	Image       string            `json:"image"`
	Startup     string            `json:"startup"`
	OwnStart    string            `json:"own_start"` // converted, when it is not the egg's
	Consent     bool              `json:"consent"`   // to the Minecraft EULA, given there

	// The temporary archive on the old panel: its name, or while that is not
	// known yet, the archives that were there before.
	Packing bool     `json:"packing"`
	Archive string   `json:"archive"`
	Before  []string `json:"before"`
}

// address accepts what people copy from their browser.
func address(s string) (*url.URL, string) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	switch {
	case err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http"):
		return nil, "Enter the address of the old panel, like https://panel.example.com."
	case u.User != nil:
		return nil, "Leave out the name and password in the address."
	}
	return &url.URL{Scheme: u.Scheme, Host: strings.ToLower(u.Host)}, ""
}

func (s *Service) plan(ctx context.Context, req api.CreateImportRequest) (api.Import, *job, error) {
	fail := func(err error) (api.Import, *job, error) { return api.Import{}, nil, err }
	fields := map[string]string{}
	base, msg := address(req.URL)
	if msg != "" {
		fields["url"] = msg
	}
	k := keys{strings.TrimSpace(req.ApplicationKey), strings.TrimSpace(req.ClientKey)}
	for name, key := range map[string]string{"application_key": k.Application, "client_key": k.Client} {
		switch {
		case key == "" && name == "application_key":
			fields[name] = "Enter an application API key of the old panel."
		case len(key) > 200 || strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }):
			fields[name] = "This is not an API key."
		}
	}
	if strings.HasPrefix(k.Client, "ptla_") || strings.HasPrefix(k.Client, "papp_") {
		fields["client_key"] = "This is an application key. The client key is made under your account in the old panel, API Credentials."
	}
	if strings.HasPrefix(k.Application, "ptlc_") || strings.HasPrefix(k.Application, "pacc_") {
		fields["application_key"] = "This is a client key. The application key is made in the admin area of the old panel, Application API."
	}
	if len(fields) > 0 {
		return fail(httpx.Invalid("Check the highlighted fields.", fields))
	}

	r := newRemote(base, k, s.pace)
	r.limited, r.budget = true, s.budget
	defer r.close()
	users, err := pages[remoteUser](ctx, r, "users")
	if err != nil {
		if status(err) == http.StatusNotFound {
			err = &remoteError{404, "There is no Pterodactyl or Pelican panel at " + base.String() + "."}
		}
		return fail(s.blame(err, "application_key"))
	}
	kind, err := detect(ctx, r)
	if err != nil {
		return fail(s.blame(err, "application_key"))
	}
	if k.Client != "" {
		if err := checkClientKey(ctx, r); err != nil {
			return fail(s.blame(err, "client_key"))
		}
	}
	nodes, err := pages[remoteNode](ctx, r, "nodes")
	if err != nil {
		return fail(s.blame(err, "application_key"))
	}
	servers, err := pages[remoteServer](ctx, r, "servers?include=allocations,subusers,databases")
	if err != nil {
		return fail(s.blame(err, "application_key"))
	}

	imp := api.Import{ID: store.NewID(), URL: base.String(), Panel: kind.Panel, Version: kind.Version, CanFiles: k.Client != "", State: "planned",
		Users: []api.ImportUser{}, Servers: []api.ImportServer{}, CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}
	j := &job{Flavour: kind, Keys: k, Eggs: map[string]ownEgg{}, Servers: map[string]*source{}}

	names, nodeNames := map[int]string{}, map[int]string{}
	admins := 0
	for _, u := range users {
		names[u.ID] = clip(u.Username, 191)
		out := api.ImportUser{SourceID: strconv.Itoa(u.ID), Username: clip(u.Username, 191), Email: clip(u.Email, 254), Admin: u.Admin, State: "new"}
		if u.Admin {
			admins++
		}
		if have, err := s.Store.FindUser(ctx, u.Email); err == nil && strings.Contains(u.Email, "@") {
			out.State, out.UserID = "exists", have.ID
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return fail(err)
		}
		imp.Users = append(imp.Users, out)
	}
	for _, n := range nodes {
		nodeNames[n.ID] = clip(n.Name, 100)
		if n.FQDN != "" {
			j.Hosts = append(j.Hosts, n.FQDN)
		}
	}

	eggs := newEggs(s, r, kind, j)
	for _, srv := range servers {
		out, src := describe(kind, srv)
		out.Owner, out.Node = names[srv.User], nodeNames[srv.Node]
		if srv.Relationships.Allocations.Object == "null_resource" {
			return fail(httpx.Invalid("The application key may not read allocations. Give it read permission for everything and try again.",
				map[string]string{"application_key": "This key may not read allocations."}))
		}
		if err := eggs.assign(ctx, srv, &out, src); err != nil {
			return fail(s.blame(err, "application_key"))
		}
		j.Servers[out.SourceID] = src
		imp.Servers = append(imp.Servers, out)
	}
	if err := s.markDone(ctx, &imp); err != nil {
		return fail(err)
	}
	unseen := 0
	if k.Client != "" {
		unseen = s.look(ctx, r, &imp, j)
	}
	// Only now is it known who accepted the EULA.
	for i := range imp.Servers {
		out := &imp.Servers[i]
		src := j.Servers[out.SourceID]
		if t, names, ok := s.proposal(ctx, j, out.TemplateID); ok {
			addWarnings(&out.Warnings, settle(t, names, src).warnings...)
		}
	}
	imp.Warnings = generalWarnings(base, k, admins, unseen)
	return imp, j, nil
}

func generalWarnings(base *url.URL, k keys, admins, unseen int) []string {
	list := []string{
		"The old panel is only read. The one exception: for each server whose files you bring over, a temporary archive is made there, downloaded and deleted again.",
		"Passwords cannot be taken over. New accounts get none that works; afterwards, hand out a password link for each under Users.",
	}
	if admins > 0 {
		list = append(list, "Everybody becomes an ordinary user here, also the administrators of the old panel.")
	}
	list = append(list,
		"Backups that the old panel made stay there, as do API keys, SSH keys and two-factor codes of its users.",
		"Players need the new address of each server, unless you point its old name to this machine.",
		"New servers are not started. Stop a server on the old panel before you start it here, so that nobody plays on both.")
	if k.Client == "" {
		list = append(list, "Without a client key no files can be brought over, and it is not known which servers are running.")
	}
	if base.Scheme == "http" {
		list = append(list, "The old panel is reached without encryption, so its keys can be read on the way. Delete them there when you are done.")
	}
	if unseen > 0 {
		list = append(list, fmt.Sprintf("There was no time to look closely at %s: whether it is running, its schedules, and whether the Minecraft EULA was accepted.", count(unseen, "server", "servers")))
	}
	return list
}

// blame points an error about a key or the address at its field in the form.
func (s *Service) blame(err error, key string) error {
	var e *remoteError
	if !errors.As(err, &e) {
		return err
	}
	field := "url"
	if e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden {
		field = key
	}
	return httpx.Invalid(e.Message, map[string]string{field: e.Message})
}

func addWarnings(list *[]string, more ...string) {
	for _, w := range more {
		if !slices.Contains(*list, w) {
			*list = append(*list, w)
		}
	}
}

// describe takes over what needs no further question.
func describe(kind flavour, srv remoteServer) (api.ImportServer, *source) {
	out := api.ImportServer{SourceID: strconv.Itoa(srv.ID), Name: clip(srv.Name, 64), MemoryMB: srv.Limits.Memory, DiskMB: srv.Limits.Disk,
		Databases: len(srv.Relationships.Databases.Data), Warnings: []string{}, State: "new", Percent: -1}
	src := &source{UUID: srv.UUID, Description: clip(srv.Description, 1000), OwnerID: strconv.Itoa(srv.User),
		Suspended: srv.Suspended || srv.Status == "suspended", Env: srv.Container.Environment, Image: srv.Container.Image, Startup: srv.Container.Startup, Extra: []int{},
		Limits: template.Limits{MemoryMB: max(srv.Limits.Memory, 0), CPUPercent: max(srv.Limits.CPU, 0), DiskMB: max(srv.Limits.Disk, 0)}}
	if src.Env == nil {
		src.Env = map[string]string{}
	}
	if c := src.Limits.CPUPercent; c > 0 && c < 5 {
		src.Limits.CPUPercent = 5 // less is not possible here
	}
	for k, v := range src.Env {
		if slices.Contains([]string{"EULA", "ACCEPT_EULA", "MINECRAFT_EULA"}, k) && slices.Contains([]string{"true", "1", "yes"}, strings.ToLower(v)) {
			src.Consent = true
		}
	}
	for _, a := range srv.Relationships.Allocations.Data {
		if a.Attributes.ID == srv.Allocation {
			src.Port = a.Attributes.Port
		} else {
			src.Extra = append(src.Extra, a.Attributes.Port)
		}
	}
	slices.Sort(src.Extra)
	src.Extra = slices.Compact(src.Extra)

	switch srv.Status {
	case "installing", "install_failed", "reinstall_failed":
		out.Warnings = append(out.Warnings, "Its installation on the old panel is not complete.")
	case "restoring_backup":
		out.Warnings = append(out.Warnings, "The old panel is restoring a backup of it. Wait until that is done.")
	}
	if src.Suspended {
		w := "It is suspended there and will be suspended here."
		if kind.Panel == "pterodactyl" { // Pelican lets administrators
			w += " Pterodactyl hands out no files of a suspended server: to bring them over, lift the suspension there while the import runs."
		}
		out.Warnings = append(out.Warnings, w)
	}
	if n := out.Databases; n > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("Its %s and what is inside do not come along. Create new ones here, which needs a database host, and copy the contents with a dump.", count(n, "database", "databases")))
	}
	if n := len(srv.Relationships.Subusers.Data); n > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("%s access to it there. Invite them here as members again.", count(n, "other person has", "other people have")))
	}
	return out, src
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// ---------- eggs ----------

// eggs converts every egg once, however many servers use it.
type eggs struct {
	s    *Service
	r    *remote
	kind flavour
	job  *job
	seen map[int]*seenEgg
}

type seenEgg struct {
	egg      remoteEgg
	id       string // in job.Eggs, or ""
	err      error  // why it cannot be converted
	warnings []string
}

func newEggs(s *Service, r *remote, kind flavour, j *job) *eggs {
	return &eggs{s, r, kind, j, map[int]*seenEgg{}}
}

func (e *eggs) get(ctx context.Context, nest, id int) (*seenEgg, error) {
	if have := e.seen[id]; have != nil {
		return have, nil
	}
	egg, err := readEgg(ctx, e.r, e.kind, nest, id)
	if err != nil {
		if status(err) != http.StatusNotFound && status(err) < 500 {
			return nil, err
		}
		egg.Name = "?"
	}
	out := &seenEgg{egg: egg, err: err}
	e.seen[id] = out
	if err != nil {
		return out, nil
	}
	file, err := egg.file("")
	if err != nil {
		out.err = err
		return out, nil
	}
	t, names, warnings, err := template.ImportServerEgg(file)
	if err != nil {
		out.err = err
		return out, nil
	}
	keepNames(&t, names)
	if t.ID, err = e.s.freeID(ctx, t, e.job.Eggs); err != nil {
		return nil, err
	}
	out.id = t.ID
	e.job.Eggs[t.ID] = ownEgg{t, names}
	install := false
	for _, w := range warnings {
		switch {
		case strings.HasPrefix(w, "Eggs do not say how much memory"): // the server does
		case strings.HasPrefix(w, "The install script"):
			install = true
		default:
			out.warnings = append(out.warnings, w)
		}
	}
	if install {
		out.warnings = append(out.warnings, "Its files come along, so nothing has to be installed. Reinstalling it here may fail: the egg's install script expects Docker.")
	}
	return out, nil
}

// keepNames gives the game the old names of its settings too. The start command
// does without, but scripts among the files that come along may use them.
func keepNames(t *template.Template, names map[string]string) {
	env := maps.Clone(t.Env)
	if env == nil {
		env = map[string]string{}
	}
	old := maps.Clone(names)
	maps.Copy(old, map[string]string{"SERVER_PORT": "PORT", "SERVER_IP": "BIND_IP", "SERVER_MEMORY": "MEMORY_MB", "P_SERVER_UUID": "SERVER_ID"})
	for from, to := range old {
		if _, taken := env[from]; from != to && !taken {
			env[from] = "{{" + to + "}}"
		}
	}
	before := t.Env
	if t.Env = env; t.Validate() != nil { // a name that no environment can have
		t.Env = before
	}
}

// freeID finds an id that no other template has. An earlier import of the same
// egg left one that can be used again.
func (s *Service) freeID(ctx context.Context, t template.Template, taken map[string]ownEgg) (string, error) {
	base := t.ID
	for n := 1; ; n++ {
		t.ID = base
		if n > 1 {
			t.ID = strings.Trim(base[:min(len(base), 58)], "-") + "-" + strconv.Itoa(n)
		}
		if _, ok := taken[t.ID]; ok {
			continue
		}
		have, err := s.Templates.Get(ctx, t.ID)
		if isNotFound(err) {
			return t.ID, nil
		}
		if err != nil {
			var e *httpx.Error
			if errors.As(err, &e) { // it exists but does not work any more
				continue
			}
			return "", err
		}
		a, err1 := template.Marshal(have)
		b, err2 := template.Marshal(t)
		if err1 == nil && err2 == nil && bytes.Equal(a, b) {
			return t.ID, nil
		}
	}
}

func isNotFound(err error) bool {
	var e *httpx.Error
	return errors.Is(err, store.ErrNotFound) || (errors.As(err, &e) && e.Status == http.StatusNotFound)
}

// assign proposes a template for one server.
func (e *eggs) assign(ctx context.Context, srv remoteServer, out *api.ImportServer, src *source) error {
	egg, err := e.get(ctx, srv.Nest, srv.Egg)
	if err != nil {
		return err
	}
	out.Egg = clip(egg.egg.Name, 128)
	if id := propose(egg.egg, src); id != "" {
		if t, err := e.s.Templates.Get(ctx, id); err == nil {
			out.TemplateID, out.TemplateName = t.ID, t.Name
			e.limits(t, out, src)
			return nil
		}
	}
	if egg.id == "" {
		out.Warnings = append(out.Warnings, fmt.Sprintf("Its egg cannot be converted (%s). Choose a template for it.", clip(egg.err.Error(), 200)))
		return nil
	}
	own := e.job.Eggs[egg.id]
	out.TemplateID, out.TemplateName, out.Converted = own.Template.ID, own.Template.Name, true
	out.Warnings = append(out.Warnings, egg.warnings...)
	e.limits(own.Template, out, src)
	if src.Startup != "" && src.Startup != egg.egg.Startup {
		if src.OwnStart = ownStart(egg.egg, own.Template, src.Startup); src.OwnStart == "" {
			out.Warnings = append(out.Warnings, "It has its own start command there, which cannot be converted. Compare the start command here before you start it.")
		}
	}
	return nil
}

func (e *eggs) limits(t template.Template, out *api.ImportServer, src *source) {
	if src.Limits.MemoryMB == 0 {
		src.Limits.MemoryMB = t.Limits.MemoryMB
		out.Warnings = append(out.Warnings, fmt.Sprintf("It has no memory limit there. Here every server has one; it gets %d MB, which you can change.", t.Limits.MemoryMB))
	}
	src.Limits.MemoryMB = max(src.Limits.MemoryMB, 64)
}

// ownStart converts the start command of one server. It has to do with the
// variables that the converted egg has.
func ownStart(egg remoteEgg, t template.Template, startup string) string {
	file, err := egg.file(startup)
	if err != nil {
		return ""
	}
	own, _, _, err := template.ImportServerEgg(file)
	if err != nil || len(own.Variables) != len(t.Variables) || own.Runtime != t.Runtime {
		return ""
	}
	return own.Start
}

// proposal finds a template by the id used in the plan.
func (s *Service) proposal(ctx context.Context, j *job, id string) (t template.Template, names map[string]string, ok bool) {
	if own, ok := j.Eggs[id]; ok {
		if own.Names == nil {
			own.Names = map[string]string{}
		}
		return own.Template, own.Names, true
	}
	if id == "" {
		return t, nil, false
	}
	t, err := s.Templates.Get(ctx, id)
	return t, nil, err == nil
}

// ---------- a closer look ----------

// look asks for what only the client API knows, the most important first, and
// returns how many servers were left out for lack of time.
func (s *Service) look(ctx context.Context, r *remote, imp *api.Import, j *job) int {
	ctx, cancel := context.WithTimeout(ctx, lookTime)
	defer cancel()
	var mu sync.Mutex
	unseen := map[int]bool{}
	each := func(want func(i int) bool, ask func(i int, src *source) (func(*api.ImportServer), error)) {
		var wg sync.WaitGroup
		slots := make(chan struct{}, 4)
		for i := range imp.Servers {
			if !want(i) {
				continue
			}
			slots <- struct{}{}
			wg.Go(func() {
				defer func() { <-slots }()
				note, err := ask(i, j.Servers[imp.Servers[i].SourceID])
				mu.Lock()
				defer mu.Unlock()
				switch s := status(err); {
				case s >= 500:
					addWarnings(&imp.Servers[i].Warnings, "Its node on the old panel does not answer. Files can only be brought over while it is on.")
				case s >= 400 && s != http.StatusTooManyRequests: // not in this state, for example while it is installed
				case err != nil:
					unseen[i] = true
				default:
					note(&imp.Servers[i])
				}
			})
		}
		wg.Wait()
	}
	all := func(int) bool { return true }
	each(all, func(_ int, src *source) (func(*api.ImportServer), error) {
		yes, err := isRunning(ctx, r, src.UUID)
		return func(o *api.ImportServer) {
			if o.Running = yes; yes {
				o.Warnings = append(o.Warnings, "It is running there. Files may change while they are packed, so stop it first for a clean copy.")
			}
		}, err
	})
	each(func(i int) bool {
		t, _, ok := s.proposal(ctx, j, imp.Servers[i].TemplateID)
		_, asks := variable(t, "EULA")
		return !ok || asks || t.Category == "minecraft"
	}, func(_ int, src *source) (func(*api.ImportServer), error) {
		yes, err := eulaAccepted(ctx, r, src.UUID)
		return func(*api.ImportServer) { src.Consent = src.Consent || yes }, err
	})
	each(all, func(_ int, src *source) (func(*api.ImportServer), error) {
		n, err := countSchedules(ctx, r, src.UUID)
		return func(o *api.ImportServer) {
			if n > 0 {
				o.Warnings = append(o.Warnings, fmt.Sprintf("Its %s not taken over. Set them up here again.", count(n, "schedule is", "schedules are")))
			}
		}, err
	})
	return len(unseen)
}

// markDone recognises servers that an earlier import brought over, or began to.
func (s *Service) markDone(ctx context.Context, imp *api.Import) error {
	earlier, err := s.Store.ListImports(ctx)
	if err != nil {
		return err
	}
	for _, e := range earlier {
		if e.URL != imp.URL {
			continue
		}
		for _, old := range e.Servers {
			here, err := s.Store.GetServer(ctx, old.ServerID, "")
			if err != nil {
				continue
			}
			for i := range imp.Servers {
				o := &imp.Servers[i]
				if o.SourceID != old.SourceID || o.State == "done" {
					continue
				}
				if old.State == "failed" && here.Suspended {
					addWarnings(&o.Warnings, "An earlier import left this server here without all of its files. Delete that one first, or there will be two.")
				} else if old.State == "done" {
					o.State, o.ServerID, o.Percent = "done", old.ServerID, 100
					o.Warnings = append(o.Warnings, "An earlier import brought it over already.")
				}
			}
		}
	}
	return nil
}
