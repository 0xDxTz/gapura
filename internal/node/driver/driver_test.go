package driver

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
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

// The root driver cannot run in tests; this pins what it asks systemd for.
func TestSystemArgs(t *testing.T) {
	d := &Driver{Name: System, Isolation: Strong, BaseUID: baseUID, exe: "/usr/local/bin/gapura",
		dataDir: "/var/lib/gapura", runtimes: "/var/lib/gapura/node/runtimes"}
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
		"NoNewPrivileges": "yes", "ProtectSystem": "strict", "ProtectHome": "tmpfs", "PrivateTmp": "yes",
		"PrivateDevices": "yes", "ProtectProc": "invisible", "ProtectKernelTunables": "yes", "ProtectKernelModules": "yes",
		"ProtectKernelLogs": "yes", "ProtectControlGroups": "yes", "RestrictSUIDSGID": "yes", "RestrictNamespaces": "yes",
		"TemporaryFileSystem": "/var/lib/gapura:ro /mnt:ro",
		"BindReadOnlyPaths":   "/usr/local/bin/gapura /var/lib/gapura/node/runtimes:/home/runtimes",
		"BindPaths":           unit.RunDir + " " + unit.Volume + ":/home/container " + unit.Volume + ":/mnt/server",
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
	if argv := []string{"/bin/sh"}; !slices.Equal(d.Wrap(unit, argv, false), argv) || d.Dir(unit) != "/home/container" {
		t.Error("the unit is the sandbox, nothing else is needed")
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
	if !userManagerWorks(t.Context()) {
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

func TestCheckID(t *testing.T) {
	for id, ok := range map[string]bool{"k3v9x2": true, "6a1f-4c": true, "": false, "..": false, "a/b": false, "-a": false, "a.b": false, "a b": false} {
		if (CheckID(id) == nil) != ok {
			t.Errorf("CheckID(%q) should be %v", id, ok)
		}
	}
}
