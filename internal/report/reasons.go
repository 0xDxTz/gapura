package report

import (
	"regexp"
	"slices"

	"github.com/0xDxTz/gapura/internal/api"
)

// Errors of systems, games and scripts are sentences that may hold anything: a
// path with somebody's name, an address, a password. So none of them gets into
// a report. What it says instead is one of these words.

// None and Other are the reasons for no error, and for one that nothing here
// recognises.
const (
	None  = "none"
	Other = "other"
)

type sign struct {
	code string
	text *regexp.Regexp
}

func signs(list ...[2]string) []sign {
	out := make([]sign, len(list))
	for i, s := range list {
		out[i] = sign{s[0], regexp.MustCompile("(?i)" + s[1])}
	}
	return out
}

func (s sign) in(text string) bool { return s.text.MatchString(text) }

// consoleSigns are what games say when they end, the most telling first. They
// are the causes in web/src/lib/console/causes.ts, where the page of a server
// explains them.
var consoleSigns = signs(
	[2]string{"disk-full", `No space left on device|Disk quota exceeded|not enough space on the disk`},
	[2]string{"eula-not-accepted", `agree to the EULA`},
	[2]string{"wrong-java", `UnsupportedClassVersionError|compiled by a more recent version of the Java|requires (running the server with )?Java \d+`},
	[2]string{"port-used-by-other-server", `port \d+ is used by another game server`}, // the node says this on the console
	[2]string{"port-in-use", `FAILED TO BIND TO PORT|Address already in use|address in use|IsPortInUse|Only one usage of each socket address|\bport \d+ is (already )?(in use|taken|used)`},
	[2]string{"out-of-memory", `OutOfMemoryError|(Invalid|Too small) (maximum |initial )?heap|Could not reserve enough space|insufficient memory for the Java|Cannot allocate memory|\bout of memory\b|ran out of memory`},
	[2]string{"wrong-processor", `Exec format error|cannot execute binary file`},
	[2]string{"system-too-old", `version .{1,4}GLIBC(XX)?_[0-9.]+. not found`},
	[2]string{"library-missing", `error while loading shared libraries`},
)

// errorSigns are for errors of Gapura itself and of install scripts, after
// those above.
var errorSigns = signs(
	[2]string{"cancelled", `installation was cancelled`},
	[2]string{"interrupted", `interrupted by a shutdown|panel stopped before the install`},
	[2]string{"node-offline", `^Node ".*" is not connected|No node is connected`},
	[2]string{"disk-limit", `the disk limit is reached`},
	[2]string{"port-in-use", `port \d+ did not become free`},
	[2]string{"wrong-system", `has no server for \w+ here|only run on Linux nodes`},
	[2]string{"wrong-processor", `only exists for x86-64|has no build for`},
	[2]string{"steamcmd-needs-32-bit", `no 32-bit libraries`},
	[2]string{"wine-missing", `needs Wine`},
	[2]string{"download-damaged", `checksum does not match|download is larger than expected|archive is (empty|larger than expected)`},
	[2]string{"name-not-resolved", `no such host|Could not resolve host|Temporary failure in name resolution|server misbehaving`},
	[2]string{"certificate-refused", `x509:|certificate verify failed|SSL certificate problem`},
	[2]string{"network-down", `network is unreachable|no route to host`},
	[2]string{"connection-refused", `connection refused|actively refused`},
	[2]string{"timeout", `timed? ?out|deadline exceeded`},
	[2]string{"rate-limited", `(answered|error:|HTTP/[\d.]+) 429|rate limit`},
	[2]string{"download-not-found", `(answered|error:|HTTP/[\d.]+) 404`},
	[2]string{"download-refused", `(answered|error:|HTTP/[\d.]+) (4|5)\d\d`},
	[2]string{"read-only", `read-only file system`},
	[2]string{"permission-denied", `permission denied|access is denied|operation not permitted`},
	[2]string{"java-not-installed", `Java .{0,20} could not be installed|is not a Java version`},
	[2]string{"steamcmd-not-installed", `SteamCMD could not be installed`},
	[2]string{"tools-not-installed", `tools for install scripts could not be installed`},
	[2]string{"config-file-not-updated", `config file could not be updated`},
	[2]string{"supervisor-killed", `process that supervises it was killed`},
	[2]string{"systemd-refused", `^systemd-run:|systemctl:`},
	[2]string{"program-not-started", `^could not start `},
	[2]string{"panel-error", `went wrong on the panel`},
	[2]string{"node-error", `^The settings are saved, but the node|^The node answered|^Node .*: `},
	[2]string{"script-failed", `The install script failed|Installation failed`},
)

// serviceSigns are for the log of a panel or node that does not start.
var serviceSigns = signs(
	[2]string{"already-running", `another gapura process already uses`},
	[2]string{"database-newer", `database was written by a newer version`},
	[2]string{"database-damaged", `file is not a database|database disk image is malformed`},
	[2]string{"database-locked", `database is locked`},
	[2]string{"migration-failed", `migration migrations/`},
	[2]string{"disk-full", `no space left on device|database or disk is full|not enough space on the disk`},
	[2]string{"port-in-use", `address already in use|Only one usage of each socket address`},
	[2]string{"port-not-allowed", `bind: permission denied|listen .*forbidden by its access`},
	[2]string{"address-not-here", `cannot assign requested address|requested address is not valid in its context`},
	[2]string{"wrong-owner", `belongs to user id`},
	[2]string{"token-refused", `does not know this token|token is no longer valid`},
	[2]string{"wrong-settings", `gapura: (--|GAPURA_|see gapura )|needs Linux; use|unknown driver|is not a network like|expected something like GAPURA_`},
	[2]string{"path-not-usable", `cannot be used with systemd|too long for this system`},
	[2]string{"runs-as-root", `does not run as root`},
	[2]string{"old-systemd", `systemd \d+ is too old`},
	[2]string{"read-only", `read-only file system`},
	[2]string{"permission-denied", `permission denied|access is denied`},
)

// warningSigns recognise the warnings of internal/node/driver, also of nodes
// that are older or newer than this program.
var warningSigns = signs(
	[2]string{"bubblewrap-missing", `bubblewrap is not installed`},
	[2]string{"bubblewrap-blocked-by-apparmor", `AppArmor restricts user namespaces`},
	[2]string{"bubblewrap-does-not-work", `bubblewrap does not work here`},
	[2]string{"no-isolation-on-this-system", `can only do that on Linux`},
	[2]string{"runs-as-administrator", `runs as administrator`},
	[2]string{"systemd-too-old", `systemd \d+ is too old`},
	[2]string{"weaker-because-systemd-is-old", `isolated less than they could be`},
	[2]string{"no-systemd", `without systemd`},
	[2]string{"limits-not-enforced", `limits are not enforced|cannot limit the memory`},
	[2]string{"stops-at-logout", `logs out and do not start at boot|sign out of Windows`},
	[2]string{"another-version", `^This node runs version`},
	[2]string{"unknown-servers", `^The panel does not know these servers`},
)

func find(text string, lists ...[]sign) string {
	for _, list := range lists {
		for _, s := range list {
			if s.in(text) {
				return s.code
			}
		}
	}
	return Other
}

// Reason says in one word what an error of an installation or a start is about.
func Reason(text string) string {
	if text == "" {
		return None
	}
	return find(text, consoleSigns, errorSigns)
}

var chat = regexp.MustCompile(`<[^<>]{1,32}> `)

// Cause looks for the reason why a game ended in the last lines of its run. ""
// means that they do not tell.
func Cause(lines []api.ConsoleLine) string {
	for _, s := range consoleSigns {
		for _, l := range lines {
			// What people type is no sign, and neither is what players say.
			if l.Stream != "in" && s.in(l.Text) && !chat.MatchString(l.Text) {
				return s.code
			}
		}
	}
	return ""
}

// ServiceReason is the same for what the service wrote before it ended.
func ServiceReason(text string) string {
	if text == "" {
		return None
	}
	return find(text, serviceSigns)
}

// Warnings turns the warnings of a node into words, each of them once.
func Warnings(list []string) []string {
	var out []string
	for _, text := range list {
		if code := find(text, warningSigns); !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	return out
}

// known tells whether a word is a reason of this package. The ones of a remote
// node are checked with it.
func known(code string) bool {
	if code == Other || code == None {
		return true
	}
	return slices.ContainsFunc(slices.Concat(consoleSigns, errorSigns), func(s sign) bool { return s.code == code })
}
