// Package report writes the text that somebody pastes into a public issue when
// something does not work. A stranger has to understand the problem from it, and
// nobody may regret having posted it.
//
// So it works the other way round than a dump that is cleaned afterwards: every
// line is put in on purpose, and every value is a number, a word of a fixed set,
// or a name that this program brought along itself. Whatever does not fit is
// called "other". Names of servers, nodes and people, addresses, paths, values of
// settings, console lines and error texts have no way in.
package report

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/0xDxTz/gapura/internal/brand"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/template"
	"github.com/0xDxTz/gapura/internal/version"
)

// IssueURL is where a report goes. It carries nothing of it: addresses stay in
// the history of the browser and in logs on the way.
const IssueURL = brand.RepoURL + "/issues/new?template=bug.yml"

// Report has a part for everything that could be found out, and that the person
// who asks may see.
type Report struct {
	Version string
	// Program is nil for people who may not see the machine; the same is true for Node.
	Program *Program
	Node    *Node
	Server  *Server
}

// Program is this program and the machine it runs on.
type Program struct {
	Commit       string
	Machine      Machine
	Installation string
	Schema       Schema
	Offline      *Offline
}

// Offline is what only "gapura report" says, which does not need the panel.
type Offline struct {
	Data    string // state of the data directory, one of DataStates
	Service *Service
	Servers map[string]int // how many of them by state
}

// Service is how the service manager sees the panel.
type Service struct {
	State    string // one of ServiceStates
	ExitCode int    // -1 = not known
	Restarts int    // likewise
	Log      string // why it ended, out of its log; only the reason is printed
}

type Machine struct{ OS, Kernel, Arch string }

// Node is the machine with the games.
type Node struct {
	Local        bool
	Online       string // yes|no|"" = nobody asked
	Version      string
	SameBuild    string // as the panel: yes|no|"" = not known, see SameBuild
	Machine      Machine
	Installation string
	Driver       string
	Isolation    string
	Warnings     []string // as the node says them; only the reasons are printed
	MemoryMB     int
	MemoryUsedMB int
	DiskMB       int
	DiskUsedMB   int
	Router       string // state of api.PortStatus
	Servers      int
}

// Server is the one that has the problem.
type Server struct {
	Template    Template
	GameVersion string
	State       string
	// Held is why it may not start whatever its state: suspended|waiting-for-world.
	Held         string
	Busy         string
	Since        time.Duration // in this state; 0 = not known
	Ended        *nodeapi.Ending
	Started      *nodeapi.Start
	EndedUnknown bool   // the node did not tell
	InstallError string // only the reason is printed
	ClosedPort   int
	ClosedProto  string // tcp|udp, "" = the node is older and did not tell
	SleepMinutes int
	Invite       *Invite // nil = not known without the panel
	Settings     *Settings
	Limits       template.Limits
	CrashRestart bool
	NeedsRestart bool
	Now          time.Time
}

type Invite struct {
	Way, Reach, Problem string
	Port                int // that the problem is about
}

const (
	unknown  = "not known"
	hidden   = "not shown, this needs the permission to read the settings"
	adminish = "not shown, only an admin sees it"
)

// DataStates and ServiceStates are in the order in which they come to mind.
var (
	DataStates    = []string{"found", "missing", "empty", "not-readable", "belongs-to-another-user"}
	ServiceStates = []string{"running", "starting", "stopping", "stopped", "failed", "not-installed"}
)

// pick lets a word through when it is one of the list.
func pick(word string, list ...string) string {
	switch {
	case word == "":
		return unknown
	case slices.Contains(list, word):
		return word
	}
	return Other
}

type writer struct{ strings.Builder }

func (w *writer) title(s string) { fmt.Fprintf(w, "\n**%s**\n\n", s) }

func (w *writer) line(key, format string, a ...any) {
	fmt.Fprintf(w, "- %s: %s\n", key, fmt.Sprintf(format, a...))
}

// Text is Markdown with the same keys in the same order every time, so that two
// reports can be compared. English, because it is for the maintainers.
func (r Report) Text() string {
	var w writer
	w.WriteString("**Gapura report**\n\n")
	if p := r.Program; p != nil {
		w.line("Gapura", "%s (%s)", versionOf(r.Version), commitOf(p.Commit))
		w.line("System", "%s", p.Machine)
		w.line("Installation", "%s", pick(p.Installation, Installations...))
		w.line("Database", "%s", p.Schema)
		if o := p.Offline; o != nil {
			w.line("Data directory", "%s", pick(o.Data, DataStates...))
			w.line("Service", "%s", o.Service)
			w.line("Servers", "%s", states(o.Servers))
		}
		if r.Node == nil {
			w.line("Node", unknown)
		}
	} else {
		w.line("Gapura", "%s", versionOf(r.Version))
		w.line("Machine and node", adminish)
	}
	if r.Node != nil {
		r.Node.write(&w)
	}
	if r.Server != nil {
		r.Server.write(&w)
	}
	return w.String()
}

func (n Node) write(w *writer) {
	w.title("Node")
	kind := "remote"
	if n.Local {
		kind = "built in"
	}
	w.line("Kind", "%s, connected: %s", kind, pick(n.Online, "yes", "no"))
	w.line("Gapura", "%s, same build as the panel: %s", releaseOf(n.Version), pick(n.SameBuild, "yes", "no"))
	w.line("System", "%s", n.Machine)
	w.line("Installation", "%s", pick(n.Installation, Installations...))
	w.line("Isolation", "%s, %s", pick(n.Isolation, "strong", "sandbox", "none"),
		pick(n.Driver, "systemd-system", "systemd-user", "process"))
	w.line("Warnings", "%s", list(Warnings(n.Warnings)))
	w.line("Free memory", "%s", free(n.MemoryMB, n.MemoryUsedMB))
	w.line("Free disk", "%s", free(n.DiskMB, n.DiskUsedMB))
	w.line("Router", "%s", pick(n.Router, routerStates...))
	w.line("Servers", "%d", n.Servers)
}

var (
	serverStates = []string{"installing", "install_failed", "offline", "starting", "running", "stopping", "crashed", "sleeping", "unknown"}
	routerStates = []string{"off", "searching", "open", "direct", "none", "offline", "cgnat", "double_nat", "refused", "conflict"}
	ways         = []string{"local", "router", "direct", "relay", "custom"}
	reaches      = []string{"proven", "unverified", "unlikely"}
	problems     = append([]string{"lan", "no_address", "closed", "relay_connecting", "relay_down", "relay_token", "relay_key", "relay_disabled",
		"relay_full", "relay_missing", "relay_closed", "relay_lan", "relay_game", "public_ip", "public_ip_changed", "public_ip_restart",
		"custom_game", "custom_private"}, routerStates...)
	signals = []string{"SIGHUP", "SIGINT", "SIGQUIT", "SIGILL", "SIGTRAP", "SIGABRT", "SIGBUS", "SIGFPE", "SIGKILL", "SIGUSR1", "SIGSEGV",
		"SIGUSR2", "SIGPIPE", "SIGALRM", "SIGTERM", "SIGXCPU", "SIGXFSZ", "SIGSYS"}
)

func (s Server) write(w *writer) {
	w.title("Server")
	w.line("Template", "%s", s.Template)
	w.line("Game version", "%s", gameVersion(s.GameVersion, s.Template.id))
	state := pick(s.State, serverStates...)
	if s.Held != "" {
		state += ", " + pick(s.Held, "suspended", "waiting-for-world")
	}
	if s.Busy != "" {
		state += ", busy: " + pick(s.Busy, "restore", "transfer")
	}
	if s.Since > 0 {
		state += ", for " + roughly(s.Since)
	}
	w.line("State", "%s", state)
	end, why := unknown, unknown
	if e := s.Ended; e != nil {
		end, why = s.ending(*e)
	} else if !s.EndedUnknown {
		end, why = "not recorded", None
	}
	w.line("Last end", "%s", end)
	w.line("Reason", "%s", why)
	w.line("Install error", "%s", Reason(s.InstallError))
	closed := None
	if s.ClosedPort > 0 {
		closed = strconv.Itoa(s.ClosedPort) + ", protocol " + pick(s.ClosedProto, "tcp", "udp")
	}
	before, after := s.ports()
	w.line("Ports before the start", "%s", before)
	w.line("Ports after the start", "%s", after)
	w.line("Closed port", "%s", closed)
	if i := s.Invite; i != nil {
		problem := None
		if i.Problem != "" {
			problem = pick(i.Problem, problems...)
			if i.Port > 0 {
				problem += " (port " + strconv.Itoa(i.Port) + ")"
			}
		}
		w.line("Friends", "way: %s, reach: %s, problem: %s", pick(i.Way, ways...), pick(i.Reach, reaches...), problem)
	} else {
		w.line("Friends", unknown)
	}
	if s.SleepMinutes > 0 {
		w.line("Sleeps", "after %d minutes", s.SleepMinutes)
	} else {
		w.line("Sleeps", "never")
	}
	w.line("Limits", "%s memory, %s processor, %s disk", limit(s.Limits.MemoryMB, " MB"), limit(s.Limits.CPUPercent, " %"), limit(s.Limits.DiskMB, " MB"))
	w.line("Changed settings", "%s", s.Settings)
	w.line("Start command", "%s", s.Settings.startText())
	w.line("Restarts after a crash", "%s", yes(s.CrashRestart))
	w.line("Waits for a restart", "%s", yes(s.NeedsRestart))
}

func (s Server) ending(e nodeapi.Ending) (end, why string) {
	end = map[string]string{"run": "game", "install": "installation"}[e.Kind]
	if end == "" {
		end = Other
	}
	switch {
	case e.Signal != "":
		end += ", " + pick(e.Signal, signals...)
	case e.Code < 0:
		end += ", no exit code"
	default:
		end += fmt.Sprintf(", exit code %d", e.Code)
	}
	switch {
	case e.By == "":
		end += ", by itself"
	default:
		end += ", asked by: " + pick(e.By, "stop", "shutdown")
	}
	if e.Kind == "run" && !e.Ready {
		end += ", before it was ready"
	}
	if !e.At.IsZero() {
		end += ", " + roughly(s.Now.Sub(e.At)) + " ago"
	}
	switch {
	case e.OutOfMemory:
		why = "over-the-memory-limit"
	case e.Why == "" && (e.By != "" || e.Code == 0):
		why = None
	case e.Why == "":
		why = unknown
	case known(e.Why):
		why = e.Why
	default:
		why = Other
	}
	return end, why
}

// ports says what the node saw of them. That a start waited says nothing about
// the reason.
func (s Server) ports() (before, after string) {
	switch {
	case s.Started == nil && s.EndedUnknown:
		return unknown, unknown
	case s.Started == nil:
		return "not recorded", "not recorded"
	}
	before = "free"
	if w := s.Started.Wait; w != "" {
		code := map[string]string{"waiting": "waiting-for-port", "waited": "waited-for-port"}[w]
		if code == "" {
			code = Other
		}
		before = code + ", " + roughly(time.Duration(min(max(s.Started.Seconds, 0), 1e6))*time.Second)
	}
	after = map[string]string{"": "check-not-begun", "unfinished": "check-not-finished", "passed": "check-finished, no closed port found",
		"closed": "check-finished, closed port found", "nothing": "nothing-to-check"}[s.Started.Check]
	if after == "" {
		after = Other
	}
	return before, after
}

func (m Machine) String() string {
	out := systemName(m.OS) + ", " + pick(m.Arch, "amd64", "arm64") + ", kernel " + kernel(m.Kernel)
	if strings.Contains(strings.ToLower(m.Kernel), "microsoft") {
		out += ", WSL2"
	}
	return out
}

func (s *Service) String() string {
	if s == nil {
		return unknown
	}
	out := pick(s.State, ServiceStates...)
	if s.State == "" || s.State == "not-installed" {
		return out
	}
	if s.ExitCode >= 0 {
		out += fmt.Sprintf(", last exit code %d", s.ExitCode)
	}
	if s.Restarts >= 0 {
		out += fmt.Sprintf(", restarted %d times", s.Restarts)
	}
	return out + ", last error: " + ServiceReason(s.Log)
}

func states(count map[string]int) string {
	if count == nil {
		return unknown
	}
	sum, named := 0, 0
	for _, n := range count {
		sum += n
	}
	var out []string
	for _, state := range serverStates {
		if n := count[state]; n > 0 {
			named += n
			out = append(out, fmt.Sprintf("%d %s", n, state))
		}
	}
	if named < sum {
		out = append(out, fmt.Sprintf("%d %s", sum-named, Other))
	}
	if sum == 0 {
		return "0"
	}
	return fmt.Sprintf("%d (%s)", sum, strings.Join(out, ", "))
}

func list(words []string) string {
	if len(words) == 0 {
		return None
	}
	return strings.Join(words, ", ")
}

func yes(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func limit(n int, unit string) string {
	if n <= 0 {
		return "unlimited"
	}
	return strconv.Itoa(n) + unit
}

// free is rounded: exact numbers say more about a machine than they help.
func free(total, used int) string {
	if total <= 0 {
		return unknown
	}
	return "about " + size(max(total-used, 0)) + " of " + size(total)
}

func size(mb int) string {
	switch {
	case mb < 100:
		return "0 GB"
	case mb < 950:
		return fmt.Sprintf("0.%d GB", (mb+50)/100)
	case mb < 10*1024:
		return fmt.Sprintf("%.1f GB", float64(mb)/1024)
	case mb < 100*1024:
		return fmt.Sprintf("%d GB", (mb+512)/1024)
	}
	return fmt.Sprintf("%d GB", (mb/1024+5)/10*10)
}

func roughly(d time.Duration) string {
	one := func(n int, unit string) string {
		if n != 1 {
			unit += "s"
		}
		return fmt.Sprintf("about %d %s", n, unit)
	}
	switch {
	case d < time.Minute:
		return "less than a minute"
	case d < time.Hour:
		return one(int(d.Minutes()), "minute")
	case d < 48*time.Hour:
		return one(int(d.Hours()), "hour")
	case d < 60*24*time.Hour:
		return one(int(d.Hours()/24), "day")
	}
	return "more than two months"
}

var (
	versionText = regexp.MustCompile(`^(dev|[0-9a-f]{7,40}|v\d{1,4}\.\d{1,4}\.\d{1,4}(-(alpha|beta|rc)[.-]?\d{0,3})?(-\d{1,5}-g[0-9a-f]{7,40})?)(-dirty)?$`)
	// What we publish, and nothing else. Nodes may say anything.
	releaseText = regexp.MustCompile(`^v\d{1,2}\.\d{1,3}\.\d{1,3}$`)
	commitText  = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	// What follows a number must not make it longer: 10.0.0.5 is no kernel.
	kernelText = regexp.MustCompile(`^(\d{1,3}\.\d{1,3}(?:\.\d{1,6})?)(?:[^.\d]|$)`)
	systemText = regexp.MustCompile(`^\D{0,12}?(\d{1,5}(?:\.\d{1,3}){0,2})(?:[^.\d]|$)`)
	gameText   = regexp.MustCompile(`^(\d{1,4}(\.\d{1,5}){0,2}(-(pre|rc)-?\d{1,2})?|\d\dw\d\d[a-z])$`)
)

var fourText = regexp.MustCompile(`^(1\.\d{1,3}\.\d{1,3})\.\d{1,3}$`)

func match(v string, pattern *regexp.Regexp) string {
	switch found := pattern.FindStringSubmatch(v); {
	case v == "":
		return unknown
	case found == nil:
		return Other
	default:
		return found[1]
	}
}

func versionOf(v string) string {
	switch {
	case v == "":
		return unknown
	case versionText.MatchString(v):
		return v
	}
	return Other
}

// releaseOf is the version of another machine.
func releaseOf(v string) string {
	switch {
	case v == "":
		return unknown
	case releaseText.MatchString(v):
		return v
	case versionText.MatchString(v):
		return "development build"
	}
	return Other
}

// SameBuild compares what a node says about itself with this program: yes, no or
// "" when there is nothing to compare. The commit it names is not printed, since
// any token could stand there.
func SameBuild(nodeVersion, nodeCommit string) string {
	switch {
	case nodeVersion != "" && nodeVersion != version.Version:
		return "no"
	case nodeCommit == "" || nodeCommit == "unknown" || version.Commit == "unknown":
		return ""
	case nodeCommit == version.Commit:
		return "yes"
	}
	return "no"
}

func commitOf(v string) string {
	if v == "" || v == "unknown" {
		return "commit not known"
	}
	if commitText.MatchString(v) {
		return v
	}
	return Other
}

func kernel(v string) string { return match(v, kernelText) }

// fourNumbers are the built-in templates of games whose versions have four.
// Elsewhere that is rather an address.
var fourNumbers = []string{"minecraft-bedrock", "terraria", "terraria-tshock"}

// gameVersion lets through what versions look like, and never more than three
// numbers.
func gameVersion(v, templateID string) string {
	if slices.Contains(fourNumbers, templateID) {
		if found := fourText.FindStringSubmatch(v); found != nil {
			v = found[1]
		}
	}
	return match(v, gameText)
}

// Names of distributions, the longer ones first. Somebody may have called their
// system after themselves.
var systems = []string{
	"Ubuntu Core", "Ubuntu", "Debian GNU/Linux", "Debian", "Fedora Linux", "Fedora", "Arch Linux ARM", "Arch Linux", "Linux Mint", "LMDE", "Pop!_OS", "Manjaro Linux", "EndeavourOS",
	"CachyOS", "Garuda Linux", "Bazzite", "Nobara Linux", "openSUSE Tumbleweed", "openSUSE Leap", "SUSE Linux Enterprise Server", "Red Hat Enterprise Linux", "Rocky Linux",
	"AlmaLinux", "CentOS Stream", "CentOS Linux", "Oracle Linux Server", "Amazon Linux", "Raspbian GNU/Linux", "Armbian", "Kali GNU/Linux", "Zorin OS", "elementary OS", "MX",
	"Gentoo Linux", "Gentoo", "NixOS", "Void Linux", "Alpine Linux", "Deepin", "KDE neon", "TUXEDO OS", "Unraid OS", "Linux",
	"Windows Server", "Windows 11", "Windows 10", "Windows", "macOS",
}

func systemName(v string) string {
	if v == "" {
		return unknown
	}
	for _, name := range systems {
		rest, ok := strings.CutPrefix(v, name)
		if !ok || rest != "" && rest[0] != ' ' {
			continue
		}
		if found := systemText.FindStringSubmatch(rest); found != nil {
			name += " " + found[1]
		}
		return name
	}
	return Other + " system"
}
