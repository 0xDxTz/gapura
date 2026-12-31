// Package driver starts shims so that they outlive the node, and decides how
// games are confined. What a machine offers differs a lot, so it is probed
// once and reported honestly instead of assumed.
package driver

import (
	"fmt"
	"os"
	"os/user"
	"regexp"
	"strconv"
	"time"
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

	// What Linux has to offer.
	dataDir  string
	bwrap    string   // path, "" when it does not work here
	bwrapOpt []string // options only newer versions know
	systemd  int      // version of the manager, 0 when unknown
}

// Options for Detect. Force picks a driver by name instead of the best one.
type Options struct {
	DataDir  string // everything below is hidden from games
	Runtimes string
	Force    string
}

// PasswdFile in the run directory becomes the game's /etc/passwd. Programs
// such as Java take the home directory from there and not from $HOME.
const PasswdFile = "passwd"

// Passwd is the content of PasswdFile for a game running as uid.
func Passwd(uid, gid int, home string) string {
	id := strconv.Itoa(uid) + ":" + strconv.Itoa(gid)
	return "root:x:0:0:root:/root:/usr/sbin/nologin\n" +
		"nobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin\n" +
		"game:x:" + id + ":game:" + home + ":/bin/sh\n"
}

// The shim is small and mostly asleep; keep the Go runtime small as well.
var shimEnv = []string{"GOMAXPROCS=1", "GOGC=25"}

func username() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return strconv.Itoa(os.Getuid())
}

// CheckID accepts only ids that are safe as path element and unit name.
func CheckID(id string) error {
	if !safeID.MatchString(id) {
		return fmt.Errorf("invalid server id %q", id)
	}
	return nil
}

var safeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
