// Package api holds every JSON type exchanged between the panel and its
// clients (web UI, API keys). It is the source of truth: web/src/lib/api/types.gen.ts
// is generated from this file by `make types`. Timestamps are RFC 3339 UTC.
package api

import (
	"time"

	"github.com/0xDxTz/gapura/internal/template"
)

// ---------- errors & paging ----------

// Error is the body of every non-2xx response. Code is stable and machine
// readable; Message is a full sentence that can be shown to a person.
type Error struct {
	Code    string            `json:"code"` // unauthorized|forbidden|not_found|invalid|conflict|rate_limited|node_offline|quota_exceeded|totp_required|internal
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"` // per-field messages for "invalid"
}

type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// ---------- setup & auth ----------

type Bootstrap struct {
	Name       string `json:"name"` // brand
	Version    string `json:"version"`
	NeedsSetup bool   `json:"needs_setup"`    // no user exists yet
	User       *User  `json:"user,omitempty"` // the signed-in user
}

type SetupRequest struct {
	Token    string `json:"token"` // one-time code printed in the panel log
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginRequest struct {
	Login    string `json:"login"` // username or email
	Password string `json:"password"`
	TOTP     string `json:"totp,omitempty"` // or a recovery code
}

type User struct {
	ID          string     `json:"id"`
	Username    string     `json:"username"`
	Email       string     `json:"email"`
	Role        string     `json:"role"` // admin|user
	TOTPEnabled bool       `json:"totp_enabled"`
	Suspended   bool       `json:"suspended"`
	Quota       Quota      `json:"quota"`
	Usage       Quota      `json:"usage"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
}

// Quota lets ordinary users create their own servers without an admin.
// Servers = 0 means they cannot; for the other fields 0 means unlimited.
// Admins ignore quotas.
type Quota struct {
	Servers    int `json:"servers"`
	MemoryMB   int `json:"memory_mb"`
	CPUPercent int `json:"cpu_percent"`
	DiskMB     int `json:"disk_mb"`
	Databases  int `json:"databases"` // unlike the others 0 means none
}

type CreateUserRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
	Quota    Quota  `json:"quota"`
}

type UpdateUserRequest struct {
	Username  *string `json:"username,omitempty"`
	Email     *string `json:"email,omitempty"`
	Password  *string `json:"password,omitempty"`
	Role      *string `json:"role,omitempty"`
	Suspended *bool   `json:"suspended,omitempty"`
	Quota     *Quota  `json:"quota,omitempty"`
}

type ChangePasswordRequest struct {
	Current string `json:"current"`
	New     string `json:"new"`
}

type TOTPSetup struct {
	Secret string `json:"secret"`
	URL    string `json:"url"` // otpauth://
}

type TOTPEnableRequest struct {
	Code string `json:"code"`
}

type TOTPDisableRequest struct {
	Password string `json:"password"`
}

type RecoveryCodes struct {
	Codes []string `json:"codes"`
}

type Session struct {
	ID         string    `json:"id"`
	Current    bool      `json:"current"`
	IP         string    `json:"ip"`
	UserAgent  string    `json:"user_agent"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type APIKey struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"` // first characters, to recognise it
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}

type CreateAPIKeyRequest struct {
	Name          string `json:"name"`
	ExpiresInDays int    `json:"expires_in_days,omitempty"`
}

type CreatedAPIKey struct {
	APIKey `tstype:",extends"`
	Key    string `json:"key"` // shown once
}

// ---------- nodes ----------

type Node struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Local      bool       `json:"local"`       // runs inside the panel process
	System     string     `json:"system"`      // linux|macos|windows, linux until it first connected
	PublicHost string     `json:"public_host"` // what players connect to
	PortStart  int        `json:"port_start"`  // automatic allocation range
	PortEnd    int        `json:"port_end"`
	MemoryMB   int        `json:"memory_mb"` // allocatable, 0 = whatever the machine has
	DiskMB     int        `json:"disk_mb"`
	Online     bool       `json:"online"`
	LastSeenAt *time.Time `json:"last_seen_at,omitempty"`
	// OpenPorts lets the node ask the home router to pass the ports of running
	// servers on. Off until an admin turns it on.
	OpenPorts bool `json:"open_ports"`
	// RelayAddress is host:port of the relay (gapura relay) that this node uses
	// for the servers that want one. "" = the relay of the panel, if that is on.
	RelayAddress string       `json:"relay_address,omitempty"`
	Network      *NodeNetwork `json:"network,omitempty"` // while it is online
	Info         *NodeInfo    `json:"info,omitempty"`
	Stats        *NodeStats   `json:"stats,omitempty"`
	// Reserved is the sum of the limits of the servers placed here.
	Reserved    Quota     `json:"reserved"`
	ServerCount int       `json:"server_count"`
	CreatedAt   time.Time `json:"created_at"`
}

type NodeInfo struct {
	Version   string `json:"version"`
	Hostname  string `json:"hostname"`
	System    string `json:"system"` // linux|macos|windows; empty from a node older than this field, which is on Linux
	OS        string `json:"os"`     // "Ubuntu 24.04"
	Kernel    string `json:"kernel"`
	Arch      string `json:"arch"`
	CPUModel  string `json:"cpu_model"`
	CPUCores  int    `json:"cpu_cores"`
	MemoryMB  int    `json:"memory_mb"`
	DiskMB    int    `json:"disk_mb"`
	Driver    string `json:"driver"`    // systemd-system|systemd-user|process
	Isolation string `json:"isolation"` // strong|sandbox|none
	Worlds    bool   `json:"worlds"`    // it can take a world for a new server; older nodes cannot
	// Warnings are full sentences an admin should read.
	Warnings []string `json:"warnings"`
}

type NodeStats struct {
	CPUPercent    float64   `json:"cpu_percent"` // 0..100 of the whole machine
	MemoryUsedMB  int       `json:"memory_used_mb"`
	DiskUsedMB    int       `json:"disk_used_mb"`
	Load1         float64   `json:"load1"`
	UptimeSeconds int64     `json:"uptime_seconds"`
	At            time.Time `json:"at"`
}

type CreateNodeRequest struct {
	Name       string `json:"name"`
	PublicHost string `json:"public_host"`
	PortStart  int    `json:"port_start"`
	PortEnd    int    `json:"port_end"`
	MemoryMB   int    `json:"memory_mb"`
	DiskMB     int    `json:"disk_mb"`
}

type UpdateNodeRequest struct {
	Name       *string `json:"name,omitempty"`
	PublicHost *string `json:"public_host,omitempty"`
	PortStart  *int    `json:"port_start,omitempty"`
	PortEnd    *int    `json:"port_end,omitempty"`
	MemoryMB   *int    `json:"memory_mb,omitempty"`
	DiskMB     *int    `json:"disk_mb,omitempty"`
	OpenPorts  *bool   `json:"open_ports,omitempty"`
	RelayCode  *string `json:"relay_code,omitempty"` // as "gapura relay add" prints it; "" = none
}

// NodeJoin is returned once, on create or token rotation.
type NodeJoin struct {
	Node    Node   `json:"node"`
	Token   string `json:"token"`
	Command string `json:"command"` // ready to paste on the machine
}

// ---------- servers ----------

// ServerState values. "offline" is a cleanly stopped server, whether the panel
// or the game itself ended it (exit code 0, e.g. /stop typed in the game).
// "crashed" ended by itself with another exit code or a signal, or with any
// before it was ever running. "unknown" means its node is not connected.
//
//	installing → offline ⇄ starting → running → stopping → offline
//	                                      ↘ crashed
//	install_failed
//	running → sleeping (nobody was on for a while) → starting (somebody joined, or start)
type ServerState = string

type Server struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	OwnerID      string          `json:"owner_id"`
	OwnerName    string          `json:"owner_name"`
	NodeID       string          `json:"node_id"`
	NodeName     string          `json:"node_name"`
	TemplateID   string          `json:"template_id"`
	TemplateName string          `json:"template_name"`
	Game         string          `json:"game"`
	Color        string          `json:"color"`
	Emblem       string          `json:"emblem"` // seed of the generated picture; random unless someone chose one
	State        ServerState     `json:"state" tstype:"State"`
	Busy         string          `json:"busy"`                  // what keeps a stopped server from starting: ""|"restore"|"transfer"
	ClosedPort   int             `json:"closed_port,omitempty"` // of a running server: players need it and nothing listens on it
	Suspended    bool            `json:"suspended"`
	WorldWait    string          `json:"world_wait,omitempty"` // import = one is bringing its world; lost = it is marked so, but no import here knows of it, and an admin has to release it
	Address      string          `json:"address"`              // host:port that players use, as far as the panel knows; more in Invite
	Ports        []ServerPort    `json:"ports"`
	Limits       template.Limits `json:"limits"`
	Stats        *ServerStats    `json:"stats,omitempty"` // of a stopped server: only what is on disk
	Permissions  []string        `json:"permissions"`     // what the caller may do here
	CreatedAt    time.Time       `json:"created_at"`
}

// ServerDetail is returned by GET /api/servers/{id}.
type ServerDetail struct {
	Server       `tstype:",extends"`
	Start        string            `json:"start"`
	StartDefault string            `json:"start_default"`
	Variables    map[string]string `json:"variables"` // secret values are "" without settings.write
	Template     template.Template `json:"template"`
	AutoStart    bool              `json:"auto_start"`    // start when the node boots
	CrashRestart bool              `json:"crash_restart"` // restart after a crash
	SFTP         SFTPInfo          `json:"sftp"`
	InstallError string            `json:"install_error,omitempty"`
	// UnknownVersion names the variable for the version of the game while nobody
	// knows which one its files are of, after an import. Giving it a fixed
	// version ends that, and so does a reinstall.
	UnknownVersion string `json:"unknown_version,omitempty"`
	// RestartNeeded is true when saved settings differ from the running process.
	RestartNeeded bool `json:"restart_needed"`
	// RestartAt is when a crashed server starts again by itself; missing: it does not.
	RestartAt *time.Time `json:"restart_at,omitempty"`
	// SleepMinutes without players until the server sleeps, 0 = never. A sleeping
	// server uses no memory and wakes when somebody joins. SleepSupported says
	// whether the template can do that.
	SleepMinutes   int  `json:"sleep_minutes"`
	SleepSupported bool `json:"sleep_supported"`
	// Relay: players come through a relay instead of straight to the machine.
	Relay bool `json:"relay"`
	// PublicAddress is where players elsewhere connect when neither the node nor
	// a relay can know it, for example that of a tunnel: "host" or "host:port",
	// "" = none. Without a port it is the one of the server. Somebody typed it, so
	// the panel shows it and never connects to it.
	PublicAddress string               `json:"public_address"`
	PublicStatus  PublicStatusSettings `json:"public_status"`
	Transfer      *Transfer            `json:"transfer,omitempty"`
	// BackupStorage is where new backups go: "" = there is no bucket, so on the
	// node; "node" or "s3" = the default of the two.
	BackupStorage string `json:"backup_storage"`
}

type SFTPInfo struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"` // "<username>.<server id>"
}

type ServerPort struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol"` // tcp|udp|both
	Port     int    `json:"port"`
}

type ServerStats struct {
	CPUPercent    float64   `json:"cpu_percent"` // 100 = one core
	MemoryMB      int       `json:"memory_mb"`
	DiskMB        int       `json:"disk_mb"`
	Processes     int       `json:"processes"`
	UptimeSeconds int64     `json:"uptime_seconds"`
	Players       *Players  `json:"players,omitempty"` // when the template can be queried
	At            time.Time `json:"at"`
}

type Players struct {
	Online int      `json:"online"`
	Max    int      `json:"max"`
	Names  []string `json:"names,omitempty"` // may be partial
	// Version of the game, as it told together with its players. It travels in
	// nodeapi.ServerStatus.
	Version string `json:"-"`
}

type CreateServerRequest struct {
	Name              string            `json:"name"`
	Description       string            `json:"description"`
	TemplateID        string            `json:"template_id"`
	NodeID            string            `json:"node_id,omitempty"`  // empty = pick the node with most free memory
	OwnerID           string            `json:"owner_id,omitempty"` // admin only; empty = caller
	Limits            template.Limits   `json:"limits"`
	Variables         map[string]string `json:"variables"`
	Ports             map[string]int    `json:"ports,omitempty"` // by port name; missing = automatic
	StartAfterInstall bool              `json:"start_after_install"`
	Emblem            string            `json:"emblem,omitempty"` // 8 to 16 of a-z and 0-9; empty = random
}

type UpdateServerRequest struct {
	Name          *string               `json:"name,omitempty"`
	Description   *string               `json:"description,omitempty"`
	OwnerID       *string               `json:"owner_id,omitempty"`  // admin only
	Suspended     *bool                 `json:"suspended,omitempty"` // admin only
	Limits        *template.Limits      `json:"limits,omitempty"`    // within the owner's quota
	Variables     map[string]string     `json:"variables,omitempty"` // merged
	Ports         map[string]int        `json:"ports,omitempty"`     // merged
	Start         *string               `json:"start,omitempty"`     // "" resets to the template's
	AutoStart     *bool                 `json:"auto_start,omitempty"`
	CrashRestart  *bool                 `json:"crash_restart,omitempty"`
	Emblem        *string               `json:"emblem,omitempty"`
	SleepMinutes  *int                  `json:"sleep_minutes,omitempty"`
	Relay         *bool                 `json:"relay,omitempty"`          // admin only
	PublicAddress *string               `json:"public_address,omitempty"` // "" removes it
	PublicStatus  *PublicStatusSettings `json:"public_status,omitempty"`  // url is ignored
}

type PowerRequest struct {
	Action string `json:"action"` // start|stop|restart|kill
}

type CommandRequest struct {
	Command string `json:"command"`
}

type ReinstallRequest struct {
	Wipe bool `json:"wipe"` // delete all files first
	// For a server with an unknown_version whose files stay one of these is
	// needed: the version that it really has, or a yes to whatever its settings
	// fetch now, which may be newer and then converts its world for good.
	Version      string `json:"version,omitempty"`
	AcceptUpdate bool   `json:"accept_update,omitempty"`
}

// Permissions a member can be given. Owners and admins have all of them.
const (
	PermConsoleRead    = "console.read"
	PermConsoleWrite   = "console.write"
	PermPower          = "power"
	PermFilesRead      = "files.read"
	PermFilesWrite     = "files.write"
	PermBackupsRead    = "backups.read"
	PermBackupsWrite   = "backups.write"
	PermSchedulesRead  = "schedules.read"
	PermSchedulesWrite = "schedules.write"
	PermSettingsRead   = "settings.read"
	PermSettingsWrite  = "settings.write"
	PermActivityRead   = "activity.read"
	PermMembersManage  = "members.manage"
	PermDatabasesRead  = "databases.read"
	PermDatabasesWrite = "databases.write"
)

type Member struct {
	UserID      string    `json:"user_id"`
	Username    string    `json:"username"`
	Email       string    `json:"email"`
	Permissions []string  `json:"permissions"`
	CreatedAt   time.Time `json:"created_at"`
}

type SaveMemberRequest struct {
	Login       string   `json:"login,omitempty"` // username or email; create only
	Permissions []string `json:"permissions"`
}

// ---------- files ----------

type FileEntry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"` // from the server root, always starting with "/"
	Type     string    `json:"type"` // file|dir|symlink
	Size     int64     `json:"size"`
	Mode     string    `json:"mode"` // "0644"
	Modified time.Time `json:"modified"`
	Editable bool      `json:"editable"` // small enough and looks like text
}

type FileList struct {
	Path      string      `json:"path"`
	Entries   []FileEntry `json:"entries"`             // directories first, then by name
	Truncated bool        `json:"truncated,omitempty"` // only the first 10,000 entries are listed
}

// FileOp is one of: mkdir{path} rename{path,to} copy{path,to} delete{paths}
// compress{paths,to} extract{path,to} chmod{path,mode}
type FileOp struct {
	Op    string   `json:"op"`
	Path  string   `json:"path,omitempty"`
	Paths []string `json:"paths,omitempty"`
	To    string   `json:"to,omitempty"`
	Mode  string   `json:"mode,omitempty"`
}

// ---------- backups ----------

type Backup struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	State       string     `json:"state"` // running|ready|failed
	Error       string     `json:"error,omitempty"`
	SizeBytes   int64      `json:"size_bytes"`
	SHA256      string     `json:"sha256,omitempty"`
	Locked      bool       `json:"locked"`     // never removed by rotation
	Location    string     `json:"location"`   // node|s3
	CreatedBy   string     `json:"created_by"` // username or "schedule: <name>"
	CreatedAt   time.Time  `json:"created_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

type CreateBackupRequest struct {
	Name     string `json:"name"`
	Location string `json:"location,omitempty"` // node|s3; empty = the default
}

type UpdateBackupRequest struct {
	Name   *string `json:"name,omitempty"`
	Locked *bool   `json:"locked,omitempty"`
}

type RestoreBackupRequest struct {
	Wipe bool `json:"wipe"` // remove current files first
}

// ---------- schedules ----------

type Schedule struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Cron       string         `json:"cron"`     // five fields
	Timezone   string         `json:"timezone"` // IANA
	Enabled    bool           `json:"enabled"`
	OnlyOnline bool           `json:"only_online"` // skip when the server is not running
	Steps      []ScheduleStep `json:"steps"`
	NextRunAt  *time.Time     `json:"next_run_at,omitempty"`
	LastRunAt  *time.Time     `json:"last_run_at,omitempty"`
	LastResult string         `json:"last_result,omitempty"` // ok|skipped|error: ...
}

type ScheduleStep struct {
	Action       string `json:"action"`        // command|power|backup
	Payload      string `json:"payload"`       // the command; start|stop|restart|kill; number of backups to keep ("0" = all)
	DelaySeconds int    `json:"delay_seconds"` // wait before this step
}

type SaveScheduleRequest struct {
	Name       string         `json:"name"`
	Cron       string         `json:"cron"`
	Timezone   string         `json:"timezone"`
	Enabled    bool           `json:"enabled"`
	OnlyOnline bool           `json:"only_online"`
	Steps      []ScheduleStep `json:"steps"`
}

// ---------- activity & webhooks ----------

type Activity struct {
	ID         string         `json:"id"`
	Event      string         `json:"event"` // "server.power", see docs/events.md
	ActorID    string         `json:"actor_id,omitempty"`
	ActorName  string         `json:"actor_name"` // username, "schedule", "system"
	ServerID   string         `json:"server_id,omitempty"`
	ServerName string         `json:"server_name,omitempty"`
	IP         string         `json:"ip,omitempty"`
	Data       map[string]any `json:"data,omitempty"`
	At         time.Time      `json:"at"`
}

type Webhook struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	URL        string     `json:"url"`
	Format     string     `json:"format"`            // json|discord|telegram
	ChatID     string     `json:"chat_id,omitempty"` // telegram; url is empty then
	Events     []string   `json:"events"`            // event names, "server.*" or "*"
	Enabled    bool       `json:"enabled"`
	LastStatus string     `json:"last_status,omitempty"` // "200 OK" or an error
	LastSentAt *time.Time `json:"last_sent_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type SaveWebhookRequest struct {
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Format  string   `json:"format"`
	Events  []string `json:"events"`
	Enabled bool     `json:"enabled"`
	// Telegram only. An empty token keeps the saved one.
	BotToken string `json:"bot_token,omitempty"`
	ChatID   string `json:"chat_id,omitempty"`
}

type CreatedWebhook struct {
	Webhook `tstype:",extends"`
	Secret  string `json:"secret"` // shown once
}

// ---------- templates ----------

type TemplateSummary struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Game        string          `json:"game"`
	Category    string          `json:"category"`
	Description string          `json:"description"`
	Color       string          `json:"color"`
	Verified    bool            `json:"verified"`
	Builtin     bool            `json:"builtin"`
	Systems     []string        `json:"systems"` // a node needs one of these: linux|macos|windows
	Limits      template.Limits `json:"limits"`
	ServerCount int             `json:"server_count"`
	Worlds      bool            `json:"worlds"` // can start with a world somebody already has
}

// ImportTemplateRequest accepts our YAML or a Pterodactyl/Pelican egg (JSON).
type ImportTemplateRequest struct {
	Content string `json:"content"`
	DryRun  bool   `json:"dry_run"`
}

type ImportTemplateResult struct {
	Source   string            `json:"source"` // gapura|pterodactyl
	Template template.Template `json:"template"`
	YAML     string            `json:"yaml"`
	Warnings []string          `json:"warnings"` // what could not be converted
	Saved    bool              `json:"saved"`
}

// ---------- realtime ----------

// Frame is one message on GET /api/servers/{id}/ws (both directions) and the
// data of each SSE message on GET /api/events. Type decides which field is set.
//
//	server ws, down: hello{state,busy,closed_port,stats,lines} line{lines} state{state,busy,closed_port} stats{stats}
//	                 install{lines} backup{backup} backup_deleted{backup} error{message}
//	                 restore{backup,message}: a restore ended; message says why it failed, empty = it worked
//	                 transfer{transfer}: progress; without transfer it ended well
//	                 addons{}: the list of add-ons changed
//	server ws, up:   command{command}
//	/api/events:     state{server_id,state,busy,closed_port} stats{server_id,stats}
//	                 node{node_id,online,node_stats,node_network} server_deleted{server_id} server_created{server_id}
//	                 network{server_id,address}: the address or something else in Invite changed
//	                 (server_created also when what the listener may do there has changed)
type Frame struct {
	Type       string        `json:"type"`
	ServerID   string        `json:"server_id,omitempty"`
	NodeID     string        `json:"node_id,omitempty"`
	State      ServerState   `json:"state,omitempty" tstype:"State"`
	Busy       string        `json:"busy,omitempty"`        // as in Server, whenever there is a state
	ClosedPort int           `json:"closed_port,omitempty"` // likewise
	Stats      *ServerStats  `json:"stats,omitempty"`
	NodeStats  *NodeStats    `json:"node_stats,omitempty"`
	Online     *bool         `json:"online,omitempty"`
	Network    *NodeNetwork  `json:"node_network,omitempty"`
	Address    string        `json:"address,omitempty"`
	Lines      []ConsoleLine `json:"lines,omitempty"`
	Backup     *Backup       `json:"backup,omitempty"`
	Transfer   *Transfer     `json:"transfer,omitempty"`
	Command    string        `json:"command,omitempty"`
	Message    string        `json:"message,omitempty"`
}

// ConsoleLine is one finished line. Text keeps SGR colour codes; every other
// control sequence is removed by the node.
type ConsoleLine struct {
	Seq    int64     `json:"seq"`    // increases within Run, for resume and de-duplication
	Run    int64     `json:"run"`    // changes at each process start
	Stream string    `json:"stream"` // out|err|in|sys
	Text   string    `json:"text"`
	At     time.Time `json:"at"`
}

// Overview feeds the home page.
type Overview struct {
	Servers       int        `json:"servers"`
	Running       int        `json:"running"`
	PlayersOnline int        `json:"players_online"`
	Nodes         int        `json:"nodes"`
	NodesOnline   int        `json:"nodes_online"`
	MemoryUsedMB  int        `json:"memory_used_mb"`
	MemoryTotalMB int        `json:"memory_total_mb"`
	Recent        []Activity `json:"recent"`
}
