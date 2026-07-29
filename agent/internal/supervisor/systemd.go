package supervisor

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var validID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// ValidID reports whether id is safe to use as a systemd unit name component.
func ValidID(id string) bool {
	return validID.MatchString(id)
}

// Systemd supervises processes as transient `systemd-run --user` services.
type Systemd struct{}

func NewSystemd() *Systemd {
	return &Systemd{}
}

func unitName(id string) (string, error) {
	if !validID.MatchString(id) {
		return "", fmt.Errorf("invalid server id %q", id)
	}
	return "gp-" + id + ".service", nil
}

func (s *Systemd) Start(ctx context.Context, spec ServerSpec) error {
	unit, err := unitName(spec.ID)
	if err != nil {
		return err
	}
	if len(spec.Command) == 0 {
		return fmt.Errorf("command required")
	}

	args := []string{"--user", "--unit=" + strings.TrimSuffix(unit, ".service"), "--collect"}
	if spec.WorkDir != "" {
		args = append(args, "--working-directory="+spec.WorkDir)
	}
	if spec.MemoryMB > 0 {
		args = append(args, fmt.Sprintf("--property=MemoryMax=%dM", spec.MemoryMB))
	}
	for k, v := range spec.Env {
		args = append(args, fmt.Sprintf("--setenv=%s=%s", k, v))
	}
	args = append(args, "--")

	// systemd's ExecStart resolution requires an absolute path or a bare
	// name looked up on $PATH — it does not resolve "./foo" against
	// --working-directory the way a shell would, and it resolves any
	// relative path against systemd-run's own invocation directory (the
	// agent's cwd), not the unit's working directory. Most game server
	// distributions (Bedrock's bedrock_server, many Java launchers) ship a
	// binary meant to be run as "./binary" from their own directory, so
	// resolve that one explicit-relative-path case to an absolute path
	// ourselves; leave bare commands (e.g. "java", "sleep") alone for
	// $PATH lookup.
	command := append([]string(nil), spec.Command...)
	if len(command) > 0 && spec.WorkDir != "" {
		if rel := command[0]; strings.HasPrefix(rel, "./") || strings.HasPrefix(rel, "../") {
			if absWorkDir, err := filepath.Abs(spec.WorkDir); err == nil {
				command[0] = filepath.Join(absWorkDir, rel)
			}
		}
	}
	args = append(args, command...)

	cmd := exec.CommandContext(ctx, "systemd-run", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemd-run: %w: %s", err, stderr.String())
	}
	return nil
}

func (s *Systemd) Stop(ctx context.Context, id string) error {
	unit, err := unitName(id)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "systemctl", "--user", "stop", unit)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := stderr.String()
		if strings.Contains(msg, "not loaded") || strings.Contains(msg, "not be found") {
			return nil // already stopped/gone: idempotent
		}
		return fmt.Errorf("systemctl stop: %w: %s", err, msg)
	}
	return nil
}

func (s *Systemd) Status(ctx context.Context, id string) (ServerStatus, error) {
	unit, err := unitName(id)
	if err != nil {
		return ServerStatus{}, err
	}
	cmd := exec.CommandContext(ctx, "systemctl", "--user", "show", unit, "-p", "ActiveState", "-p", "MainPID")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return ServerStatus{}, fmt.Errorf("systemctl show: %w: %s", err, stderr.String())
	}

	var activeState string
	var pid int
	for _, line := range strings.Split(stdout.String(), "\n") {
		if v, ok := strings.CutPrefix(line, "ActiveState="); ok {
			activeState = v
		}
		if v, ok := strings.CutPrefix(line, "MainPID="); ok {
			pid, _ = strconv.Atoi(v)
		}
	}

	switch activeState {
	case "active", "activating", "reloading":
		return ServerStatus{Status: StatusRunning, PID: pid}, nil
	case "inactive", "failed", "deactivating", "":
		return ServerStatus{Status: StatusStopped}, nil
	default:
		return ServerStatus{Status: StatusUnknown}, nil
	}
}
