// Package nodeapi is the private contract between panel and node. The panel is
// always the HTTP client; requests travel over the tunnel the node opened (or
// an in-memory pipe for the local node). See docs/architecture.md for routes.
package nodeapi

import (
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/template"
)

// ServerSpec is everything a node needs to run a server without the panel.
// The node persists it, so servers keep running and restarting while the
// panel is away.
type ServerSpec struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Template     template.Template `json:"template"`
	Start        string            `json:"start"` // not interpolated yet
	Variables    map[string]string `json:"variables"`
	Ports        []api.ServerPort  `json:"ports"`
	Limits       template.Limits   `json:"limits"`
	AutoStart    bool              `json:"auto_start"`
	CrashRestart bool              `json:"crash_restart"`
	Suspended    bool              `json:"suspended"` // refuse to start
	// WorldImport is the import whose world the server waits for, suspended. A
	// server that has run got its world: the panel is from a backup then, and
	// the node does not stop a game for it.
	WorldImport  string `json:"world_import,omitempty"`
	SleepMinutes int    `json:"sleep_minutes"` // see api.ServerDetail
	// Moving: the server is on its way to another node. It cannot start, and
	// nothing but the transfer may read or change its files. Busy is "transfer".
	Moving bool `json:"moving,omitempty"`
	// Relay: players come through a relay, the one in NodeSettings or, without
	// one there, the panel's.
	Relay bool `json:"relay,omitempty"`
}

type ServerStatus struct {
	ID            string          `json:"id"`
	State         api.ServerState `json:"state"`
	InstallError  string          `json:"install_error,omitempty"`
	RestartNeeded bool            `json:"restart_needed"`
	Busy          string          `json:"busy,omitempty"`       // why it may not start now: "restore"
	RestartAt     *time.Time      `json:"restart_at,omitempty"` // the next try after a crash
	WokenBy       string          `json:"woken_by,omitempty"`   // the player this run was started for; only what they called themselves
	GameVersion   string          `json:"game_version,omitempty"`
	ClosedPort    int             `json:"closed_port,omitempty"` // see api.Server
	// ClosedProtocol is what of ClosedPort is closed: tcp|udp, "" from older nodes.
	ClosedProtocol string           `json:"closed_protocol,omitempty"`
	Stats          *api.ServerStats `json:"stats,omitempty"` // of a stopped server: only what is on disk
}

type Info struct {
	Info  api.NodeInfo  `json:"info"`
	Stats api.NodeStats `json:"stats"`
}

type InstallRequest struct {
	Wipe       bool `json:"wipe"`
	StartAfter bool `json:"start_after"`
}

// SyncRequest is the complete list of servers the panel expects on this node,
// sent after every (re)connect. Servers missing from it are reported, never deleted.
type SyncRequest struct {
	Servers  []ServerSpec  `json:"servers"`
	Settings *NodeSettings `json:"settings,omitempty"`
}

// NodeSettings are about the machine. The node keeps them, also PUT
// /v1/settings.
type NodeSettings struct {
	OpenPorts bool   `json:"open_ports"`           // see api.Node
	RelayCode string `json:"relay_code,omitempty"` // relay.Code; a secret
}

// ServerNetwork is how players get to a server, as far as the node can tell.
type ServerNetwork struct {
	Router api.PortStatus `json:"router"`
	// OutsideAt is when somebody was last seen connected straight from the internet.
	OutsideAt *time.Time `json:"outside_at,omitempty"`
	Relay     RelayPort  `json:"relay"`
}

// RelayPort is how a server does at its relay.
type RelayPort struct {
	State string `json:"state"`          // as api.Invite's relay states, "" = it uses none
	Host  string `json:"host,omitempty"` // where players connect
	Port  int    `json:"port,omitempty"` // for the primary port of the server
	// Closed: the node could not reach the port itself, over the internet.
	Closed bool `json:"closed,omitempty"`
	// OutsideAt is when somebody last got through from the internet, Tried
	// whether that was the node's own try.
	OutsideAt *time.Time `json:"outside_at,omitempty"`
	Tried     bool       `json:"tried,omitempty"`
}

// AllowList answers GET /v1/servers/{id}/allow-list, see api.Invite.
type AllowList struct {
	State string `json:"state"` // on|off as last set, "" = not known
}

type SyncResponse struct {
	Servers []ServerStatus `json:"servers"`
	Unknown []string       `json:"unknown"`
}

type BackupRequest struct {
	BackupID string        `json:"backup_id"`
	Upload   *UploadTarget `json:"upload,omitempty"` // nil = keep it on the node
}

type RestoreRequest struct {
	Wipe bool `json:"wipe"`
}

// Event is one NDJSON line on GET /v1/events. After connecting the node first
// sends the current state of every server.
//
//	state{server_id,status} stats{server_id,stats} node{stats} backup{server_id,backup}
//	restore{server_id,backup}: how a restore ended; the backup itself is unchanged
//	network{server_id,network} network{node_network}
type Event struct {
	Type      string           `json:"type"`
	ServerID  string           `json:"server_id,omitempty"`
	Status    *ServerStatus    `json:"status,omitempty"`
	Stats     *api.ServerStats `json:"stats,omitempty"`
	NodeStats *api.NodeStats   `json:"node_stats,omitempty"`
	Backup    *BackupResult    `json:"backup,omitempty"`

	Network     *ServerNetwork   `json:"network,omitempty"`
	NodeNetwork *api.NodeNetwork `json:"node_network,omitempty"`
}

type BackupResult struct {
	BackupID  string         `json:"backup_id"`
	OK        bool           `json:"ok"`
	Error     string         `json:"error,omitempty"`
	SizeBytes int64          `json:"size_bytes"`
	SHA256    string         `json:"sha256"`
	Parts     []UploadedPart `json:"parts,omitempty"`
}
