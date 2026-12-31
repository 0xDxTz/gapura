package node

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/0xDxTz/gapura/internal/node/driver"
	"github.com/0xDxTz/gapura/internal/node/runtimes"
	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/template"
)

const (
	// Installers (Forge, SteamCMD) may need more than a small game server.
	installMemoryMB = 2048
	// One argument of a process may be 128 kB at most.
	maxScriptBytes = 120 << 10
)

// variables are the values for {{KEY}} and the game's environment.
func variables(s nodeapi.ServerSpec) map[string]string {
	vars := map[string]string{}
	for _, v := range s.Template.Variables {
		vars[v.Key] = v.Default
	}
	maps.Copy(vars, s.Variables)
	maps.Copy(vars, map[string]string{
		"SERVER_ID": s.ID, "SERVER_NAME": s.Name, "BIND_IP": "0.0.0.0",
		"MEMORY_MB":   strconv.Itoa(s.Limits.MemoryMB),
		"CPU_PERCENT": strconv.Itoa(s.Limits.CPUPercent),
		"DISK_MB":     strconv.Itoa(s.Limits.DiskMB),
	})
	for i, p := range s.Ports {
		port := strconv.Itoa(p.Port)
		if i == 0 {
			vars["PORT"] = port
		}
		vars["PORT_"+strings.ToUpper(strings.ReplaceAll(p.Name, "-", "_"))] = port
	}
	return vars
}

// prepare does everything that must be right before the shim starts: runtimes,
// disk space, config files. Its errors are shown on the console.
func (s *server) prepare(ctx context.Context, op operation) (driver.Unit, shim.Config, error) {
	s.mu.Lock()
	spec, uid := s.spec, s.saved.UID
	s.mu.Unlock()
	t := spec.Template
	fail := func(err error) (driver.Unit, shim.Config, error) { return driver.Unit{}, shim.Config{}, err }
	install := op.Kind == shim.KindInstall
	if !t.RunsOn(platform.Name) {
		return fail(errors.New(t.WhyNot(platform.Name)))
	}

	stop := time.Duration(t.Stop.TimeoutSeconds) * time.Second
	if stop <= 0 {
		stop = 30 * time.Second
	}
	unit := driver.Unit{
		ID: s.id, Title: spec.Name, RunDir: s.runDir(), Volume: s.volumeDir(),
		MemoryMB: spec.Limits.MemoryMB, CPUPercent: spec.Limits.CPUPercent, StopTimeout: stop, Wine: t.Runtime.Wine,
	}
	vars := variables(spec)

	if install {
		s.say("Installing " + t.Name + ".")
		if op.Wipe {
			s.say("Deleting the old files.")
			if err := emptyDir(ctx, s.volumeDir()); err != nil {
				return fail(fmt.Errorf("could not delete the old files: %w", err))
			}
		}
		if err := s.forgetMissing(t.Files); err != nil {
			return fail(err)
		}
		if unit.MemoryMB > 0 {
			unit.MemoryMB = max(unit.MemoryMB, installMemoryMB)
		}
	} else {
		s.say("Starting " + t.Name + ".")
		if err := s.checkDisk(ctx, spec.Limits.DiskMB); err != nil {
			return fail(err)
		}
	}
	home, tools := s.n.drv.Paths(unit)
	if s.n.drv.Isolation == driver.None {
		tools = s.n.runtimes.Dir()
	}
	env, err := s.runtimeEnv(ctx, t.Runtime, vars, tools)
	if err != nil {
		return fail(err)
	}
	basics, err := s.basicEnv(ctx, home)
	if err != nil {
		return fail(err)
	}
	if !install {
		if err := s.applyFiles(t.Files, vars, uid); err != nil {
			return fail(fmt.Errorf("a config file could not be updated: %w", err))
		}
	}
	owner, group := uid, uid
	if uid == 0 {
		owner, group = os.Getuid(), os.Getgid()
	}
	if platform.Name == platform.Linux { // only a sandbox shows it to the game
		passwd := filepath.Join(s.runDir(), driver.PasswdFile)
		err = writeFile(passwd, []byte(driver.Passwd(owner, group, home)))
		if err == nil { // the game reads it, under its own uid; the directory stays closed
			err = os.Chmod(passwd, 0o644)
		}
		if err != nil {
			return fail(err)
		}
	}

	// Later entries win: a template may override what users set, and neither
	// can break the basics.
	all := maps.Clone(vars)
	for k, v := range t.Env {
		all[k] = template.Expand(v, vars)
	}
	maps.Copy(all, basics)
	maps.Copy(all, env)
	all["PATH"] = basics["PATH"]
	if first := env["PATH"]; first != "" {
		all["PATH"] = first + string(os.PathListSeparator) + basics["PATH"]
	}

	conf := shim.Config{
		Kind: op.Kind, Run: op.Run, TTY: t.TTY, UID: uid, GID: uid, Dir: s.n.drv.Dir(unit),
		OwnCgroup: s.n.drv.OwnCgroup(), ScopeSockets: s.n.drv.ScopeSockets, Bubblewrap: s.n.drv.Bubblewrap(),
		Stop: t.Stop, Ready: t.Ready.Regex, MemoryMB: unit.MemoryMB, CPUPercent: unit.CPUPercent,
	}
	for _, k := range slices.Sorted(maps.Keys(all)) {
		if strings.ContainsRune(k+all[k], 0) {
			return fail(fmt.Errorf("the variable %s contains a zero byte", k))
		}
		conf.Env = append(conf.Env, k+"="+all[k])
	}
	script := template.Expand(cmpOr(spec.Start, t.Start), vars)
	if install {
		conf.TTY, conf.Ready = false, ""
		script = t.Install.Script
	}
	if len(script) > maxScriptBytes {
		return fail(errors.New("the script of the template is too long"))
	}
	argv, err := s.shell(script, install)
	if err != nil {
		return fail(err)
	}
	conf.Argv = s.n.drv.Wrap(unit, argv)
	if !install { // last, so that nothing slow follows
		if err := s.awaitPorts(ctx, spec); err != nil {
			return fail(err)
		}
	}
	return unit, conf, nil
}

func cmpOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// runtimeEnv provides the toolchains of a template and tells the game about
// them. PATH holds only what comes before the usual directories.
func (s *server) runtimeEnv(ctx context.Context, r template.Runtime, vars map[string]string, tools string) (map[string]string, error) {
	env := map[string]string{}
	if r.Java != "" {
		name, err := s.n.runtimes.Java(ctx, template.Expand(r.Java, vars), s.say)
		if err != nil {
			return nil, err
		}
		env["JAVA_HOME"] = filepath.Join(tools, name)
		env["PATH"] = filepath.Join(tools, name, "bin")
		maps.Copy(env, javaEnv)
	}
	if r.SteamCMD {
		if err := s.n.runtimes.SteamCMD(ctx, s.say); err != nil {
			return nil, err
		}
		env["STEAMCMD"] = filepath.Join(tools, runtimes.SteamCMDPath)
	}
	if r.Wine {
		if err := runtimes.Wine(); err != nil {
			return nil, err
		}
	}
	return env, nil
}

func (s *server) applyFiles(files []template.ConfigFile, vars map[string]string, uid int) error {
	if len(files) == 0 {
		return nil
	}
	root, err := os.OpenRoot(s.volumeDir())
	if err != nil {
		return err
	}
	defer root.Close()
	s.mu.Lock()
	last := s.saved.Written
	s.mu.Unlock()
	now := map[string]map[string]string{}
	for _, f := range files {
		written, err := template.ApplyFile(root, f, vars, lastWritten(last, f))
		if err != nil {
			return err
		}
		if len(written) > 0 {
			now[f.Path] = written
		}
		if uid == 0 {
			continue
		}
		// We are root and may just have created the file and its directories.
		for p := path.Clean(strings.TrimPrefix(f.Path, "/")); p != "." && p != "/"; p = path.Dir(p) {
			if err := root.Lchown(p, uid, uid); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	if last == nil || !maps.EqualFunc(last, now, maps.Equal) {
		s.remember(now)
	}
	return nil
}

// lastWritten is what template.ApplyFile returned for this file at the last start.
func lastWritten(all map[string]map[string]string, f template.ConfigFile) map[string]string {
	if all == nil {
		return nil
	}
	if last := all[f.Path]; last != nil {
		return last
	}
	return map[string]string{}
}

// forgetMissing runs before an installation. A config file that is not there may
// come with the game, with defaults that must not win over the settings.
func (s *server) forgetMissing(files []template.ConfigFile) error {
	root, err := os.OpenRoot(s.volumeDir())
	if err != nil {
		return err
	}
	defer root.Close()
	s.mu.Lock()
	last := s.saved.Written
	s.mu.Unlock()
	written := maps.Clone(last)
	missing := false
	for _, f := range files {
		if _, err := root.Lstat(f.Path); errors.Is(err, fs.ErrNotExist) {
			delete(written, f.Path)
			missing = true
		}
	}
	if !missing {
		return nil
	}
	if written == nil {
		written = map[string]map[string]string{}
	}
	s.remember(written)
	return nil
}

func (s *server) remember(written map[string]map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved.Written = written // a new map each time: guests read the old one
	if err := s.save(); err != nil {
		s.n.log.Warn("the last settings of a server are not saved", "server", s.id, "err", err)
	}
}

// emptyDir deletes everything inside dir, whatever the game did to it.
func emptyDir(ctx context.Context, dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := volume.RemoveAll(ctx, root, e.Name()); err != nil {
			return err
		}
	}
	return nil
}
