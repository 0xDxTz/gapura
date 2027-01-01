package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/template"
)

// ErrNoRoom means no candidate node has enough memory or disk left.
var ErrNoRoom = errors.New("no node has enough room")

// QuotaError tells which part of the owner's quota would be exceeded.
type QuotaError struct {
	Resource string // servers|memory_mb|cpu_percent|disk_mb
	Limit    int
	Need     int // total after the change; 0 = "unlimited" was asked for
}

func (e *QuotaError) Error() string {
	return fmt.Sprintf("quota exceeded: %s limit %d, needs %d", e.Resource, e.Limit, e.Need)
}

// ErrAwaitsWorld means that a server cannot be released without its world.
var ErrAwaitsWorld = errors.New("the server waits for its world")

// PortError is a problem with one requested port.
type PortError struct{ Name, Message string }

func (e *PortError) Error() string { return "port " + e.Name + ": " + e.Message }

type Server struct {
	ID, Name, Description string
	Emblem                string
	OwnerID, OwnerName    string
	NodeID, NodeName      string
	PublicHost            string
	NodeOpensPorts        bool // see api.Node.OpenPorts
	TemplateID            string
	TemplateJSON          []byte // snapshot, decoded on demand
	Start                 string // "" = the template's
	Variables             map[string]string
	Ports                 []api.ServerPort // first is primary
	Limits                template.Limits
	AutoStart             bool
	CrashRestart          bool
	Suspended             bool
	InstallError          string
	StatusSlug            string // "" = no public page
	StatusPlayers         bool   // it names the players
	SleepMinutes          int    // 0 = never sleeps
	Relay                 bool   // see api.ServerDetail
	PublicAddress         string // the same
	NodeRelay             string // address of the node's own relay, "" = none
	NodeLocal             bool   // it runs inside the panel
	WorldImport           string // the import whose world it waits for; suspended until then
	// UnknownVersion is the setting for the version of the game while nobody
	// knows which one its files are of, see api.ServerDetail. "" = known.
	UnknownVersion string
	TransferState  string // of api.Transfer, "" = it stays where it is
	CreatedAt      time.Time

	// What the user given to the query holds as a member; nil = not a member.
	MemberPermissions []string
}

func (s Server) Template() (t template.Template, err error) {
	return t, json.Unmarshal(s.TemplateJSON, &t)
}

// Moving tells whether the server is on its way to another node right now.
func (s Server) Moving() bool { return s.TransferState != "" && s.TransferState != "failed" }

const selectServer = `SELECT s.id, s.name, s.description, s.emblem, s.owner_id, u.username, s.node_id, n.name, n.public_host, n.open_ports, n.relay_address, n.local,
	s.template_id, s.template, s.start, s.variables, s.memory_mb, s.cpu_percent, s.disk_mb,
	s.auto_start, s.crash_restart, s.suspended, s.install_error,
	coalesce(s.status_slug,''), s.status_players, s.sleep_minutes, s.relay, s.public_address, s.world_import, s.unknown_version,
	coalesce((SELECT state FROM transfers WHERE server_id = s.id),''), s.created_at,
	(SELECT json_group_array(json_object('name', name, 'protocol', protocol, 'port', port) ORDER BY position)
	 FROM server_ports WHERE server_id = s.id),
	m.permissions
	FROM servers s JOIN users u ON u.id = s.owner_id JOIN nodes n ON n.id = s.node_id
	LEFT JOIN members m ON m.server_id = s.id AND m.user_id = ? `

func scanServer(sc scanner) (Server, error) {
	var s Server
	var vars, ports string
	var perms sql.NullString
	var created int64
	if err := sc.Scan(&s.ID, &s.Name, &s.Description, &s.Emblem, &s.OwnerID, &s.OwnerName, &s.NodeID, &s.NodeName, &s.PublicHost, &s.NodeOpensPorts, &s.NodeRelay, &s.NodeLocal,
		&s.TemplateID, &s.TemplateJSON, &s.Start, &vars, &s.Limits.MemoryMB, &s.Limits.CPUPercent, &s.Limits.DiskMB,
		&s.AutoStart, &s.CrashRestart, &s.Suspended, &s.InstallError,
		&s.StatusSlug, &s.StatusPlayers, &s.SleepMinutes, &s.Relay, &s.PublicAddress, &s.WorldImport, &s.UnknownVersion, &s.TransferState, &created, &ports, &perms); err != nil {
		return s, err
	}
	s.CreatedAt = FromMillis(created)
	err := errors.Join(json.Unmarshal([]byte(vars), &s.Variables), json.Unmarshal([]byte(ports), &s.Ports))
	if perms.Valid {
		s.MemberPermissions = []string{}
		err = errors.Join(err, json.Unmarshal([]byte(perms.String), &s.MemberPermissions))
	}
	return s, err
}

func getServer(ctx context.Context, q querier, id, userID string) (Server, error) {
	return one(ctx, q, scanServer, selectServer+"WHERE s.id = ?", userID, id)
}

// GetServer returns a server together with what userID may do on it as a member.
func (s *Store) GetServer(ctx context.Context, id, userID string) (Server, error) {
	return getServer(ctx, s.R, id, userID)
}

// ListServers returns the servers a user owns or is a member of, or all.
func (s *Store) ListServers(ctx context.Context, userID string, everyone bool) ([]Server, error) {
	return all(ctx, s.R, scanServer, selectServer+
		"WHERE ? OR s.owner_id = ? OR m.user_id IS NOT NULL ORDER BY s.name COLLATE NOCASE, s.id", userID, everyone, userID)
}

func (s *Store) ServersOnNode(ctx context.Context, nodeID string) ([]Server, error) {
	return all(ctx, s.R, scanServer, selectServer+"WHERE s.node_id = ? ORDER BY s.id", "", nodeID)
}

// Candidate is a node that may receive a server; 0 means no known capacity.
type Candidate struct {
	NodeID           string
	MemoryMB, DiskMB int
}

// A node starts with this range, which holds the usual ports of Minecraft: Java
// Edition, Source, Rust and 7 Days to Die. As long as nobody chose another one,
// a game also gets its own usual port outside of it: phones and consoles suggest
// 19132 for Bedrock, and a server that listens elsewhere is hard to find.
const (
	DefaultPortStart = 25565
	DefaultPortEnd   = 28564
)

// PortWish asks for one port: Want when set, else Default if it is free, else
// the first free one of the node's range. The first wish is the primary port;
// one with an Offset always gets primary + Offset.
type PortWish struct {
	Name, Protocol string
	Default, Want  int
	Offset         int
}

// Place says how freely the caller may place a server.
type Place struct {
	Admin      bool // any port; exempt from the "servers = 0" rule
	Overcommit bool // ignore the node's capacity
	Candidates []Candidate
}

// CreateServer picks the node and ports, checks the owner's quota and inserts
// the server, all in one transaction so that parallel requests cannot pass the
// same check twice.
func (s *Store) CreateServer(ctx context.Context, srv Server, wishes []PortWish, p Place) (Server, error) {
	vars, err := json.Marshal(srv.Variables)
	if err != nil {
		return srv, err
	}
	if srv.WorldImport != "" {
		srv.Suspended = true
	}
	err = s.Tx(ctx, func(tx *sql.Tx) error {
		if err := checkQuota(ctx, tx, srv, template.Limits{}, true, p.Admin); err != nil {
			return err
		}
		node, err := pickNode(ctx, tx, srv.Limits, p)
		if err != nil {
			return err
		}
		srv.NodeID = node.ID
		if _, err := tx.ExecContext(ctx, `INSERT INTO servers (id, name, description, emblem, owner_id, node_id, template_id, template,
			variables, memory_mb, cpu_percent, disk_mb, install_error, suspended, world_import, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			srv.ID, srv.Name, srv.Description, srv.Emblem, srv.OwnerID, srv.NodeID, srv.TemplateID, string(srv.TemplateJSON),
			string(vars), srv.Limits.MemoryMB, srv.Limits.CPUPercent, srv.Limits.DiskMB, srv.InstallError, srv.Suspended, srv.WorldImport, Millis(srv.CreatedAt)); err != nil {
			return err
		}
		return setPorts(ctx, tx, srv.ID, node, wishes, p.Admin)
	})
	if err != nil {
		return srv, err
	}
	return s.GetServer(ctx, srv.ID, "")
}

func pickNode(ctx context.Context, tx *sql.Tx, need template.Limits, p Place) (Node, error) {
	var best Node
	bestFree := 0
	for _, c := range p.Candidates {
		n, err := getNode(ctx, tx, c.NodeID)
		if errors.Is(err, ErrNotFound) {
			continue // deleted meanwhile
		}
		if err != nil {
			return best, err
		}
		if !p.Overcommit && !fits(c, n, need) {
			continue
		}
		if free := c.MemoryMB - n.Reserved.MemoryMB; best.ID == "" || free > bestFree {
			best, bestFree = n, free
		}
	}
	if best.ID == "" {
		return best, ErrNoRoom
	}
	return best, nil
}

func fits(c Candidate, n Node, extra template.Limits) bool {
	return (c.MemoryMB == 0 || n.Reserved.MemoryMB+extra.MemoryMB <= c.MemoryMB) &&
		(c.DiskMB == 0 || n.Reserved.DiskMB+extra.DiskMB <= c.DiskMB)
}

// checkQuota is called before the change is written: usage still contains the
// server with its old limits (or not at all when it is new to this owner).
func checkQuota(ctx context.Context, tx *sql.Tx, srv Server, old template.Limits, isNew, byAdmin bool) error {
	owner, err := one(ctx, tx, scanUser, "SELECT "+userColumns+" FROM users u WHERE id = ?", srv.OwnerID)
	if err != nil {
		return err
	}
	if owner.Admin() {
		return nil
	}
	use, err := usageOf(ctx, tx, owner.ID)
	if err != nil {
		return err
	}
	q := owner.Quota
	// "0 servers" stops people from creating their own, not an admin from giving them one.
	if isNew && use.Servers+1 > q.Servers && (q.Servers > 0 || !byAdmin) {
		return &QuotaError{"servers", q.Servers, use.Servers + 1}
	}
	for _, c := range []struct {
		name                 string
		limit, used, was, is int
	}{
		{"memory_mb", q.MemoryMB, use.MemoryMB, old.MemoryMB, srv.Limits.MemoryMB},
		{"cpu_percent", q.CPUPercent, use.CPUPercent, old.CPUPercent, srv.Limits.CPUPercent},
		{"disk_mb", q.DiskMB, use.DiskMB, old.DiskMB, srv.Limits.DiskMB},
	} {
		if c.limit == 0 || (!isNew && c.is == c.was) {
			continue
		}
		if c.is == 0 {
			return &QuotaError{Resource: c.name, Limit: c.limit}
		}
		// Lowering a limit is always allowed, even while still over the quota.
		if total := c.used - c.was + c.is; total > c.limit && (isNew || c.was == 0 || c.is > c.was) {
			return &QuotaError{c.name, c.limit, total}
		}
	}
	return nil
}

// setPorts replaces all ports of a server.
func setPorts(ctx context.Context, tx *sql.Tx, serverID string, node Node, wishes []PortWish, admin bool) error {
	had, err := all(ctx, tx, scanInt, "DELETE FROM server_ports WHERE server_id = ? RETURNING port", serverID)
	if err != nil {
		return err
	}
	taken, err := takenPorts(ctx, tx, node)
	if err != nil {
		return err
	}
	for _, p := range had {
		delete(taken, p)
	}
	ports, err := choosePorts(node, wishes, taken, had, admin)
	if err != nil {
		return err
	}
	for i, w := range wishes {
		if _, err := tx.ExecContext(ctx, "INSERT INTO server_ports (server_id, node_id, name, protocol, port, position) VALUES (?,?,?,?,?,?)",
			serverID, node.ID, w.Name, w.Protocol, ports[i], i); err != nil {
			return err
		}
	}
	return nil
}

// takenPorts are those that no other server on the node may get: what
// reservedPorts says, and on the panel's own machine what its relay gives out.
func takenPorts(ctx context.Context, tx *sql.Tx, node Node) (map[int]bool, error) {
	list, err := all(ctx, tx, scanInt, reservedPorts, node.ID)
	if err != nil {
		return nil, err
	}
	taken := make(map[int]bool, len(list))
	for _, p := range list {
		taken[p] = true
	}
	if !node.Local {
		return taken, nil
	}
	raw, err := one(ctx, tx, scanString, "SELECT value FROM settings WHERE key = ?", RelaySetting)
	if errors.Is(err, ErrNotFound) {
		return taken, nil
	}
	var relay api.Relay
	if err == nil {
		err = json.Unmarshal([]byte(raw), &relay)
	}
	for p := relay.PortStart; relay.Enabled && p <= relay.PortEnd; p++ {
		taken[p] = true
	}
	return taken, err
}

// PortsOn lists the ports of the servers on a node.
func (s *Store) PortsOn(ctx context.Context, nodeID string) ([]int, error) {
	return all(ctx, s.R, scanInt, reservedPorts, nodeID)
}

// choosePorts returns one port per wish. had are the server's ports until now:
// a user may keep one that an admin chose outside the node's range.
func choosePorts(node Node, wishes []PortWish, taken map[int]bool, had []int, admin bool) ([]int, error) {
	ports := make([]int, len(wishes))
	if len(wishes) == 0 {
		return ports, nil
	}
	primary := wishes[0]
	usual, first := map[int]bool{}, node.PortStart
	if node.PortStart == DefaultPortStart && node.PortEnd == DefaultPortEnd {
		if primary.Default != DefaultPortStart {
			first++ // players of Minecraft: Java Edition need not type 25565, so other games take it last
		}
		for _, w := range wishes {
			p := w.Default
			if w.Offset != 0 {
				p = primary.Default + w.Offset
			}
			usual[p] = p >= 1024 // below, only root may listen
		}
	}
	inRange := func(p int) bool { return p >= node.PortStart && p <= node.PortEnd || usual[p] }
	claim := func(i, port int) error {
		w, which := wishes[i], fmt.Sprintf("Port %d", port)
		if w.Offset != 0 {
			which = fmt.Sprintf("Port %d, which this game always uses next to %d,", port, port-w.Offset)
		}
		switch {
		case port < 1 || port > 65535:
			return &PortError{w.Name, fmt.Sprintf("%s does not exist; ports go from 1 to 65535.", which)}
		case !admin && !inRange(port) && !slices.Contains(had, port):
			return &PortError{w.Name, fmt.Sprintf("%s is outside this node's range, %d to %d.", which, node.PortStart, node.PortEnd)}
		case taken[port]:
			return &PortError{w.Name, fmt.Sprintf("%s is already in use on this node.", which)}
		}
		taken[port], ports[i] = true, port
		return nil
	}

	// Explicit wishes first, so that an automatic port never takes one of them.
	for i, w := range wishes {
		if w.Want != 0 && w.Offset == 0 {
			if err := claim(i, w.Want); err != nil {
				return nil, err
			}
		}
	}
	// The primary port brings its followers along, so all of them must fit.
	fits := func(p int) bool {
		for i, w := range wishes {
			if (i == 0 || w.Offset != 0) && (!inRange(p+w.Offset) || taken[p+w.Offset]) {
				return false
			}
		}
		return true
	}
	if ports[0] == 0 {
		port := primary.Default
		if !fits(port) {
			for port = first; port <= node.PortEnd && !fits(port); port++ {
			}
			if port > node.PortEnd && fits(node.PortStart) {
				port = node.PortStart
			}
		}
		if !fits(port) {
			return nil, &PortError{primary.Name, fmt.Sprintf("The node has no free port left that suits this game between %d and %d.", node.PortStart, node.PortEnd)}
		}
		if err := claim(0, port); err != nil {
			return nil, err
		}
	}
	for i, w := range wishes {
		if w.Offset == 0 {
			continue
		}
		if port := ports[0] + w.Offset; w.Want != 0 && w.Want != port {
			return nil, &PortError{w.Name, fmt.Sprintf("This game always uses the %s port %+d here, which is %d. Change the %s port instead.", primary.Name, w.Offset, port, primary.Name)}
		} else if err := claim(i, port); err != nil {
			return nil, err
		}
	}
	next := first
	for i, w := range wishes {
		if ports[i] != 0 {
			continue
		}
		port := w.Default
		if !inRange(port) || taken[port] {
			for next <= node.PortEnd && taken[next] {
				next++
			}
			if port = next; port > node.PortEnd {
				return nil, &PortError{w.Name, fmt.Sprintf("The node has no free port left between %d and %d.", node.PortStart, node.PortEnd)}
			}
		}
		if err := claim(i, port); err != nil {
			return nil, err
		}
	}
	return ports, nil
}

func scanInt(sc scanner) (n int, err error) { return n, sc.Scan(&n) }

// UpdateServer applies change in one transaction. Ports that change are listed
// by name. Growing beyond the owner's quota or (unless p.Overcommit) the
// node's capacity fails; p.Candidates holds the server's own node, if known.
func (s *Store) UpdateServer(ctx context.Context, id string, ports map[string]int, p Place, change func(*Server) error) (Server, error) {
	err := s.Tx(ctx, func(tx *sql.Tx) error {
		srv, err := getServer(ctx, tx, id, "")
		if err != nil {
			return err
		}
		old := srv
		if err := change(&srv); err != nil {
			return err
		}
		if srv.WorldImport != "" && !srv.Suspended {
			return ErrAwaitsWorld
		}
		if srv.OwnerID != old.OwnerID || srv.Limits != old.Limits {
			moved := srv.OwnerID != old.OwnerID
			was := old.Limits
			if moved {
				was = template.Limits{}
			}
			if err := checkQuota(ctx, tx, srv, was, moved, p.Admin); err != nil {
				return err
			}
		}
		node, err := getNode(ctx, tx, srv.NodeID)
		if err != nil {
			return err
		}
		grow := template.Limits{MemoryMB: srv.Limits.MemoryMB - old.Limits.MemoryMB, DiskMB: srv.Limits.DiskMB - old.Limits.DiskMB}
		if !p.Overcommit && (grow.MemoryMB > 0 || grow.DiskMB > 0) {
			for _, c := range p.Candidates {
				if !fits(c, node, grow) {
					return ErrNoRoom
				}
			}
		}
		if len(ports) > 0 {
			if srv.Moving() { // the new ones are reserved already
				return ErrMoving
			}
			t, err := srv.Template()
			if err != nil {
				return err
			}
			var wishes []PortWish
			for _, have := range srv.Ports {
				w := PortWish{Name: have.Name, Protocol: have.Protocol, Want: have.Port}
				for _, p := range t.Ports {
					if p.Name == have.Name && p.Offset != 0 {
						w.Offset, w.Want = p.Offset, 0 // moves with the primary
					}
				}
				if want, ok := ports[have.Name]; ok {
					w.Want = want
				}
				wishes = append(wishes, w)
			}
			if err := setPorts(ctx, tx, id, node, wishes, p.Admin); err != nil {
				return err
			}
		}
		vars, err := json.Marshal(srv.Variables)
		if err != nil {
			return err
		}
		if srv.OwnerID != old.OwnerID { // the owner has every permission already
			if _, err := tx.ExecContext(ctx, "DELETE FROM members WHERE server_id = ? AND user_id = ?", id, srv.OwnerID); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE servers SET name=?, description=?, emblem=?, owner_id=?, start=?, variables=?,
			memory_mb=?, cpu_percent=?, disk_mb=?, auto_start=?, crash_restart=?, suspended=?,
			status_slug=nullif(?,''), status_players=?, sleep_minutes=?, relay=?, public_address=?, world_import=?, unknown_version=? WHERE id=?`,
			srv.Name, srv.Description, srv.Emblem, srv.OwnerID, srv.Start, string(vars),
			srv.Limits.MemoryMB, srv.Limits.CPUPercent, srv.Limits.DiskMB, srv.AutoStart, srv.CrashRestart, srv.Suspended,
			srv.StatusSlug, srv.StatusPlayers, srv.SleepMinutes, srv.Relay, srv.PublicAddress, srv.WorldImport, srv.UnknownVersion, id)
		return taken(err)
	})
	if err != nil {
		return Server{}, err
	}
	return s.GetServer(ctx, id, "")
}

func (s *Store) SetInstallError(ctx context.Context, id, message string) error {
	_, err := s.W.ExecContext(ctx, "UPDATE servers SET install_error = ? WHERE id = ?", message, id)
	return err
}

// DeleteServer removes a server. With pending, its files are still on the node
// and the id is noted, so that the node can be told once it is back.
func (s *Store) DeleteServer(ctx context.Context, id string, pending bool) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if pending {
			if _, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO deletions (server_id, node_id, created_at) SELECT id, node_id, ? FROM servers WHERE id = ?",
				Millis(time.Now()), id); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM servers WHERE id = ?", id)
		return affected(res, err)
	})
}

// PendingDeletions lists the ids a node must still remove.
func (s *Store) PendingDeletions(ctx context.Context, nodeID string) ([]string, error) {
	return all(ctx, s.R, func(sc scanner) (id string, err error) { return id, sc.Scan(&id) },
		"SELECT server_id FROM deletions WHERE node_id = ? ORDER BY created_at", nodeID)
}

func (s *Store) ForgetDeletion(ctx context.Context, serverID, nodeID string) error {
	_, err := s.W.ExecContext(ctx, "DELETE FROM deletions WHERE server_id = ? AND node_id = ?", serverID, nodeID)
	return err
}

// GetTransfer returns the transfer of a server, if there is one. How far it
// got is only known to whoever carries it out.
func (s *Store) GetTransfer(ctx context.Context, serverID string) (api.Transfer, error) {
	return one(ctx, s.R, func(sc scanner) (api.Transfer, error) {
		t := api.Transfer{Percent: -1}
		var started int64
		err := sc.Scan(&t.ToNodeID, &t.ToNodeName, &t.State, &t.Error, &started)
		t.StartedAt = FromMillis(started)
		return t, err
	}, `SELECT t.to_node_id, n.name, t.state, t.error, t.started_at
		FROM transfers t JOIN nodes n ON n.id = t.to_node_id WHERE t.server_id = ?`, serverID)
}
