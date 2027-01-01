package driver

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/node/shim"
)

var unit = Unit{
	ID: "abc", Title: "My server", RunDir: "/var/lib/gapura/node/run/abc", Volume: "/var/lib/gapura/node/volumes/abc",
	MemoryMB: 1000, CPUPercent: 150, StopTimeout: 30 * time.Second,
}

func property(args []string, name string) string {
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--property="+name+"="); ok {
			return v
		}
	}
	return ""
}

var systemDriver = &Driver{Name: System, Isolation: Strong, BaseUID: baseUID, exe: "/usr/local/bin/gapura",
	dataDir: "/var/lib/gapura", runtimes: "/var/lib/gapura/node/runtimes"}

// The root driver cannot run in tests; this pins what it asks systemd for.
func TestSystemArgs(t *testing.T) {
	d := systemDriver
	args := d.systemArgs(unit)
	if slices.Contains(args, "--user") {
		t.Error("asks the user manager")
	}
	i := slices.Index(args, "--")
	if i < 0 || !slices.Equal(args[i+1:], []string{"/usr/local/bin/gapura", "shim", unit.RunDir}) {
		t.Errorf("runs %q", args[i+1:])
	}
	for name, want := range map[string]string{
		"MemoryMax": "1100M", "MemorySwapMax": "0", "CPUQuota": "150%", "TasksMax": "2048",
		"KillMode": "mixed", "OOMScoreAdjust": "-900", "TimeoutStopSec": "45", "OOMPolicy": "continue",
		"NoNewPrivileges": "yes", "ProtectSystem": "strict", "PrivateIPC": "yes",
		"PrivateDevices": "yes", "ProtectProc": "invisible", "ProtectKernelTunables": "yes", "ProtectKernelModules": "yes",
		"ProtectKernelLogs": "yes", "ProtectControlGroups": "yes", "RestrictSUIDSGID": "yes", "RestrictNamespaces": "yes",
		"LockPersonality": "yes", "SystemCallErrorNumber": "EPERM",
		"BindPaths": unit.RunDir + " " + unit.Volume + ":/home/container " + unit.Volume + ":/mnt/server",
	} {
		if got := property(args, name); got != want {
			t.Errorf("%s=%s, want %s", name, got, want)
		}
	}
	for c := range strings.FieldsSeq(property(args, "CapabilityBoundingSet")) {
		if !slices.Contains([]string{"CAP_SETUID", "CAP_SETGID", "CAP_SETPCAP", "CAP_KILL", "CAP_SYS_PTRACE"}, c) {
			t.Error("unexpected capability", c)
		}
	}
	if argv := []string{"/bin/sh"}; !slices.Equal(d.Wrap(unit, argv), argv) || d.Dir(unit) != "/home/container" {
		t.Error("the unit is the sandbox, nothing else is needed")
	}
}

// docs/architecture.md: games see their own directory and the runtimes, and not
// the settings, data, sockets or other files of the host.
func TestSystemShowsOnlyWhatIsListed(t *testing.T) {
	args := systemDriver.systemArgs(unit)
	hide := strings.Fields(property(args, "TemporaryFileSystem"))
	// ProtectHome=tmpfs is writable until systemd 256 and PrivateTmp= is on the host's disk.
	if property(args, "ProtectHome") != "" || property(args, "PrivateTmp") != "" {
		t.Error("two settings for one directory")
	}
	for _, dir := range []string{"/tmp", "/var/tmp", "/dev/shm"} {
		if !slices.ContainsFunc(hide, func(s string) bool { return strings.HasPrefix(s, dir+":mode=1777,") }) {
			t.Errorf("%s is not private: %q", dir, hide)
		}
	}
	for _, dir := range []string{"/home", "/root", "/etc", "/var", "/run", "/mnt", "/srv", "/opt", "/boot"} {
		if exists(dir) && !slices.Contains(hide, dir+":ro") {
			t.Errorf("%s is visible: %q", dir, hide)
		}
	}
	entries, _ := os.ReadDir("/")
	for _, e := range entries { // whatever else this machine has
		known := []string{"usr", "bin", "sbin", "lib", "lib32", "lib64", "libx32", "dev", "proc", "sys", "tmp", "home", "root"}
		if e.IsDir() && plainPath.MatchString("/"+e.Name()) && !slices.Contains(known, e.Name()) && !slices.Contains(hide, "/"+e.Name()+":ro") {
			t.Errorf("/%s is visible: %q", e.Name(), hide)
		}
	}
	allowed := map[string]bool{"/usr/local/bin/gapura": true, "/home/runtimes": true, "/etc/passwd": true, "/etc/resolv.conf": true, suseCertificates: true}
	for _, name := range etcFiles {
		allowed["/etc/"+name] = true
	}
	for p := range strings.FieldsSeq(property(args, "BindReadOnlyPaths")) {
		_, dst, ok := strings.Cut(p, ":")
		if !ok {
			dst = strings.TrimPrefix(p, "-")
		}
		if !allowed[dst] && dst != resolverDir(resolved("/etc/resolv.conf")) {
			t.Errorf("shows %s", p)
		}
	}
	wine := unit
	wine.Wine = true
	if !strings.Contains(property(systemDriver.systemArgs(wine), "BindReadOnlyPaths"), "-/opt") {
		t.Error("Wine is out of reach")
	}

	odd := *systemDriver
	odd.dataDir = "/usr/local/gapura" // in a directory that stays visible
	if got := property(odd.systemArgs(unit), "TemporaryFileSystem"); !strings.Contains(got, " /usr/local/gapura:ro ") {
		t.Errorf("the data directory is visible: %s", got)
	}
}

// The same promise for bubblewrap: every path of the host it is given.
func TestBubblewrapShowsOnlyWhatIsListed(t *testing.T) {
	d := &Driver{Name: User, Isolation: Sandbox, bwrap: "/usr/bin/bwrap", runtimes: "/data/node/runtimes", dataDir: "/data"}
	allowed := map[string]bool{
		"/usr": true, "/bin": true, "/sbin": true, "/lib": true, "/lib64": true, "/lib32": true, "/libx32": true,
		d.runtimes: true, unit.Volume: true, unit.RunDir + "/passwd": true, shim.CgroupArg: true, suseCertificates: true,
		resolved("/etc/resolv.conf"): true, resolverDir(resolved("/etc/resolv.conf")): true,
	}
	for _, name := range etcFiles {
		allowed["/etc/"+name] = true
	}
	args := d.Wrap(unit, []string{"/bin/sh"})
	for i, a := range args {
		if strings.Contains(a, "bind") && !allowed[args[i+1]] {
			t.Errorf("%s %s", a, args[i+1])
		}
	}
	for _, want := range []string{"--unshare-pid", "--unshare-ipc", "--die-with-parent", "--seccomp", "--args", "--remount-ro"} {
		if !slices.Contains(args, want) {
			t.Error("missing", want)
		}
	}
}

func TestResolverDirIsNeverAllOfRun(t *testing.T) {
	for path, want := range map[string]string{
		"/run/systemd/resolve/stub-resolv.conf": "/run/systemd/resolve",
		"/run/resolv.conf":                      "",
		"/etc/resolv.conf":                      "",
		"/mnt/wsl/resolv.conf":                  "",
	} {
		if got := resolverDir(path); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
}

func TestUnlimitedServersGetNoLimits(t *testing.T) {
	u := unit
	u.MemoryMB, u.CPUPercent = 0, 0
	for _, p := range limits(u) {
		if strings.HasPrefix(p, "Memory") || strings.HasPrefix(p, "CPU") {
			t.Error(p)
		}
	}
}

// systemd rejects unknown properties and bad values before it starts anything,
// so even a unit that a user may not start checks the spelling.
func TestSystemdAcceptsTheProperties(t *testing.T) {
	if _, err := managerVersion(t.Context(), true); err != nil {
		t.Skip("no systemd user manager")
	}
	d := &Driver{Name: System, exe: "/bin/true", dataDir: t.TempDir(), runtimes: "/tmp"}
	u := unit
	u.ID = "argcheck"
	args := append([]string{"--user"}, d.systemArgs(u)...)
	defer exec.Command("systemctl", "--user", "reset-failed", UnitName(u.ID)).Run()
	out, _ := exec.Command("systemd-run", args...).CombinedOutput()
	for _, bad := range []string{"Unknown assignment", "Failed to parse", "Cannot set property", "Invalid", "not supported"} {
		if strings.Contains(string(out), bad) {
			t.Errorf("systemd-run says: %s", out)
		}
	}
	t.Logf("systemd-run says: %s", out)
}

// systemd-run refuses a unit with a property that its systemd does not know,
// so a server would not start at all.
func TestOldSystemd(t *testing.T) {
	for version, missing := range map[int][]string{
		0: nil, 260: nil, 255: nil, 252: nil, // Debian 12
		247: {"PrivateIPC"}, // Debian 11
		245: {"PrivateIPC", "ProtectProc"},
		240: {"PrivateIPC", "ProtectProc", "ProtectClock", "ProtectKernelLogs", "ProtectHostname", "RestrictSUIDSGID", "OOMPolicy"},
	} {
		d := *systemDriver
		d.systemd = version
		args := d.systemArgs(unit)
		for name := range newProperties {
			if got := property(args, name) == ""; got != slices.Contains(missing, name) {
				t.Errorf("systemd %d: %s left out: %v", version, name, got)
			}
		}
		if warned := len(d.weaker()) > 0; warned != (missing != nil) {
			t.Errorf("systemd %d: warnings %q", version, d.weaker())
		}
	}
	for s, want := range map[string]int{
		"Version=255.4-1ubuntu8.19\n": 255, "Version=252.39-1~deb12u1\n": 252, "Version=v256-rc1\n": 256, "Version=260\n": 260, "": 0,
	} {
		if got := parseVersion(s); got != want {
			t.Errorf("%q is %d, want %d", s, got, want)
		}
	}
}

func TestCheckID(t *testing.T) {
	for id, ok := range map[string]bool{"k3v9x2": true, "6a1f-4c": true, "": false, "..": false, "a/b": false, "-a": false, "a.b": false, "a b": false} {
		if (CheckID(id) == nil) != ok {
			t.Errorf("CheckID(%q) should be %v", id, ok)
		}
	}
}

func TestReportKnowsTheWarningsOfLinux(t *testing.T) {
	if got := known(t, (&Driver{Name: System, systemd: 241}).weaker()...); len(got) != 1 {
		t.Error(got)
	}
	known(t, userManagerWarnings()...)
	t.Setenv("PATH", t.TempDir()) // no systemctl, no bwrap
	d, err := Detect(t.Context(), Options{DataDir: t.TempDir(), Runtimes: t.TempDir(), Force: Process})
	if err != nil {
		t.Fatal(err)
	}
	if got := known(t, d.Warnings...); !slices.Equal(got, []string{"bubblewrap-missing", "no-systemd"}) {
		t.Error(got)
	}
	fake := t.TempDir()
	if err := os.WriteFile(fake+"/bwrap", []byte("#!/bin/sh\necho 'bwrap: setting up uid map: Permission denied' >&2; exit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fake)
	if d, err = Detect(t.Context(), Options{DataDir: t.TempDir(), Runtimes: t.TempDir(), Force: Process}); err != nil {
		t.Fatal(err)
	}
	if got := known(t, d.Warnings...); len(got) != 2 || !strings.HasPrefix(got[0], "bubblewrap-") || got[0] == "bubblewrap-missing" {
		t.Error(got)
	}
}
