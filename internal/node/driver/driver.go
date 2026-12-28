// Package driver starts shims so that they outlive the node, and decides how
// games are confined. What a machine offers differs a lot, so it is probed
// once and reported honestly instead of assumed.
package driver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/0xDxTz/game-panel/internal/brand"
	"github.com/0xDxTz/game-panel/internal/node/shim"
)

const (
	System  = "systemd-system"
	User    = "systemd-user"
	Process = "process"

	Strong  = "strong"
	Sandbox = "sandbox"
	None    = "none"
)

// What a confined game sees. The home path is the one Pterodactyl uses, so
// imported eggs with hard-coded paths keep working.
const (
	sandboxHome     = "/home/container"
	sandboxRuntimes = "/home/runtimes"
	sandboxInstall  = "/mnt/server" // the same directory under the name egg installers expect
)

// Unit describes one shim to launch.
type Unit struct {
	ID          string // server id
	Title       string
	RunDir      string // private to node and shim
	Volume      string // the server directory
	MemoryMB    int
	CPUPercent  int
	StopTimeout time.Duration
	Wine        bool // needs /opt, where vendors put it
}

type Driver struct {
	Name      string
	Isolation string
	Warnings  []string
	// BaseUID is the first uid handed to servers, 0 when they all run as the
	// node's own user.
	BaseUID int
	// ScopeSockets asks the shim to cut games off abstract unix sockets.
	ScopeSockets bool

	exe      string // our own binary, re-executed as shim
	runtimes string
	dataDir  string
	bwrap    string   // path, "" when it does not work here
	bwrapOpt []string // options only newer versions know
}

// Options for Detect. Force picks a driver by name instead of the best one.
type Options struct {
	DataDir  string // everything below is hidden from games
	Runtimes string
	Force    string
}

// The range above systemd's container uids and below its foreign-image range
// is unassigned on every distribution.
const baseUID = 1_900_000_000

func Detect(ctx context.Context, o Options) (*Driver, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	d := &Driver{exe: exe, runtimes: o.Runtimes, dataDir: o.DataDir, Isolation: None}
	root := os.Geteuid() == 0
	if root {
		d.BaseUID = baseUID
	}

	switch o.Force {
	case System, User, Process:
		d.Name = o.Force
	case "":
		d.Name = Process
		if root && exists("/run/systemd/system") {
			d.Name = System
		} else if !root && userManagerWorks(ctx) {
			d.Name = User
		}
	default:
		return nil, fmt.Errorf("unknown driver %q (use %s, %s or %s)", o.Force, System, User, Process)
	}

	if d.Name == System {
		if !root {
			return nil, errors.New("the systemd-system driver needs root")
		}
		for _, p := range []string{exe, o.DataDir} {
			if !plainPath.MatchString(p) {
				return nil, fmt.Errorf("%q cannot be used with systemd: the path may only contain letters, digits and ._+@/-", p)
			}
		}
		d.Isolation = Strong
		d.ScopeSockets = true // does nothing before Linux 6.12
		return d, nil
	}

	why := d.probeBwrap(ctx)
	if d.bwrap != "" {
		d.Isolation = Sandbox
	} else {
		d.Warnings = append(d.Warnings, "Games are not isolated: "+why+
			" Anyone who can edit a server's files can read everything the user "+username()+" can.")
	}
	if d.Name == User {
		d.Warnings = append(d.Warnings, userManagerWarnings()...)
	} else {
		d.Warnings = append(d.Warnings, "This node runs games without systemd, so memory and CPU limits are not enforced, "+
			"and servers stop together with the node when it runs in a container or service of its own.")
	}
	return d, nil
}

var plainPath = regexp.MustCompile(`^/[A-Za-z0-9._+@/-]*$`)

// Bubblewrap tells whether Wrap uses it.
func (d *Driver) Bubblewrap() bool { return d.bwrap != "" }

// OwnCgroup tells whether each shim gets a cgroup to itself.
func (d *Driver) OwnCgroup() bool { return d.Name != Process }

// Dir is the working directory to start Wrap's result in.
func (d *Driver) Dir(u Unit) string {
	if d.bwrap != "" { // changes to it on its own, inside
		return "/"
	}
	home, _ := d.Paths(u)
	return home
}

// Paths returns where the game finds its directory and the runtimes.
func (d *Driver) Paths(u Unit) (home, runtimes string) {
	if d.Isolation == None {
		return u.Volume, d.runtimes
	}
	return sandboxHome, sandboxRuntimes
}

// Wrap puts argv in the per-game sandbox, where the driver uses one. With
// systemd-system the unit itself is the sandbox.
func (d *Driver) Wrap(u Unit, argv []string) []string {
	if d.bwrap == "" {
		return argv
	}
	return append(d.bwrapArgs(u), argv...)
}

// Launch starts `gapura shim <run dir>` in a unit or session of its own.
func (d *Driver) Launch(ctx context.Context, u Unit) error {
	switch d.Name {
	case System:
		return systemdRun(ctx, d.systemArgs(u))
	case User:
		return systemdRun(ctx, d.userArgs(u))
	}
	cmd := exec.Command(d.exe, "shim", u.RunDir)
	cmd.Env = append(shimEnv, "PATH="+os.Getenv("PATH"))
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // the zombie; the shim's end is reported through its socket
	return nil
}

// Kill is the last resort when a shim does not answer: it ends the shim and
// everything below it.
func (d *Driver) Kill(ctx context.Context, id, runDir string) error {
	if d.Name == Process {
		if pid := shim.PID(runDir); pid > 1 {
			for _, p := range append([]int{pid}, shim.Descendants(pid)...) {
				syscall.Kill(p, syscall.SIGKILL)
			}
		}
		return nil
	}
	args := []string{"kill", "--signal=KILL", UnitName(id)}
	if d.Name == User {
		args = append([]string{"--user"}, args...)
	}
	return command(ctx, "systemctl", args...)
}

// The shim is small and mostly asleep; keep the Go runtime small as well.
var shimEnv = []string{"GOMAXPROCS=1", "GOGC=25"}

// UnitName is the systemd unit of a server.
func UnitName(id string) string { return brand.Slug + "-" + id + ".service" }

func systemdRun(ctx context.Context, args []string) error {
	// The unit of the previous run needs a moment to disappear.
	for try := 0; ; try++ {
		err := command(ctx, "systemd-run", args...)
		if err == nil || try == 50 || !strings.Contains(err.Error(), "already") {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func command(ctx context.Context, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = managerEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(bytes.ToValidUTF8(out, nil))); msg != "" {
			return fmt.Errorf("%s: %s", name, msg)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// managerEnv fills in the variable that finds the user manager when the node
// was started by su, cron or a plain ssh command.
func managerEnv() []string {
	env := os.Environ()
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		if dir := "/run/user/" + strconv.Itoa(os.Getuid()); exists(dir) {
			env = append(env, "XDG_RUNTIME_DIR="+dir)
		}
	}
	return env
}

func userManagerWorks(ctx context.Context) bool {
	return command(ctx, "systemctl", "--user", "show", "--property=Version") == nil
}

func userManagerWarnings() []string {
	var out []string
	name := username()
	if !exists("/var/lib/systemd/linger/" + name) {
		out = append(out, "Servers stop when "+name+" logs out and do not start at boot. "+
			"To fix it run: sudo loginctl enable-linger "+name)
	}
	uid := os.Getuid()
	b, err := os.ReadFile(fmt.Sprintf("/sys/fs/cgroup/user.slice/user-%d.slice/user@%d.service/cgroup.controllers", uid, uid))
	var missing []string
	for name, what := range map[string]string{"memory": "Memory", "cpu": "CPU"} {
		if !strings.Contains(" "+strings.TrimSpace(string(b))+" ", " "+name+" ") {
			missing = append(missing, what)
		}
	}
	if err != nil {
		missing = []string{"Memory and CPU"}
	}
	for _, m := range missing {
		out = append(out, m+" limits are not enforced because systemd does not delegate them to users here. "+
			"To fix it run: sudo mkdir -p /etc/systemd/system/user@.service.d && "+
			"printf '[Service]\\nDelegate=cpu memory pids\\n' | sudo tee /etc/systemd/system/user@.service.d/delegate.conf && sudo systemctl daemon-reload, then log in again.")
	}
	return out
}

func username() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return strconv.Itoa(os.Getuid())
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// limits are the resource properties both systemd drivers share.
func limits(u Unit) []string {
	props := []string{
		"TasksMax=2048",
		"OOMPolicy=continue", // the shim must live to tell what happened
		// Only the shim gets SIGTERM, it then stops the game properly. This is
		// what happens at shutdown and logout.
		"KillMode=mixed",
		fmt.Sprintf("TimeoutStopSec=%d", int(u.StopTimeout.Seconds())+15),
	}
	if u.MemoryMB > 0 {
		// Templates give the JVM a heap of MEMORY_MB, and it needs room next to
		// its heap; without this margin such servers die at peak load.
		margin := max(u.MemoryMB/10, 64)
		props = append(props, fmt.Sprintf("MemoryMax=%dM", u.MemoryMB+margin), "MemorySwapMax=0")
	}
	if u.CPUPercent > 0 {
		props = append(props, fmt.Sprintf("CPUQuota=%d%%", u.CPUPercent))
	}
	return props
}

func (d *Driver) userArgs(u Unit) []string {
	return d.unitArgs(u, []string{"--user"}, limits(u))
}

func (d *Driver) unitArgs(u Unit, args, props []string) []string {
	args = append(args, "--quiet", "--collect", "--no-ask-password",
		"--unit="+UnitName(u.ID), "--slice="+brand.Slug+".slice",
		"--description="+brand.Name+" server "+strings.ToValidUTF8(u.Title, ""),
		"--service-type=exec")
	for _, e := range shimEnv {
		args = append(args, "--setenv="+e)
	}
	for _, p := range props {
		args = append(args, "--property="+p)
	}
	return append(args, "--", d.exe, "shim", u.RunDir)
}

// systemArgs is the strong sandbox. The shim runs as root without most of
// root's powers and starts the game under the server's own uid; the game
// shares its view of the system: the programs in /usr, the few files in
// etcFiles and nothing else of the host's file system.
//
// Recommended by systemd.exec(5) but not possible with games:
//   - MemoryDenyWriteExecute=: Java and .NET compile while they run;
//   - SystemCallArchitectures=native: SteamCMD and many Source servers are
//     32-bit. The filter below covers both kinds of calls;
//   - ProcSubset=pid: Java and .NET read /proc/meminfo and /proc/cpuinfo;
//   - PrivateUsers=: the shim could not switch to the game's uid;
//   - PrivateNetwork=: games are there to be reached.
func (d *Driver) systemArgs(u Unit) []string {
	hide := hidden()
	if !slices.ContainsFunc(hide, func(dir string) bool { return strings.HasPrefix(d.dataDir+"/", dir+"/") }) {
		hide = append(hide, d.dataDir)
	}
	visible := []string{d.exe, d.runtimes + ":" + sandboxRuntimes, "-" + filepath.Join(u.RunDir, PasswdFile) + ":/etc/passwd"}
	for _, path := range etcPaths() {
		visible = append(visible, "-"+path)
	}
	// Unlike in bubblewrap this cannot be a link, so a server sees new name
	// servers of a changed network only after its next start.
	resolvConf := resolved("/etc/resolv.conf")
	if plainPath.MatchString(resolvConf) {
		visible = append(visible, "-"+resolvConf+":/etc/resolv.conf")
		if dir := resolverDir(resolvConf); dir != "" {
			visible = append(visible, "-"+dir)
		}
	}
	if u.Wine {
		visible = append(visible, "-/opt")
	}
	props := append(limits(u),
		"OOMScoreAdjust=-900", // for the shim; it resets the game's to 0
		"NoNewPrivileges=yes",
		// For the shim alone: become the game's uid, see its processes despite
		// ProtectProc, signal them, and drop all of this for the game.
		"CapabilityBoundingSet=CAP_SETUID CAP_SETGID CAP_SETPCAP CAP_KILL CAP_SYS_PTRACE",
		"ProtectSystem=strict",
		"ProtectHome=tmpfs",
		"PrivateTmp=yes",
		"PrivateDevices=yes",
		"PrivateIPC=yes",
		"ProtectProc=invisible", // other servers' command lines may hold passwords
		"ProtectClock=yes",
		"ProtectHostname=yes",
		"ProtectControlGroups=yes",
		"ProtectKernelLogs=yes",
		"ProtectKernelModules=yes",
		"ProtectKernelTunables=yes",
		"RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK",
		"RestrictNamespaces=yes",
		"RestrictRealtime=yes",
		"RestrictSUIDSGID=yes",
		"LockPersonality=yes",
		// What the game cannot do without capabilities anyway, and what shim
		// denies in bubblewrap; the reasons are there.
		"SystemCallFilter=~@keyring @module @mount @obsolete @raw-io @reboot @swap "+
			"bpf io_uring_enter io_uring_register io_uring_setup perf_event_open userfaultfd",
		"SystemCallErrorNumber=EPERM",
		"TemporaryFileSystem="+strings.Join(hide, ":ro ")+":ro",
		"BindReadOnlyPaths="+strings.Join(visible, " "),
		// The run directory belongs to root with mode 0700: the shim can use
		// it, the game cannot.
		"BindPaths="+u.RunDir+" "+u.Volume+":"+sandboxHome+" "+u.Volume+":"+sandboxInstall,
	)
	return d.unitArgs(u, nil, props)
}

// hidden lists the directories of the host that games do not see at all. It is
// everything but the ones named here, so that /srv, /data or a backup disk
// mounted somewhere unusual is hidden without anybody thinking of it.
func hidden() []string {
	hide := []string{"/mnt"} // must exist for sandboxInstall
	entries, _ := os.ReadDir("/")
	for _, e := range entries {
		switch e.Name() {
		case "usr", "bin", "sbin", "lib", "lib32", "lib64", "libx32", // programs
			"dev", "proc", "sys", "tmp", // have properties of their own
			"home", "root", // ProtectHome
			"mnt":
			continue
		}
		if path := "/" + e.Name(); e.IsDir() && plainPath.MatchString(path) {
			hide = append(hide, path)
		}
	}
	return hide
}

// CheckID accepts only ids that are safe as path element and unit name.
func CheckID(id string) error {
	if !safeID.MatchString(id) {
		return fmt.Errorf("invalid server id %q", id)
	}
	return nil
}

var safeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// resolved returns where path really is, for binding files behind symlinks.
func resolved(path string) string {
	if p, err := filepath.EvalSymlinks(path); err == nil {
		return p
	}
	return path
}
