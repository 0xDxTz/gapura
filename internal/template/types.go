// Package template defines the game template format (YAML), its validation and
// interpolation, the embedded catalog, and the Pterodactyl/Pelican egg importer.
package template

// Template describes how to install, start, watch and stop one kind of game
// server. Any string marked "interpolated" may use {{KEY}} where KEY is a
// variable key or a built-in:
//
//	SERVER_ID, SERVER_NAME, MEMORY_MB, CPU_PERCENT, DISK_MB, BIND_IP,
//	PORT (the primary port), PORT_<NAME> (upper-cased port name)
//
// The same keys are exported as environment variables to install scripts and
// to the game process.
type Template struct {
	ID          string `yaml:"id" json:"id"`             // slug, unique: "minecraft-paper"
	Name        string `yaml:"name" json:"name"`         // "Paper"
	Game        string `yaml:"game" json:"game"`         // "Minecraft: Java Edition"
	Category    string `yaml:"category" json:"category"` // minecraft|survival|shooter|sandbox|racing|voice|generic
	Description string `yaml:"description" json:"description"`
	Author      string `yaml:"author,omitempty" json:"author,omitempty"`
	Website     string `yaml:"website,omitempty" json:"website,omitempty"`
	Version     int    `yaml:"version" json:"version"`
	Color       string `yaml:"color,omitempty" json:"color,omitempty"` // "#rrggbb", seeds the server emblem
	// Verified is true only when maintainers have really installed and booted it.
	Verified bool `yaml:"verified,omitempty" json:"verified"`
	// Evidence says how far a verified template has got, one of EvidenceLevels.
	// Empty means that nobody of the project has tried it, or only says "verified".
	Evidence string `yaml:"evidence,omitempty" json:"evidence,omitempty"`

	// Systems lists where the game's server runs: linux, macos, windows. Left
	// out it is linux alone, which is what every egg was written for.
	Systems []string `yaml:"systems,omitempty" json:"systems"`

	Runtime   Runtime    `yaml:"runtime,omitempty" json:"runtime"`
	Variables []Variable `yaml:"variables,omitempty" json:"variables"`
	Ports     []Port     `yaml:"ports" json:"ports"`
	Limits    Limits     `yaml:"limits" json:"limits"` // recommended defaults
	Install   Install    `yaml:"install" json:"install"`

	Start  string            `yaml:"start" json:"start"`                 // interpolated; run by /bin/sh -c in the server directory
	TTY    bool              `yaml:"tty,omitempty" json:"tty"`           // allocate a PTY instead of pipes
	Env    map[string]string `yaml:"env,omitempty" json:"env,omitempty"` // interpolated values
	Stop   Stop              `yaml:"stop" json:"stop"`
	Ready  Ready             `yaml:"ready,omitempty" json:"ready"`
	Files  []ConfigFile      `yaml:"files,omitempty" json:"files"` // patched before every start
	Query  *Query            `yaml:"query,omitempty" json:"query,omitempty"`
	Addons *Addons           `yaml:"addons,omitempty" json:"addons,omitempty"`
	// Notices are shown before creation (EULA, needs a licence key, ...).
	Notices []string `yaml:"notices,omitempty" json:"notices,omitempty"`
}

// Runtime lists toolchains the node must provide. Java is fetched on demand
// (Eclipse Temurin JRE) and shared between servers; nothing is installed on the OS.
type Runtime struct {
	Java     string `yaml:"java,omitempty" json:"java,omitempty"`         // major version, interpolated: "21" or "{{JAVA_VERSION}}"
	SteamCMD bool   `yaml:"steamcmd,omitempty" json:"steamcmd,omitempty"` // provides $STEAMCMD
	Wine     bool   `yaml:"wine,omitempty" json:"wine,omitempty"`         // must already exist on the host
}

type Variable struct {
	Key         string   `yaml:"key" json:"key"` // [A-Z][A-Z0-9_]*
	Name        string   `yaml:"name" json:"name"`
	Description string   `yaml:"description,omitempty" json:"description,omitempty"`
	Type        string   `yaml:"type" json:"type"` // string|int|bool|select|secret
	Default     string   `yaml:"default,omitempty" json:"default"`
	Options     []string `yaml:"options,omitempty" json:"options,omitempty"` // for select
	// Labels names options for people, by option value: {"1": "Small"}.
	Labels    map[string]string `yaml:"labels,omitempty" json:"labels,omitempty"`
	Required  bool              `yaml:"required,omitempty" json:"required"`
	Pattern   string            `yaml:"pattern,omitempty" json:"pattern,omitempty"` // RE2, whole-string match
	Min       *int              `yaml:"min,omitempty" json:"min,omitempty"`
	Max       *int              `yaml:"max,omitempty" json:"max,omitempty"`
	AdminOnly bool              `yaml:"admin_only,omitempty" json:"admin_only"`
	// Reinstall marks variables that only take effect on reinstall (e.g. version).
	Reinstall bool `yaml:"reinstall,omitempty" json:"reinstall"`
}

type Port struct {
	Name     string `yaml:"name" json:"name"`         // "game", "query", "rcon"; first one is primary
	Protocol string `yaml:"protocol" json:"protocol"` // tcp|udp|both
	Default  int    `yaml:"default" json:"default"`
	// Offset ties the port to the primary one: the panel always assigns
	// primary+Offset. For games that compute further ports themselves.
	// 0 = independent; not allowed on the primary port.
	Offset int `yaml:"offset,omitempty" json:"offset,omitempty"`
	// Internal ports are for running the server (rcon, telnet, web admin), not
	// for playing. The panel never opens them to the internet by itself.
	Internal bool `yaml:"internal,omitempty" json:"internal,omitempty"`
	// Listens is what of the protocol is open from the moment the game is
	// ready: tcp|udp|both. The node looks, and warns when it is not. Left out,
	// nobody knows, and nobody looks.
	Listens string `yaml:"listens,omitempty" json:"listens,omitempty"`
	// MustBeFree marks a port that the game opens without SO_REUSEADDR, so not
	// while any connection to it is still expiring. The node probes the ports of
	// every game before a start, and this one the same way.
	MustBeFree bool `yaml:"must_be_free,omitempty" json:"must_be_free,omitempty"`
}

type Limits struct {
	MemoryMB   int `yaml:"memory_mb" json:"memory_mb"`
	CPUPercent int `yaml:"cpu_percent,omitempty" json:"cpu_percent"` // 100 = one core, 0 = unlimited
	DiskMB     int `yaml:"disk_mb,omitempty" json:"disk_mb"`         // 0 = unlimited
}

type Install struct {
	// Script is run by bash with `set -euo pipefail` in the server directory,
	// inside the same sandbox as the game. curl, unzip, tar and jq-free
	// helpers are documented in docs/templates.md.
	Script string `yaml:"script" json:"script"`
}

type Stop struct {
	Command        string `yaml:"command,omitempty" json:"command,omitempty"`       // typed on stdin
	Signal         string `yaml:"signal,omitempty" json:"signal,omitempty"`         // SIGINT|SIGTERM|SIGQUIT; used when Command is empty
	TimeoutSeconds int    `yaml:"timeout_seconds,omitempty" json:"timeout_seconds"` // then SIGKILL; default 30
}

// Ready moves a server from starting to running. With no regex the server is
// running as soon as the process is up.
type Ready struct {
	Regex string `yaml:"regex,omitempty" json:"regex,omitempty"`
}

type ConfigFile struct {
	Path   string `yaml:"path" json:"path"`
	Format string `yaml:"format" json:"format"`           // properties|ini|json|yaml|text
	Create bool   `yaml:"create,omitempty" json:"create"` // create when missing
	// Set maps a key to an interpolated value. ini: "section.key"; json/yaml: dotted
	// path; text: the key is a line prefix, the whole line is replaced.
	Set map[string]string `yaml:"set" json:"set"`
	// Keep names keys of Set that people also change in the game. They are
	// written when the setting was changed in the panel, and otherwise only
	// where the file says nothing.
	Keep []string `yaml:"keep,omitempty" json:"keep,omitempty"`
}

type Query struct {
	Type string `yaml:"type" json:"type"` // minecraft|bedrock|source
	Port string `yaml:"port" json:"port"` // port name
}

// Addons says which plugins or mods fit and where they go, for the installer
// on the Add-ons tab.
type Addons struct {
	Kind    string   `yaml:"kind" json:"kind"`                         // plugin|mod
	Dir     string   `yaml:"dir" json:"dir"`                           // from the server root: "plugins"
	Loaders []string `yaml:"loaders" json:"loaders"`                   // as Modrinth names them, best first: [paper, spigot, bukkit]
	Hangar  string   `yaml:"hangar,omitempty" json:"hangar,omitempty"` // platform there: PAPER|VELOCITY|WATERFALL
	// VersionFile is written by the install script and holds the real game
	// version, because the variable may say "latest".
	VersionFile string `yaml:"version_file,omitempty" json:"version_file,omitempty"`
}
