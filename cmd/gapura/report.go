package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/0xDxTz/gapura/internal/node"
	"github.com/0xDxTz/gapura/internal/panel"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/report"
	"github.com/0xDxTz/gapura/internal/template"
	"github.com/0xDxTz/gapura/internal/version"
)

// writeReport is for when the panel does not start. It only reads: it takes no
// lock, opens no database and never creates the data directory. The report goes
// to standard output and hints to standard error. People copy both from a
// terminal, so neither holds a name or a path.
func writeReport(args []string) error {
	f := newFlags("report")
	which := f.String("server", "", "`name` or id of the server it is about (default: the one that failed last)")
	if err := f.parse(args, 0); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	say := func(format string, a ...any) { fmt.Fprintf(os.Stderr, format+"\n", a...) }

	kind, service := installed(ctx, f.data)
	p := &report.Program{Commit: version.Commit, Machine: report.ThisMachine(), Installation: kind}
	p.Offline = &report.Offline{Data: lookAt(f.data), Service: service}
	p.Schema = report.ReadSchema(filepath.Join(panel.Dir(f.data), "gapura.db"), store.Schema())
	out := report.Report{Version: version.Version, Program: p}

	list, err := node.Look(f.data)
	if err == nil && p.Offline.Data == "found" {
		p.Offline.Servers = map[string]int{}
		for _, s := range list {
			p.Offline.Servers[cmp.Or(s.State, "unknown")]++
		}
	}
	// The directory has to exist for asking how much room there is.
	if out.Node, err = describe(ctx, f.data, len(list)); err != nil {
		say("What this machine offers to games could not be found out: %s.", report.ServiceReason(err.Error()))
	} else {
		out.Node.Installation = kind
	}
	s, err := choose(list, *which)
	if err != nil {
		return err
	}
	if s != nil {
		out.Server = serverFromFiles(*s)
	}

	fmt.Print(out.Text())

	say("")
	if p.Offline.Data != "found" {
		say("There is no data to read. If yours is elsewhere, add --data DIRECTORY. For a system service, run: sudo gapura report")
	}
	if s != nil && *which == "" {
		say("\"Server\" is the one that failed last. For another one add --server NAME.")
	} else if s == nil && len(list) > 0 {
		say("No server failed. To add one anyway: --server NAME.")
	}
	say("Read it, then paste it into an issue: %s", report.IssueURL)
	say("It holds no names, addresses, paths, values of settings or console lines. If lines of the console or the log explain the problem, add them by hand, without what is private.")
	return nil
}

// lookAt tells in what shape the data directory is.
func lookAt(dir string) string {
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "missing"
	case err != nil || !info.IsDir():
		return "not-readable"
	}
	entries, err := os.ReadDir(dir)
	switch {
	case checkOwner(dir, info) != nil && err != nil:
		return "belongs-to-another-user"
	case err != nil:
		return "not-readable"
	case len(entries) == 0:
		return "empty"
	}
	return "found"
}

func describe(ctx context.Context, data string, servers int) (*report.Node, error) {
	dir := data
	for { // the disk is the same a few directories up
		if _, err := os.Stat(dir); err == nil || filepath.Dir(dir) == dir {
			break
		}
		dir = filepath.Dir(dir)
	}
	info, stats, err := node.Describe(ctx, dir, os.Getenv("GAPURA_DRIVER"))
	if err != nil {
		return nil, err
	}
	return &report.Node{Local: true, Version: info.Version, Commit: version.Commit, Servers: servers,
		Machine: report.Machine{OS: info.OS, Kernel: info.Kernel, Arch: info.Arch}, Driver: info.Driver, Isolation: info.Isolation, Warnings: info.Warnings,
		MemoryMB: info.MemoryMB, MemoryUsedMB: stats.MemoryUsedMB, DiskMB: info.DiskMB, DiskUsedMB: stats.DiskUsedMB}, nil
}

// choose finds the server by name or id, or else the one that is in trouble, and
// of several the one that ended last.
func choose(list []node.Seen, which string) (*node.Seen, error) {
	var best *node.Seen
	for i := range list {
		s := &list[i]
		if which != "" {
			if s.Spec.ID == which || strings.EqualFold(s.Spec.Name, which) {
				return s, nil
			}
			continue
		}
		if s.State != "crashed" && s.State != "install_failed" && s.ClosedPort == 0 {
			continue
		}
		if best == nil || best.Ended == nil || s.Ended != nil && s.Ended.At.After(best.Ended.At) {
			best = s
		}
	}
	if which != "" {
		return nil, errors.New("there is no server of this name in the data directory")
	}
	return best, nil
}

func serverFromFiles(s node.Seen) *report.Server {
	spec := s.Spec
	var known *template.Template
	if all, err := template.Catalog(); err == nil {
		if i := slices.IndexFunc(all, func(t template.Template) bool { return t.ID == spec.Template.ID }); i >= 0 {
			known = &all[i]
		}
	}
	out := &report.Server{Template: report.Compare(spec.Template, known), GameVersion: s.GameVersion, State: s.State, Now: time.Now(), Ended: s.Ended,
		InstallError: s.InstallError, ClosedPort: s.ClosedPort, SleepMinutes: spec.SleepMinutes, Limits: spec.Limits, CrashRestart: spec.CrashRestart,
		Settings: report.Changed(spec.Template, known, spec.Variables, spec.Start, true)}
	if out.GameVersion == "" && known != nil {
		out.GameVersion = spec.Variables["VERSION"]
	}
	for _, p := range spec.Ports {
		if p.Port == s.ClosedPort {
			out.ClosedProto = p.Protocol
		}
	}
	if s.Ended != nil && s.State != "running" && s.State != "starting" {
		out.Since = time.Since(s.Ended.At)
	}
	return out
}

// installed tells how Gapura is installed here, and how its service does.
func installed(ctx context.Context, data string) (string, *report.Service) {
	kind, s := serviceOf(ctx, data)
	if own := report.Running(); own == report.Container || own == report.OnWindows {
		return own, s
	}
	return kind, s
}

// runs reads the output of a command that changes nothing.
func runs(ctx context.Context, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, name, args...).Output() // without an answer it is not known
	return string(out)
}

// unitOf reads what "systemctl show" says about one or more units and returns
// the one that is installed, nil when none is.
func unitOf(out string) (name string, s *report.Service) {
	for block := range strings.SplitSeq(out, "\n\n") {
		v := map[string]string{}
		for line := range strings.Lines(block) {
			key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
			v[key] = value
		}
		if v["LoadState"] != "loaded" {
			continue
		}
		one := &report.Service{ExitCode: number(v["ExecMainStatus"]), Restarts: number(v["NRestarts"])}
		switch one.State = map[string]string{"active": "running", "activating": "starting", "deactivating": "stopping", "inactive": "stopped", "failed": "failed"}[v["ActiveState"]]; {
		case v["SubState"] == "auto-restart": // it waits for the next try after a failure
			one.State = "failed"
		case one.State == "stopped" && name != "": // panel and node exclude each other, and the other one is in use
			continue
		}
		name, s = v["Id"], one
	}
	return name, s
}

// agentOf reads what "launchctl print" says about an agent.
func agentOf(out string) *report.Service {
	s := &report.Service{ExitCode: -1, Restarts: -1}
	for line := range strings.Lines(out) {
		switch key, value, _ := strings.Cut(strings.TrimSpace(line), " = "); key {
		case "state":
			if s.State == "" { // others that belong to it follow
				s.State = map[bool]string{true: "running", false: "stopped"}[value == "running"]
			}
		case "last exit code":
			code, _, _ := strings.Cut(value, ":")
			s.ExitCode = number(code)
		}
	}
	if s.State == "" {
		return nil
	}
	if s.State == "stopped" && s.ExitCode > 0 {
		s.State = "failed"
	}
	return s
}

// number is -1 for what is none.
func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}

// lastError picks what the program said last about ending, out of its log.
func lastError(log string) string {
	lines := strings.Split(strings.TrimSpace(log), "\n")
	for _, line := range slices.Backward(lines[max(0, len(lines)-200):]) {
		if strings.HasPrefix(line, "gapura: ") || strings.Contains(line, "level=ERROR") {
			return line
		}
	}
	return ""
}
