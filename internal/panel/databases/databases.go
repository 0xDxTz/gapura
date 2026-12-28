// Package databases gives game servers MySQL or MariaDB databases on hosts
// that an admin adds.
package databases

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/nodes"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

const retryEvery = 5 * time.Minute

type Service struct {
	st      *store.Store
	sealer  core.Sealer
	servers core.Servers
	rec     core.Recorder

	wake     chan struct{}
	sweeping sync.Mutex

	// Changes of one database happen one after the other: *sync.Mutex by id.
	changing sync.Map

	mu     sync.Mutex
	errors map[string]string // by host: why leftovers are still there
}

func New(st *store.Store, sealer core.Sealer, s core.Servers, rec core.Recorder) *Service {
	return &Service{st: st, sealer: sealer, servers: s, rec: rec, wake: make(chan struct{}, 1), errors: map[string]string{}}
}

// lock waits for its turn to change a database.
func (s *Service) lock(id string) (unlock func()) {
	m, _ := s.changing.LoadOrStore(id, &sync.Mutex{})
	m.(*sync.Mutex).Lock()
	return m.(*sync.Mutex).Unlock
}

// Wake makes Run look for databases of deleted servers now.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run drops the databases of deleted servers, and those whose host did not
// answer when they were deleted, until ctx ends.
func (s *Service) Run(ctx context.Context) error {
	t := time.NewTicker(retryEvery)
	defer t.Stop()
	for {
		s.sweep(ctx, "")
		select {
		case <-ctx.Done():
			return nil
		case <-s.wake:
		case <-t.C:
		}
	}
}

// sweep tries every leftover once, on one host or on all. A host that does not
// answer is skipped after the first try.
func (s *Service) sweep(ctx context.Context, onlyHost string) {
	s.sweeping.Lock()
	defer s.sweeping.Unlock()
	list, err := s.st.LeftoverDatabases(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("reading leftover databases failed", "err", err)
		}
		return
	}
	failed, done := map[string]string{}, map[string]bool{}
	for _, d := range list {
		if (onlyHost != "" && d.HostID != onlyHost) || failed[d.HostID] != "" {
			continue
		}
		done[d.HostID] = true
		err := s.drop(ctx, d)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			failed[d.HostID] = explain(err)
			slog.Warn("dropping the database of a deleted server failed; it is tried again", "host", d.HostName, "database", d.Name, "err", err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range done {
		delete(s.errors, id)
	}
	for id, msg := range failed {
		s.errors[id] = msg
	}
}

// drop removes a database that no server has any more, from its host and then
// from the list. One that is still being created is waited for: dropped too
// early it would appear afterwards, known to nobody.
func (s *Service) drop(ctx context.Context, d store.Database) error {
	defer s.lock(d.ID)()
	t, err := s.target(ctx, d.HostID)
	if err == nil {
		err = t.drop(ctx, d.Name)
	}
	if err == nil {
		err = s.st.DeleteDatabase(ctx, d.ID)
	}
	if err == nil {
		s.changing.Delete(d.ID)
	}
	return err
}

func (s *Service) target(ctx context.Context, hostID string) (target, error) {
	h, err := s.st.GetDatabaseHost(ctx, hostID)
	if err != nil {
		return target{}, err
	}
	password, err := s.sealer.Open(h.Password)
	return target{h.Host, h.Username, password, h.Port}, err
}

// explain says what is wrong with a host in one sentence, for admins.
func explain(err error) string {
	var e *sqlError
	if !errors.As(err, &e) {
		return "The panel could not use the saved password: " + err.Error() + "."
	}
	switch {
	case e.code == errAccessDenied:
		return "The host refused the username and password."
	case slices.Contains(errNotAllowed, e.code):
		return fmt.Sprintf("This account may not %s. Give it all privileges on *.* with the grant option.", e.doing)
	case e.code == errDatabaseExists || e.code == errUserStatement:
		return "The host already has a database or user of this name."
	case e.doing == "sign in" && e.code == 0:
		return "The host does not answer: " + e.err.Error() + "."
	case e.err != nil:
		return fmt.Sprintf("The host refused to %s: %v.", e.doing, e.err)
	}
	return fmt.Sprintf("The host refused to %s (error %d).", e.doing, e.code)
}

func (s *Service) Routes(r core.Router) {
	r.Handle("GET /api/database-hosts", admin(s.hosts))
	r.Handle("POST /api/database-hosts", admin(s.createHost))
	r.Handle("PATCH /api/database-hosts/{hid}", admin(s.updateHost))
	r.Handle("DELETE /api/database-hosts/{hid}", admin(s.deleteHost))

	r.Handle("GET /api/servers/{id}/databases", s.on(api.PermDatabasesRead, s.list))
	r.Handle("POST /api/servers/{id}/databases", s.on(api.PermDatabasesWrite, s.create))
	r.Handle("DELETE /api/servers/{id}/databases/{did}", s.on(api.PermDatabasesWrite, s.delete))
	r.Handle("POST /api/servers/{id}/databases/{did}/password", s.on(api.PermDatabasesWrite, s.rotate))
}

// ---------- hosts ----------

func admin(h func(http.ResponseWriter, *http.Request, core.Actor) error) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		a, err := core.RequireAdmin(r.Context())
		if err != nil {
			return err
		}
		return h(w, r, a)
	})
}

func (s *Service) view(h store.DatabaseHost) api.DatabaseHost {
	if h.Leftover > 0 {
		s.mu.Lock()
		h.LastError = s.errors[h.ID]
		s.mu.Unlock()
	}
	return h.DatabaseHost
}

func (s *Service) hosts(w http.ResponseWriter, r *http.Request, _ core.Actor) error {
	list, err := s.st.ListDatabaseHosts(r.Context())
	if err != nil {
		return err
	}
	out := make([]api.DatabaseHost, len(list))
	for i, h := range list {
		out[i] = s.view(h)
	}
	return httpx.OK(w, out)
}

func (s *Service) createHost(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	h := store.DatabaseHost{DatabaseHost: api.DatabaseHost{ID: store.NewID(), CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}}
	if err := s.save(r, &h, ""); err != nil {
		return err
	}
	if err := s.st.CreateDatabaseHost(r.Context(), h); err != nil {
		return public(err)
	}
	s.rec.Record(r.Context(), a, "database_host.create", nil, map[string]any{"host_id": h.ID, "name": h.Name})
	return httpx.JSON(w, http.StatusCreated, s.view(h))
}

func (s *Service) updateHost(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	h, err := s.st.GetDatabaseHost(r.Context(), r.PathValue("hid"))
	if err != nil {
		return public(err)
	}
	password, err := s.sealer.Open(h.Password)
	if err != nil {
		slog.Error("the password of a database host cannot be read", "host", h.Name, "err", err)
		password = "" // a new one repairs it
	}
	if err := s.save(r, &h, password); err != nil {
		return err
	}
	if err := s.st.UpdateDatabaseHost(r.Context(), h); err != nil {
		return public(err)
	}
	s.rec.Record(r.Context(), a, "database_host.update", nil, map[string]any{"host_id": h.ID, "name": h.Name})
	s.Wake() // it answers now
	return httpx.OK(w, s.view(h))
}

// save fills h from the request and proves that the login can create what
// servers will ask for. password is the present one.
func (s *Service) save(r *http.Request, h *store.DatabaseHost, password string) error {
	var req api.SaveDatabaseHostRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	fields := map[string]string{}
	name, msg := httpx.CleanName(req.Name)
	if msg != "" {
		fields["name"] = msg
	}
	req.Host, req.PublicHost, req.Username = strings.TrimSpace(req.Host), strings.TrimSpace(req.PublicHost), strings.TrimSpace(req.Username)
	if !nodes.ValidHost(req.Host) {
		fields["host"] = "Enter a host name or IP address without a port."
	}
	if req.PublicHost != "" && !nodes.ValidHost(req.PublicHost) {
		fields["public_host"] = "Enter a host name or IP address without a port, or leave it empty."
	}
	if req.Port == 0 {
		req.Port = 3306
	}
	if req.Port < 1 || req.Port > 65535 {
		fields["port"] = "A port is a number from 1 to 65535."
	}
	if req.Username == "" || len(req.Username) > 128 {
		fields["username"] = "Enter the name of an account that may create databases and users."
	}
	if req.MaxDatabases < 0 || req.MaxDatabases > 1_000_000 {
		fields["max_databases"] = "Must be 0 (no limit) or more."
	}
	// The saved password must not be sent to a place of somebody else's choosing.
	if h.Host != "" && req.Password == "" && (req.Host != h.Host || req.Port != h.Port || req.Username != h.Username) {
		fields["password"] = "Enter the password again, because the address or the username changed."
	}
	if req.Password != "" {
		password = req.Password
	} else if password == "" && fields["password"] == "" {
		fields["password"] = "Enter the password of this account."
	}
	if len(fields) > 0 {
		return httpx.Invalid("Check the highlighted fields.", fields)
	}
	t := target{req.Host, req.Username, password, req.Port}
	if err := t.try(r.Context(), "gapura_test_"+store.NewID()); err != nil {
		slog.Warn("testing a database host failed", "host", req.Host, "err", err)
		msg := explain(err)
		field := "username"
		if code(err) == errAccessDenied {
			field = "password"
		} else if code(err) == 0 {
			field = "host"
		}
		return httpx.Invalid(msg, map[string]string{field: msg})
	}
	sealed, err := s.sealer.Seal(password)
	if err != nil {
		return err
	}
	h.Name, h.Host, h.Port, h.Username, h.Password = name, req.Host, req.Port, req.Username, sealed
	h.PublicHost, h.MaxDatabases = req.PublicHost, req.MaxDatabases
	return nil
}

func (s *Service) deleteHost(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	id := r.PathValue("hid")
	h, err := s.st.GetDatabaseHost(r.Context(), id)
	if err != nil {
		return public(err)
	}
	if h.Leftover > 0 && h.Databases == 0 {
		s.sweep(r.Context(), id) // the last chance to clean up there
		if h, err = s.st.GetDatabaseHost(r.Context(), id); err != nil {
			return public(err)
		}
	}
	if err := s.st.DeleteDatabaseHost(r.Context(), id); err != nil {
		return public(err)
	}
	data := map[string]any{"host_id": h.ID, "name": h.Name}
	if h.Leftover > 0 {
		data["left_behind"] = h.Leftover
	}
	s.rec.Record(r.Context(), a, "database_host.delete", nil, data)
	return httpx.NoContent(w)
}

func public(err error) error {
	var taken *store.TakenError
	switch {
	case errors.Is(err, store.ErrNotFound):
		return httpx.NotFound("Database host")
	case errors.Is(err, store.ErrInUse):
		return httpx.Conflict("Servers still have databases on this host. Delete those first.")
	case errors.As(err, &taken) && taken.Field == "name":
		return &httpx.Error{Status: http.StatusConflict, Body: api.Error{Code: "conflict",
			Message: "Another database host already has this name.", Fields: map[string]string{"name": "Already in use."}}}
	}
	return err
}

// ---------- databases of one server ----------

func (s *Service) on(perm string, h func(http.ResponseWriter, *http.Request, core.Actor, core.ServerRef) error) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		a, ok := core.ActorFrom(r.Context())
		if !ok {
			return httpx.Unauthorized()
		}
		ref, err := s.servers.Authorize(r.Context(), a, r.PathValue("id"), perm)
		if err != nil {
			return err
		}
		return h(w, r, a, ref)
	})
}

// open returns the public form with its password.
func (s *Service) open(d store.Database) (api.Database, error) {
	var err error
	d.Password, err = s.sealer.Open(d.Sealed)
	return d.Database, err
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, a core.Actor, ref core.ServerRef) error {
	ctx := r.Context()
	list, err := s.st.ListDatabases(ctx, ref.ID)
	if err != nil {
		return err
	}
	_, denied := s.servers.Authorize(ctx, a, ref.ID, api.PermDatabasesWrite)
	out := api.DatabaseList{Items: make([]api.Database, len(list)), Hosts: []api.Named{}, Remaining: -1}
	for i, d := range list {
		out.Items[i] = d.Database
		if denied != nil {
			continue
		}
		if out.Items[i], err = s.open(d); err != nil { // still useful without
			slog.Error("the password of a database cannot be read", "database", d.Name, "err", err)
		}
	}
	hosts, err := s.st.ListDatabaseHosts(ctx)
	if err != nil {
		return err
	}
	for _, h := range hosts {
		if h.MaxDatabases == 0 || h.Databases < h.MaxDatabases {
			out.Hosts = append(out.Hosts, api.Named{ID: h.ID, Name: h.Name})
		}
	}
	if !a.Admin {
		owner, err := s.st.GetUser(ctx, ref.OwnerID)
		if err != nil {
			return err
		}
		if !owner.Admin() {
			use, err := s.st.UsageOf(ctx, owner.ID)
			if err != nil {
				return err
			}
			out.Remaining = max(owner.Quota.Databases-use.Databases, 0)
		}
	}
	return httpx.OK(w, out)
}

// MySQL allows 32 characters for a username. "s_", the server's id of 12 and
// "_" leave 17, so a database and its user can share one name.
var namePattern = regexp.MustCompile(`^[a-z0-9_]{1,16}$`)

func (s *Service) create(w http.ResponseWriter, r *http.Request, a core.Actor, ref core.ServerRef) error {
	var req api.CreateDatabaseRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	req.Name = strings.ToLower(strings.TrimSpace(req.Name))
	if !namePattern.MatchString(req.Name) {
		return httpx.Invalid("Check the highlighted fields.", map[string]string{"name": "Use 1 to 16 lower-case letters, digits and underscores."})
	}
	hosts, err := s.st.ListDatabaseHosts(r.Context())
	if err != nil {
		return err
	}
	if len(hosts) == 0 {
		return httpx.Conflict("This panel has no database host yet. An admin can add one.")
	}
	if req.HostID == "" { // the emptiest one that is not full
		slices.SortStableFunc(hosts, func(x, y store.DatabaseHost) int { return x.Databases - y.Databases })
		i := slices.IndexFunc(hosts, func(h store.DatabaseHost) bool { return h.MaxDatabases == 0 || h.Databases < h.MaxDatabases })
		req.HostID = hosts[max(i, 0)].ID
	} else if !slices.ContainsFunc(hosts, func(h store.DatabaseHost) bool { return h.ID == req.HostID }) {
		return httpx.Invalid("This database host does not exist.", map[string]string{"host_id": "Unknown host."})
	}
	// From here on it is carried through even if the browser leaves.
	ctx := context.WithoutCancel(r.Context())
	t, err := s.target(ctx, req.HostID)
	if err != nil {
		return err
	}
	password := newPassword()
	d := store.Database{ServerID: ref.ID, Database: api.Database{ID: store.NewID(), Name: "s_" + ref.ID + "_" + req.Name,
		HostID: req.HostID, CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}}
	d.Username = d.Name
	if d.Sealed, err = s.sealer.Seal(password); err != nil {
		return err
	}
	defer s.lock(d.ID)()
	// Saved first: a database that nobody knows of would stay forever.
	if err := s.st.CreateDatabase(ctx, d, a.Admin); err != nil {
		return refusal(err)
	}
	if err := t.create(ctx, d.Name, password); err != nil {
		slog.Error("creating a database failed", "database", d.Name, "host", req.HostID, "err", err)
		if n := code(err); n == errDatabaseExists || n == errUserStatement {
			err = s.st.DeleteDatabase(ctx, d.ID) // not ours, so never dropped
		} else {
			err = s.st.ReleaseDatabase(ctx, d.ID) // whatever half of it exists goes
			s.Wake()
		}
		return errors.Join(unavailable("The database was not created."), err)
	}
	if d, err = s.st.GetDatabase(ctx, ref.ID, d.ID); errors.Is(err, store.ErrNotFound) {
		s.Wake() // the server was deleted meanwhile, which made this a leftover
		return httpx.NotFound("Server")
	} else if err != nil {
		return err
	}
	s.rec.Record(ctx, a, "database.create", &ref, map[string]any{"database_id": d.ID, "name": d.Name})
	out, err := s.open(d)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

// refusal explains why a database may not be created.
func refusal(err error) error {
	var q *store.QuotaError
	var taken *store.TakenError
	switch {
	case errors.As(err, &q) && q.Limit == 0:
		return httpx.QuotaExceeded("The owner of this server may not have databases. Ask an admin.")
	case errors.As(err, &q):
		return httpx.QuotaExceeded("The owner of this server may have %d databases in total, and has them already.", q.Limit)
	case errors.Is(err, store.ErrNoRoom):
		return httpx.Conflict("This database host is full. Choose another one or ask an admin.")
	case errors.Is(err, store.ErrNotFound):
		return httpx.NotFound("Server or database host")
	case errors.As(err, &taken):
		return httpx.Invalid("This server already has a database of this name, or an old one is still being removed.", map[string]string{"name": "Already in use."})
	}
	return err
}

func unavailable(what string) *httpx.Error {
	return &httpx.Error{Status: http.StatusBadGateway, Body: api.Error{Code: "internal",
		Message: what + " The database host does not work as it should; try again later or ask an admin."}}
}

func (s *Service) find(r *http.Request, ref core.ServerRef) (store.Database, error) {
	d, err := s.st.GetDatabase(r.Context(), ref.ID, r.PathValue("did"))
	if errors.Is(err, store.ErrNotFound) {
		err = httpx.NotFound("Database")
	}
	return d, err
}

// delete always works: when the host does not answer, the database is dropped
// once it does.
func (s *Service) delete(w http.ResponseWriter, r *http.Request, a core.Actor, ref core.ServerRef) error {
	d, err := s.find(r, ref)
	if err != nil {
		return err
	}
	ctx := context.WithoutCancel(r.Context())
	if err := s.st.ReleaseDatabase(ctx, d.ID); err != nil {
		return err
	}
	data := map[string]any{"database_id": d.ID, "name": d.Name}
	if err := s.drop(ctx, d); err != nil {
		slog.Warn("dropping a database failed; it is tried again", "database", d.Name, "host", d.HostName, "err", err)
		data["dropped"] = "when the host answers"
		s.Wake()
	}
	s.rec.Record(ctx, a, "database.delete", &ref, data)
	return httpx.NoContent(w)
}

func (s *Service) rotate(w http.ResponseWriter, r *http.Request, a core.Actor, ref core.ServerRef) error {
	d, err := s.find(r, ref)
	if err != nil {
		return err
	}
	// Or of two changes at once, one could win on the host and the other here.
	defer s.lock(d.ID)()
	if d, err = s.find(r, ref); err != nil {
		return err
	}
	ctx := context.WithoutCancel(r.Context())
	t, err := s.target(ctx, d.HostID)
	if err != nil {
		return err
	}
	password := newPassword()
	sealed, err := s.sealer.Seal(password)
	if err != nil {
		return err
	}
	if err := t.setPassword(ctx, d.Username, password); err != nil {
		slog.Error("changing the password of a database failed", "database", d.Name, "host", d.HostName, "err", err)
		return unavailable("The password is unchanged.")
	}
	if err := s.st.SetDatabasePassword(ctx, d.ID, sealed); err != nil {
		return err
	}
	s.rec.Record(ctx, a, "database.password", &ref, map[string]any{"database_id": d.ID, "name": d.Name})
	d.Password = password
	return httpx.OK(w, d.Database)
}
