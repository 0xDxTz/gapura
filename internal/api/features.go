package api

import "time"

// ---------- backup storage & transfers ----------

// BackupStorage is the S3-compatible bucket for backups away from the node.
// Nodes never see its keys: they get presigned addresses.
type BackupStorage struct {
	Configured bool   `json:"configured"`
	Endpoint   string `json:"endpoint"` // https://s3.example.com
	Region     string `json:"region"`
	Bucket     string `json:"bucket"`
	Prefix     string `json:"prefix"`
	PathStyle  bool   `json:"path_style"`
	AccessKey  string `json:"access_key"`
	Default    bool   `json:"default"` // new backups go here unless asked otherwise
}

type SaveBackupStorageRequest struct {
	Endpoint  string `json:"endpoint"`
	Region    string `json:"region"`
	Bucket    string `json:"bucket"`
	Prefix    string `json:"prefix"`
	PathStyle bool   `json:"path_style"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key,omitempty"` // empty keeps the saved one
	Default   bool   `json:"default"`
}

type TransferRequest struct {
	NodeID string         `json:"node_id"`
	Ports  map[string]int `json:"ports,omitempty"` // by port name; missing = automatic
}

type Transfer struct {
	ToNodeID   string    `json:"to_node_id"`
	ToNodeName string    `json:"to_node_name"`
	State      string    `json:"state"`   // packing|copying|unpacking|failed
	Percent    int       `json:"percent"` // of the present state, -1 = unknown
	Error      string    `json:"error,omitempty"`
	StartedAt  time.Time `json:"started_at"`
}

// ---------- SSH keys & password links ----------

type SSHKey struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Type        string     `json:"type"` // ssh-ed25519
	Fingerprint string     `json:"fingerprint"`
	CreatedAt   time.Time  `json:"created_at"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
}

type CreateSSHKeyRequest struct {
	Name      string `json:"name"` // empty = the comment of the key
	PublicKey string `json:"public_key"`
}

// PasswordLink lets one person choose a password once, without the admin
// knowing it.
type PasswordLink struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

type PasswordLinkInfo struct {
	Username string `json:"username"`
}

type UsePasswordLinkRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// ---------- databases ----------

type DatabaseHost struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Host         string    `json:"host"`
	Port         int       `json:"port"`
	Username     string    `json:"username"`
	PublicHost   string    `json:"public_host"`   // what games connect to; empty = host
	MaxDatabases int       `json:"max_databases"` // 0 = no limit
	Databases    int       `json:"databases"`
	Leftover     int       `json:"leftover"`             // of deleted servers; dropped as soon as the host answers
	LastError    string    `json:"last_error,omitempty"` // why that did not work the last time
	CreatedAt    time.Time `json:"created_at"`
}

type SaveDatabaseHostRequest struct {
	Name         string `json:"name"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	Username     string `json:"username"`
	Password     string `json:"password,omitempty"` // empty keeps the saved one
	PublicHost   string `json:"public_host"`
	MaxDatabases int    `json:"max_databases"`
}

type Database struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Username  string    `json:"username"`
	Password  string    `json:"password,omitempty"` // only for callers with databases.write
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	HostID    string    `json:"host_id"`
	HostName  string    `json:"host_name"`
	CreatedAt time.Time `json:"created_at"`
}

// DatabaseList also says whether another one may be created.
type DatabaseList struct {
	Items     []Database `json:"items"`
	Hosts     []Named    `json:"hosts"`     // where the caller could create one
	Remaining int        `json:"remaining"` // of the owner's quota, -1 = no limit
}

type Named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type CreateDatabaseRequest struct {
	Name   string `json:"name"` // the panel puts s_<server id>_ in front
	HostID string `json:"host_id,omitempty"`
}

// ---------- add-ons ----------

// Addon is a plugin or mod the panel installed.
type Addon struct {
	ID          string       `json:"id"`
	Source      string       `json:"source"` // modrinth|hangar
	ProjectID   string       `json:"project_id"`
	Slug        string       `json:"slug"`
	Name        string       `json:"name"`
	Icon        string       `json:"icon,omitempty"` // path on the panel
	URL         string       `json:"url"`            // project page
	VersionID   string       `json:"version_id"`
	Version     string       `json:"version"`
	File        string       `json:"file"`
	Enabled     bool         `json:"enabled"`
	Dependency  bool         `json:"dependency"` // came along with another one
	Missing     bool         `json:"missing"`    // its file is gone or was replaced by hand
	Update      *AddonUpdate `json:"update,omitempty"`
	InstalledAt time.Time    `json:"installed_at"`
	NeededBy    []string     `json:"needed_by"` // names of installed add-ons that require this one
}

type AddonUpdate struct {
	VersionID string `json:"version_id"`
	Version   string `json:"version"`
}

// AddonList is empty with Supported false when the template has no add-ons.
type AddonList struct {
	Supported   bool     `json:"supported"`
	Kind        string   `json:"kind"`         // plugin|mod
	GameVersion string   `json:"game_version"` // what is searched for; empty = unknown
	Sources     []string `json:"sources"`
	Items       []Addon  `json:"items"`
	Unmanaged   []string `json:"unmanaged"` // files in the folder nobody installed here
	// RestartNeeded: the panel changed what the running game loaded when it started.
	RestartNeeded bool `json:"restart_needed"`
}

type AddonProject struct {
	Source      string    `json:"source"`
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Summary     string    `json:"summary"`
	Author      string    `json:"author"`
	Downloads   int       `json:"downloads"`
	Icon        string    `json:"icon,omitempty"` // path on the panel
	URL         string    `json:"url"`
	Categories  []string  `json:"categories"`
	UpdatedAt   time.Time `json:"updated_at"`
	InstalledID string    `json:"installed_id,omitempty"` // of the Addon
}

type AddonVersion struct {
	ID           string    `json:"id"`
	Version      string    `json:"version"`
	Channel      string    `json:"channel"` // release|beta|alpha
	GameVersions []string  `json:"game_versions"`
	Compatible   bool      `json:"compatible"`
	SizeBytes    int64     `json:"size_bytes"`
	PublishedAt  time.Time `json:"published_at"`
}

type AddonProjectDetail struct {
	AddonProject `tstype:",extends"`
	Versions     []AddonVersion `json:"versions"` // newest first, at most 50
}

type InstallAddonRequest struct {
	Source    string `json:"source"`
	ProjectID string `json:"project_id"`
	VersionID string `json:"version_id,omitempty"` // empty = newest compatible release
}

type UpdateAddonRequest struct {
	Enabled   *bool   `json:"enabled,omitempty"`
	VersionID *string `json:"version_id,omitempty"` // "" = newest compatible release
}

// AddonChange tells what one install or update did, dependencies included.
type AddonChange struct {
	Items    []Addon  `json:"items"`
	Warnings []string `json:"warnings"`
}

// ---------- public status ----------

type PublicStatusSettings struct {
	Slug        string `json:"slug"` // empty = no public page
	ShowPlayers bool   `json:"show_players"`
	URL         string `json:"url"` // set by the panel
}

// PublicStatus is all a stranger may see.
type PublicStatus struct {
	Name      string      `json:"name"`
	Game      string      `json:"game"`
	Color     string      `json:"color"`
	Emblem    string      `json:"emblem"`
	State     ServerState `json:"state" tstype:"State"` // online|offline|starting|sleeping, never more detail
	Address   string      `json:"address"`
	Players   *Players    `json:"players,omitempty"` // names only when the owner shows them
	UpdatedAt time.Time   `json:"updated_at"`
}

// ---------- imports from Pterodactyl or Pelican ----------

type CreateImportRequest struct {
	URL            string `json:"url"`
	ApplicationKey string `json:"application_key"` // ptla_…
	ClientKey      string `json:"client_key"`      // ptlc_… of an admin; needed for files
}

// Import is both the plan people choose from and the progress of running it.
type Import struct {
	ID        string         `json:"id"`
	URL       string         `json:"url"`
	Panel     string         `json:"panel"`         // pterodactyl|pelican
	Version   string         `json:"panel_version"` // its main version, "1" or "2"
	CanFiles  bool           `json:"can_files"`     // false without a client key
	State     string         `json:"state"`         // planned|running|done|failed|cancelled
	Error     string         `json:"error,omitempty"`
	Users     []ImportUser   `json:"users"`
	Servers   []ImportServer `json:"servers"`
	Warnings  []string       `json:"warnings"` // what will not come along
	CreatedAt time.Time      `json:"created_at"`
}

type ImportUser struct {
	SourceID string `json:"source_id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Admin    bool   `json:"admin"`             // there; everyone becomes an ordinary user here
	UserID   string `json:"user_id,omitempty"` // the existing or created user here
	State    string `json:"state"`             // new|exists|created|failed
	Error    string `json:"error,omitempty"`
}

type ImportServer struct {
	SourceID     string   `json:"source_id"`
	Name         string   `json:"name"`
	Owner        string   `json:"owner"` // username there
	Egg          string   `json:"egg"`
	TemplateID   string   `json:"template_id"` // proposal: a catalog template or the converted egg
	TemplateName string   `json:"template_name"`
	Converted    bool     `json:"converted"` // the proposal is the server's own egg; it appears under Templates when used
	Node         string   `json:"node"`      // there
	MemoryMB     int      `json:"memory_mb"`
	DiskMB       int      `json:"disk_mb"`
	Databases    int      `json:"databases"`
	Running      bool     `json:"running"`
	Warnings     []string `json:"warnings"`
	ServerID     string   `json:"server_id,omitempty"` // once created here
	State        string   `json:"state"`               // new|waiting|creating|packing|copying|done|failed|skipped
	Percent      int      `json:"percent"`             // -1 = unknown
	Error        string   `json:"error,omitempty"`
}

type RunImportRequest struct {
	Users   []string             `json:"users"` // source ids
	Servers []ImportServerChoice `json:"servers"`
}

type ImportServerChoice struct {
	SourceID   string `json:"source_id"`
	TemplateID string `json:"template_id,omitempty"` // empty = the proposal
	NodeID     string `json:"node_id,omitempty"`     // empty = automatic
	Files      bool   `json:"files"`
}

// ---------- problem reports ----------

// Report is for pasting into a public issue. It holds no names, addresses, paths,
// values of settings, console lines or error texts.
type Report struct {
	Text string `json:"text"` // Markdown, always English
	// IssueURL opens the form for it. The text is not part of the address.
	IssueURL string `json:"issue_url"`
}

// ---------- bring a world ----------

// World is the world of Minecraft: Java Edition that somebody uploaded to start
// a server with. Everybody has room for one.
type World struct {
	// Revision is new with every upload. Creating a server names it, so that
	// nobody agrees to a world that they have not seen.
	Revision  string        `json:"revision,omitempty"`
	State     string        `json:"state"`                // none|ready|running|done
	Step      string        `json:"step,omitempty"`       // while running: settling (after a restart of the panel)|waiting (for the worlds of others)|checking|installing|copying|finishing
	Percent   int           `json:"percent"`              // of the step, -1 = unknown
	Error     string        `json:"error,omitempty"`      // why the last try failed; nothing was left of it
	ServerID  string        `json:"server_id,omitempty"`  // when done, or while settling
	MaxBytes  int64         `json:"max_bytes"`            // largest zip there is room for right now
	ExpiresAt *time.Time    `json:"expires_at,omitempty"` // when the upload is deleted
	Preview   *WorldPreview `json:"preview,omitempty"`
}

// WorldPreview is what the archive says. Names in it were chosen by strangers.
type WorldPreview struct {
	Name       string       `json:"name"`
	Version    string       `json:"version"` // of Minecraft; the server gets the same
	LastPlayed *time.Time   `json:"last_played,omitempty"`
	Nether     bool         `json:"nether"` // false: nobody was there, or it is not in the archive
	End        bool         `json:"end"`
	Hardcore   bool         `json:"hardcore"`
	Difficulty string       `json:"difficulty,omitempty"` // peaceful|easy|normal|hard; a server has its own, so these two are only proposals
	GameMode   string       `json:"game_mode,omitempty"`  // survival|creative|adventure|spectator
	Loader     string       `json:"loader,omitempty"`     // it was opened with this mod loader, without a trace of mods that it needs
	Players    WorldPlayers `json:"players"`
	// DataPacks run commands in the game. At most 20 names, DataPackCount is all.
	DataPacks     []string      `json:"data_packs"`
	DataPackCount int           `json:"data_pack_count"`
	LeftOut       []string      `json:"left_out"` // in the archive, but not part of the world; at most 20
	LeftOutCount  int           `json:"left_out_count"`
	Targets       []WorldTarget `json:"targets"`
}

// WorldPlayers counts whose inventory, position and so on is in the world.
type WorldPlayers struct {
	ByAccount int `json:"by_account"` // found again while Minecraft accounts are checked
	ByName    int `json:"by_name"`    // found again only without that check
	// Owner is who played it alone: account|name like the above, lost when the
	// world has no file of theirs, "" when it was on a server.
	Owner string `json:"owner,omitempty"`
}

// WorldTarget is a template that can take worlds.
type WorldTarget struct {
	TemplateID string `json:"template_id"`
	SizeBytes  int64  `json:"size_bytes"`        // unpacked, what of the archive it gets
	Problem    string `json:"problem,omitempty"` // why it cannot take this one
}

// BringWorldRequest creates a server with the uploaded world. The world decides
// the version of Minecraft and with it that of Java, whatever Server says.
type BringWorldRequest struct {
	Revision        string              `json:"revision"` // of the World whose preview was shown; 409 when there is another by now
	Server          CreateServerRequest `json:"server"`
	AcceptDataPacks bool                `json:"accept_data_packs"` // needed when there are any
	AcceptLoader    bool                `json:"accept_loader"`     // needed when there is one
}
