// Package servers implements everything about game servers that the panel
// decides: who may do what, where a server runs and with which settings. The
// work itself happens on nodes.
package servers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/auth"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/storage"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/template"
)

const (
	callTimeout   = 30 * time.Second
	deleteTimeout = 2 * time.Minute
)

// Everything lists all permissions, in the order they are shown.
var Everything = []string{
	api.PermConsoleRead, api.PermConsoleWrite, api.PermPower,
	api.PermFilesRead, api.PermFilesWrite, api.PermBackupsRead, api.PermBackupsWrite,
	api.PermSchedulesRead, api.PermSchedulesWrite, api.PermDatabasesRead, api.PermDatabasesWrite,
	api.PermSettingsRead, api.PermSettingsWrite,
	api.PermActivityRead, api.PermMembersManage,
}

type Options struct {
	Store     *store.Store
	Nodes     *nodes.Service
	Recorder  core.Recorder
	Templates interface {
		Get(ctx context.Context, id string) (template.Template, error)
		Builtin(id string) (t template.Template, ok bool)
	}
	Auth interface {
		Revalidate(ctx context.Context, p auth.Principal) (core.Actor, error)
	}
	// Deleted is called after a server is gone, with its id.
	Deleted   func(id string)
	PublicURL string
	SFTPPort  int // 0 = SFTP is off
	Storage   *storage.Service
}

type Service struct {
	Options
	ctx context.Context // ends when the panel stops
	hub hub

	moves      moves
	began      time.Time
	worldOwned func(importID string) bool // see OwnWorlds
	completing sync.Map                   // ids of backups whose upload is being completed

	mu     sync.Mutex
	status map[string]*status // by server id; nodes are the truth, this is the last they said
}

type status struct {
	nodeID string
	nodeapi.ServerStatus
	installing bool      // the install is on its way to the node
	since      time.Time // when the game started, by the panel's clock; zero = not known
	history    history
	reports    core.Pace
	network    nodeapi.ServerNetwork
	check      check
	tried      time.Time // last check from outside, however it ended
}

var (
	_ core.Servers = (*Service)(nil)
	_ nodes.Hooks  = (*Service)(nil)
)

func New(ctx context.Context, o Options) *Service {
	s := &Service{Options: o, ctx: ctx, began: time.Now(), status: map[string]*status{}}
	s.hub.init()
	s.moves.list = map[string]*move{}
	s.stopTransfers()
	o.Nodes.Attach(s)
	return s
}

// ---------- access ----------

// permissions returns nil when the actor may not even know the server exists.
func permissions(a core.Actor, srv store.Server) []string {
	if a.System() || a.Admin || a.UserID == srv.OwnerID {
		return Everything
	}
	return srv.MemberPermissions
}

func (s *Service) access(ctx context.Context, a core.Actor, id, perm string) (store.Server, []string, error) {
	srv, err := s.Store.GetServer(ctx, id, a.UserID)
	if errors.Is(err, store.ErrNotFound) {
		return srv, nil, httpx.NotFound("Server")
	}
	if err != nil {
		return srv, nil, err
	}
	perms := permissions(a, srv)
	if perms == nil {
		return srv, nil, httpx.NotFound("Server")
	}
	if perm != "" && !slices.Contains(perms, perm) {
		return srv, nil, httpx.Forbidden("You need the %q permission on this server.", perm)
	}
	return srv, perms, s.locked(a, srv, perm)
}

func (s *Service) ref(srv store.Server) core.ServerRef {
	return core.ServerRef{ID: srv.ID, Name: srv.Name, NodeID: srv.NodeID, OwnerID: srv.OwnerID, State: s.state(srv)}
}

// Authorize implements core.Servers.
func (s *Service) Authorize(ctx context.Context, a core.Actor, id, perm string) (core.ServerRef, error) {
	srv, _, err := s.access(ctx, a, id, perm)
	if err != nil {
		return core.ServerRef{}, err
	}
	return s.ref(srv), nil
}

func (s *Service) record(ctx context.Context, a core.Actor, event string, srv store.Server, data map[string]any) {
	s.Recorder.Record(ctx, a, event, &core.ServerRef{ID: srv.ID, Name: srv.Name, NodeID: srv.NodeID, OwnerID: srv.OwnerID}, data)
}

// ---------- actions shared by the API, schedules and the console ----------

// Power implements core.Servers.
func (s *Service) Power(ctx context.Context, a core.Actor, id, action string) error {
	srv, _, err := s.access(ctx, a, id, api.PermPower)
	if err != nil {
		return err
	}
	if !slices.Contains(core.PowerActions, action) {
		return httpx.Invalid("The action must be start, stop, restart or kill.", map[string]string{"action": "Unknown action."})
	}
	if action == "start" || action == "restart" {
		if srv.Suspended {
			return httpx.Conflict("This server is suspended. Only an admin can lift that.")
		}
		if srv.InstallError != "" {
			return httpx.Conflict("This server is not installed yet. Reinstall it first.")
		}
		if srv.Moving() {
			return httpx.Conflict("This server is moving to another node. Wait until it has arrived.")
		}
	}
	if err := s.post(ctx, srv, "/power", api.PowerRequest{Action: action}); err != nil {
		return err
	}
	s.record(ctx, a, "server.power", srv, map[string]any{"action": action})
	return nil
}

// Command implements core.Servers.
func (s *Service) Command(ctx context.Context, a core.Actor, id, command string) error {
	srv, _, err := s.access(ctx, a, id, api.PermConsoleWrite)
	if err != nil {
		return err
	}
	switch {
	case strings.TrimSpace(command) == "":
		err = errors.New("Type a command first.") //nolint:staticcheck // shown to people
	case len(command) > 4096:
		err = errors.New("This command is too long.") //nolint:staticcheck
	case strings.ContainsAny(command, "\r\n\x00"):
		err = errors.New("Send one line at a time.") //nolint:staticcheck
	}
	if err != nil {
		return httpx.Invalid(err.Error(), map[string]string{"command": err.Error()})
	}
	if err := s.post(ctx, srv, "/command", api.CommandRequest{Command: command}); err != nil {
		return err
	}
	s.record(ctx, a, "server.command", srv, map[string]any{"command": command})
	return nil
}

func (s *Service) post(ctx context.Context, srv store.Server, path string, body any) error {
	c, err := s.Nodes.Client(srv.NodeID, srv.NodeName)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return c.Do(ctx, "POST", nodePath(srv.ID)+path, body, nil)
}

func nodePath(id string) string { return "/v1/servers/" + url.PathEscape(id) }

// OpenSFTP implements core.Servers.
func (s *Service) OpenSFTP(ctx context.Context, id string, readOnly bool) (io.ReadWriteCloser, error) {
	srv, err := s.Store.GetServer(ctx, id, "")
	if err != nil {
		return nil, err
	}
	c, err := s.Nodes.Client(srv.NodeID, srv.NodeName)
	if err != nil {
		return nil, err
	}
	path := nodePath(id) + "/sftp"
	if readOnly {
		path += "?read_only=1"
	}
	dialCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	ws, err := c.Dial(dialCtx, path)
	if err != nil {
		return nil, err
	}
	return websocket.NetConn(s.ctx, ws, websocket.MessageBinary), nil
}

// ---------- live state ----------

// Specs implements nodes.Hooks.
func (s *Service) Specs(ctx context.Context, nodeID string) ([]nodeapi.ServerSpec, error) {
	list, err := s.Store.ServersOnNode(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	specs := make([]nodeapi.ServerSpec, len(list))
	for i, srv := range list {
		if specs[i], err = s.spec(srv); err != nil {
			return nil, err
		}
	}
	return specs, nil
}

func (s *Service) spec(srv store.Server) (nodeapi.ServerSpec, error) {
	t, err := srv.Template()
	if err != nil {
		return nodeapi.ServerSpec{}, fmt.Errorf("server %s: %w", srv.ID, err)
	}
	// The server keeps the template it was created with. How the game treats its
	// ports is no choice, though, but something we may have learned since.
	if known, ok := s.Templates.Builtin(srv.TemplateID); ok {
		t = t.WithPortsOf(known)
	}
	start := srv.Start
	if start == "" {
		start = t.Start
	}
	return nodeapi.ServerSpec{ID: srv.ID, Name: srv.Name, Template: t, Start: start, Variables: srv.Variables, Ports: srv.Ports,
		Limits: srv.Limits, AutoStart: srv.AutoStart, CrashRestart: srv.CrashRestart, Suspended: srv.Suspended, SleepMinutes: srv.SleepMinutes,
		WorldImport: srv.WorldImport, Moving: srv.Moving(), Relay: srv.Relay}, nil
}

// CleanUp implements nodes.Hooks. Only ids that this panel noted as deleted
// are removed: a node may hold servers of another panel or of a lost database.
func (s *Service) CleanUp(ctx context.Context, nodeID string, c *nodes.Client, unknown []string) []string {
	pending, err := s.Store.PendingDeletions(ctx, nodeID)
	if err != nil {
		slog.Error("reading pending deletions failed", "err", err)
		return unknown
	}
	for _, id := range pending {
		if slices.Contains(unknown, id) {
			if err := s.remove(ctx, c, id); err != nil {
				slog.Warn("deleting a server's files failed; the next connection tries again", "server", id, "err", err)
				continue
			}
			unknown = slices.DeleteFunc(unknown, func(u string) bool { return u == id })
		}
		if err := s.Store.ForgetDeletion(ctx, id, nodeID); err != nil {
			slog.Error("saving a deletion failed", "server", id, "err", err)
		}
	}
	return unknown
}

// remove deletes a server from its node; one that is already gone is fine.
func (s *Service) remove(ctx context.Context, c *nodes.Client, id string) error {
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()
	if err := c.Do(ctx, "DELETE", nodePath(id), nil, nil); err != nil && !isNotFound(err) {
		return err
	}
	return nil
}

// Online implements nodes.Hooks.
func (s *Service) Online(nodeID string, statuses []nodeapi.ServerStatus) {
	s.mu.Lock()
	for _, st := range statuses {
		// Specs named these servers, so they do belong to this node.
		if have := s.status[st.ID]; have != nil {
			if have.nodeID != nodeID { // it moved
				have.network, have.check = nodeapi.ServerNetwork{}, check{}
			}
			have.nodeID, have.ServerStatus, have.since = nodeID, st, time.Time{}
		} else {
			s.status[st.ID] = &status{nodeID: nodeID, ServerStatus: st}
		}
		s.status[st.ID].started(st.Stats)
	}
	s.mu.Unlock()
	s.publishNode(nodeID)
	go s.settleBackups(nodeID)
}

// Offline implements nodes.Hooks.
func (s *Service) Offline(nodeID string) {
	s.mu.Lock()
	for _, st := range s.status {
		if st.nodeID == nodeID {
			st.Stats = nil
		}
	}
	s.mu.Unlock()
	s.publishNode(nodeID)
}

func (s *Service) publishNode(nodeID string) {
	list, err := s.Store.ServersOnNode(s.ctx, nodeID)
	if err != nil {
		if s.ctx.Err() == nil {
			slog.Error("reading servers failed", "err", err)
		}
		return
	}
	for _, srv := range list {
		s.publishState(srv)
	}
}

func (s *Service) publishState(srv store.Server) {
	s.hub.server(s.stateFrame(srv))
}

func (s *Service) stateFrame(srv store.Server) api.Frame {
	state, _, node := s.view(srv)
	if s.getsWorld(srv) {
		state = "installing"
	}
	return api.Frame{Type: "state", ServerID: srv.ID, State: state, Busy: node.Busy, ClosedPort: node.ClosedPort}
}

// Announce implements nodes.Hooks.
func (s *Service) Announce(f api.Frame) { s.hub.admins(f) }

// Event implements nodes.Hooks. A node can only speak for its own servers.
func (s *Service) Event(nodeID string, e nodeapi.Event) {
	switch {
	case e.Type == "backup" && e.Backup != nil && e.Backup.BackupID == nodeapi.MoveID:
		s.movePacked(nodeID, e.ServerID, *e.Backup)
		return
	case e.Type == "backup" && e.Backup != nil:
		s.backupDone(nodeID, e.ServerID, *e.Backup)
		return
	case e.Type == "restore" && e.Backup != nil:
		s.restoreDone(nodeID, e.ServerID, *e.Backup)
		return
	}
	s.mu.Lock()
	st := s.status[e.ServerID]
	if st == nil || st.nodeID != nodeID {
		s.mu.Unlock()
		return
	}
	switch {
	case e.Type == "network" && e.Network != nil:
		if st.network.Router != e.Network.Router { // what a try found out is old news now
			st.check, st.tried = check{}, time.Time{}
		}
		st.network = *e.Network
		s.mu.Unlock()
		s.networkChanged(e.ServerID)
	case e.Type == "stats":
		st.Stats = e.Stats
		if e.Stats != nil && active(st.State) {
			st.history.add(*e.Stats)
		}
		st.started(e.Stats)
		s.mu.Unlock()
		s.hub.server(api.Frame{Type: "stats", ServerID: e.ServerID, Stats: e.Stats})
	case e.Type == "state" && e.Status != nil:
		old, stats := st.State, st.Stats
		st.ServerStatus = *e.Status
		st.ID = e.ServerID
		if st.Stats == nil && active(st.State) {
			st.Stats = stats // the event may leave them out; disk use stays true
		}
		if !active(st.State) {
			st.history, st.since = history{}, time.Time{}
		} else if st.State == "starting" && old != "starting" {
			st.since = time.Now()
		}
		s.mu.Unlock()
		s.stateChanged(e.ServerID, old, *e.Status)
	default:
		s.mu.Unlock()
	}
}

// started works out when the game started from how long it runs. Clocks of
// panel and node may differ.
func (st *status) started(stats *api.ServerStats) {
	if stats != nil && stats.UptimeSeconds > 0 && active(st.State) {
		st.since = time.Now().Add(-time.Duration(stats.UptimeSeconds) * time.Second)
	}
}

// Started tells since when the game of a server runs; zero when it does not,
// or when nobody said yet.
func (s *Service) Started(id string) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.status[id]; st != nil && (st.State == "starting" || st.State == "running") {
		return st.since
	}
	return time.Time{}
}

func active(state string) bool {
	return state == "starting" || state == "running" || state == "stopping"
}

func (s *Service) stateChanged(id, old string, now nodeapi.ServerStatus) {
	srv, err := s.Store.GetServer(s.ctx, id, "")
	if err != nil {
		return // deleted meanwhile
	}
	s.publishState(srv)
	if old == now.State {
		return
	}
	switch {
	case now.State == "crashed":
		s.report("server.crash", srv, nil)
	case now.State == "sleeping" && active(old):
		s.report("server.sleep", srv, map[string]any{"minutes": srv.SleepMinutes})
	case old == "sleeping" && now.WokenBy != "": // a start by a person is a server.power already
		s.report("server.wake", srv, map[string]any{"player": playerName(now.WokenBy)})
	case now.State == "install_failed" && old == "installing":
		s.report("server.install_failed", srv, map[string]any{"error": now.InstallError})
	case old == "installing":
		s.report("server.install_done", srv, nil)
	}
}

// playerName cuts what no game allows as a name; a node may say anything.
func playerName(s string) string {
	if r := []rune(s); len(r) > 32 {
		s = string(r[:32])
	}
	return strings.ToValidUTF8(s, "")
}

// state combines what the panel knows with what the node said last.
func (s *Service) state(srv store.Server) api.ServerState {
	state, _, _ := s.view(srv)
	return state
}

func (s *Service) view(srv store.Server) (state api.ServerState, stats *api.ServerStats, node nodeapi.ServerStatus) {
	online := s.Nodes.Online(srv.NodeID)
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status[srv.ID]
	switch {
	case st != nil && st.installing:
		return "installing", nil, st.ServerStatus
	case srv.InstallError != "":
		return "install_failed", nil, nodeapi.ServerStatus{InstallError: srv.InstallError}
	case !online || st == nil || st.State == "":
		return "unknown", nil, nodeapi.ServerStatus{}
	}
	node = st.ServerStatus
	if srv.Moving() {
		node.Busy = "transfer"
	}
	return st.State, st.Stats, node
}

// ---------- JSON views ----------

func (s *Service) server(srv store.Server, perms []string) (api.Server, error) {
	var t struct{ Name, Game, Color string }
	if err := json.Unmarshal(srv.TemplateJSON, &t); err != nil {
		return api.Server{}, fmt.Errorf("server %s: %w", srv.ID, err)
	}
	state, stats, node := s.view(srv)
	out := api.Server{ID: srv.ID, Name: srv.Name, Description: srv.Description, OwnerID: srv.OwnerID, OwnerName: srv.OwnerName,
		NodeID: srv.NodeID, NodeName: srv.NodeName, TemplateID: srv.TemplateID, TemplateName: t.Name, Game: t.Game, Color: t.Color, Emblem: srv.Emblem,
		State: state, Busy: node.Busy, ClosedPort: node.ClosedPort, Suspended: srv.Suspended, Ports: srv.Ports, Limits: srv.Limits, Stats: stats, Permissions: perms, CreatedAt: srv.CreatedAt}
	switch {
	case s.getsWorld(srv): // nobody suspended it; it is not ready yet
		out.State, out.Suspended, out.WorldWait = "installing", false, "import"
	case awaitsWorld(srv):
		out.WorldWait = "lost"
	}
	if len(srv.Ports) > 0 {
		out.Address = s.address(srv)
	}
	return out, nil
}

func (s *Service) detail(r *http.Request, a core.Actor, srv store.Server, perms []string) (api.ServerDetail, error) {
	base, err := s.server(srv, perms)
	if err != nil {
		return api.ServerDetail{}, err
	}
	t, err := srv.Template()
	if err != nil {
		return api.ServerDetail{}, err
	}
	_, _, node := s.view(srv)
	d := api.ServerDetail{Server: base, StartDefault: t.Start, Variables: map[string]string{}, Template: t,
		AutoStart: srv.AutoStart, CrashRestart: srv.CrashRestart,
		UnknownVersion: srv.UnknownVersion,
		InstallError:   node.InstallError, RestartNeeded: node.RestartNeeded, RestartAt: node.RestartAt,
		SleepMinutes: srv.SleepMinutes, SleepSupported: t.CanSleep(), Relay: srv.Relay, PublicAddress: srv.PublicAddress,
		PublicStatus: api.PublicStatusSettings{Slug: srv.StatusSlug, ShowPlayers: srv.StatusPlayers}}
	if srv.StatusSlug != "" {
		d.PublicStatus.URL = httpx.BaseURL(r, s.PublicURL) + "/status/" + srv.StatusSlug
	}
	if srv.TransferState != "" {
		if d.Transfer, err = s.transferOf(r.Context(), srv.ID); err != nil {
			return d, err
		}
	}
	if d.BackupStorage, err = s.Storage.Place(r.Context()); err != nil { // no reason to hide the server
		slog.Error("reading the backup storage failed", "err", err)
	}
	write := slices.Contains(perms, api.PermSettingsWrite)
	if write || slices.Contains(perms, api.PermSettingsRead) {
		if d.Start = srv.Start; d.Start == "" {
			d.Start = t.Start
		}
		for _, v := range t.Variables {
			if value := srv.Variables[v.Key]; v.Type != "secret" || write {
				d.Variables[v.Key] = value
			} else {
				d.Variables[v.Key] = ""
			}
		}
	}
	if s.SFTPPort != 0 && slices.Contains(perms, api.PermFilesRead) {
		d.SFTP = api.SFTPInfo{Enabled: true, Host: s.host(r), Port: s.SFTPPort, Username: a.Name + "." + srv.ID}
	}
	return d, nil
}

// host is the name under which the browser reached the panel.
func (s *Service) host(r *http.Request) string {
	if u, err := url.Parse(s.PublicURL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	u := url.URL{Host: r.Host}
	return u.Hostname()
}
