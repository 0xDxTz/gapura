package driver

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/0xDxTz/game-panel/internal/node/shim"
)

// etcFiles is all of /etc a game gets to see: names, time zone, certificates
// and the dynamic linker. The rest may hold secrets, such as our own settings
// in /etc/gapura or whatever an administrator forgot to protect.
var etcFiles = []string{
	"alternatives", "ca-certificates", "ca-certificates.conf", "crypto-policies", "fonts", "gai.conf",
	"group", "host.conf", "hosts", "ld.so.cache", "ld.so.conf", "ld.so.conf.d", "locale.conf", "localtime",
	"machine-id", "mime.types", "nsswitch.conf", "os-release", "pki", "protocols", "services", "ssl", "timezone",
}

// suseCertificates is where the links in /etc/ssl of SUSE lead.
const suseCertificates = "/var/lib/ca-certificates"

// PasswdFile in the run directory becomes the game's /etc/passwd. Programs
// such as Java take the home directory from there and not from $HOME.
const PasswdFile = "passwd"

// bwrapArgs builds an empty root and adds the little that games need, so a
// new secret on the host is invisible by default.
func (d *Driver) bwrapArgs(u Unit) []string {
	args := append([]string{d.bwrap}, d.bwrapOpt...)
	args = append(args, isolation...)
	args = append(args, systemMounts()...)
	args = append(args, "--ro-bind-try", filepath.Join(u.RunDir, PasswdFile), "/etc/passwd")
	if d.OwnCgroup() {
		// Lets the JVM and .NET size themselves by the server's limits
		// instead of the whole machine.
		args = append(args, "--ro-bind-try", shim.CgroupArg, "/sys/fs/cgroup")
	}
	if u.Wine { // where vendors put it
		args = append(args, "--ro-bind-try", "/opt", "/opt")
	}
	return append(args,
		"--ro-bind", d.runtimes, sandboxRuntimes,
		"--bind", u.Volume, sandboxHome,
		"--symlink", sandboxHome, sandboxInstall,
		"--remount-ro", "/",
		"--chdir", sandboxHome,
		"--",
	)
}

// isolation is what every sandbox starts with. Not in it, on purpose:
//   - --new-session: the shim already starts each game in a session of its own
//     and never hands it a terminal of ours;
//   - --unshare-net: games are there to be reached, see docs/architecture.md;
//   - --clearenv: bubblewrap gets no environment, see shim.SandboxFiles.
var isolation = append([]string{"--unshare-pid", "--unshare-ipc", "--unshare-cgroup-try", "--die-with-parent"}, shim.SandboxOptions...)

func systemMounts() []string {
	args := []string{"--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--symlink", "/tmp", "/var/tmp",
		"--ro-bind", "/usr", "/usr"}
	for _, dir := range []string{"/bin", "/sbin", "/lib", "/lib64", "/lib32", "/libx32"} {
		if target, err := os.Readlink(dir); err == nil {
			args = append(args, "--symlink", target, dir)
		} else if exists(dir) {
			args = append(args, "--ro-bind", dir, dir)
		}
	}
	for _, path := range etcPaths() {
		args = append(args, "--ro-bind", path, path)
	}
	// resolv.conf is rewritten when the network changes. Behind a symlink, bind
	// the directory it lives in so that the game sees the new one.
	real := resolved("/etc/resolv.conf")
	if dir := resolverDir(real); dir != "" {
		args = append(args, "--ro-bind-try", dir, dir, "--symlink", real, "/etc/resolv.conf")
	} else {
		args = append(args, "--ro-bind-try", real, "/etc/resolv.conf")
	}
	return args
}

// etcPaths lists what exists of etcFiles, and what they link to elsewhere.
func etcPaths() []string {
	var out []string
	for _, name := range etcFiles {
		if path := "/etc/" + name; exists(path) {
			out = append(out, path)
		}
	}
	if exists(suseCertificates) {
		out = append(out, suseCertificates)
	}
	return out
}

// resolverDir is the directory of the service that writes resolv.conf, if one
// does. Never /run itself, where the sockets of the whole system are.
func resolverDir(resolvConf string) string {
	if dir := filepath.Dir(resolvConf); strings.HasPrefix(dir, "/run/") {
		return dir
	}
	return ""
}

// probeBwrap really runs the sandbox, because having bubblewrap installed says
// little: distributions restrict user namespaces in many ways. It returns a
// sentence that explains a failure.
func (d *Driver) probeBwrap(ctx context.Context) string {
	path, err := exec.LookPath("bwrap")
	if err != nil {
		return "bubblewrap is not installed (package \"bubblewrap\")."
	}
	try := func(scoped bool, opts ...string) error {
		args := append(append([]string{}, opts...), isolation...)
		args = append(append(args, systemMounts()...), "--remount-ro", "/", "--", "/bin/sh", "-c", "exit 0")
		cmd := exec.CommandContext(ctx, path, args...)
		files, err := shim.SandboxFiles([]string{"PATH=/usr/bin:/bin"})
		if err != nil {
			return err
		}
		for _, f := range files {
			defer f.Close()
		}
		cmd.Env, cmd.ExtraFiles = []string{}, files
		cmd.SysProcAttr = &syscall.SysProcAttr{}
		if d.BaseUID != 0 {
			cmd.SysProcAttr.Credential = &syscall.Credential{Uid: uint32(d.BaseUID), Gid: uint32(d.BaseUID)}
		}
		run := cmd.CombinedOutput
		if scoped {
			run = func() ([]byte, error) { return shim.RunScoped(cmd.CombinedOutput) }
		}
		out, err := run()
		if err != nil {
			return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	// --disable-userns (0.8+) removes a large piece of kernel attack surface.
	for _, opts := range [][]string{{"--unshare-user", "--disable-userns"}, nil} {
		if err = try(false, opts...); err == nil {
			d.bwrap, d.bwrapOpt = path, opts
			d.ScopeSockets = try(true, opts...) == nil
			return ""
		}
	}
	hint := ""
	if b, _ := os.ReadFile("/proc/sys/kernel/apparmor_restrict_unprivileged_userns"); strings.TrimSpace(string(b)) == "1" {
		hint = " AppArmor restricts user namespaces on this machine; bubblewrap needs a profile that allows them."
	}
	return "bubblewrap does not work here (" + err.Error() + ")." + hint
}

// Passwd is the content of PasswdFile for a game running as uid.
func Passwd(uid, gid int, home string) string {
	id := strconv.Itoa(uid) + ":" + strconv.Itoa(gid)
	return "root:x:0:0:root:/root:/usr/sbin/nologin\n" +
		"nobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin\n" +
		"game:x:" + id + ":game:" + home + ":/bin/sh\n"
}
