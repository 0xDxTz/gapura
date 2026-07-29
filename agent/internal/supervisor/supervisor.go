// Package supervisor manages the lifecycle of game server processes on a node.
// The systemd backend requires no root: transient units run under the
// invoking user's systemd --user instance (systemd-run --user), giving
// process supervision, cgroup resource limits, and journald logs without a
// container runtime.
package supervisor

import "context"

type Status string

const (
	StatusRunning Status = "running"
	StatusStopped Status = "stopped"
	StatusUnknown Status = "unknown"
)

type ServerSpec struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Command  []string          `json:"command"`
	WorkDir  string            `json:"workdir"`
	Env      map[string]string `json:"env,omitempty"`
	MemoryMB int               `json:"memory_mb,omitempty"`
}

type ServerStatus struct {
	Status Status `json:"status"`
	PID    int    `json:"pid,omitempty"`
}

type Supervisor interface {
	Start(ctx context.Context, spec ServerSpec) error
	Stop(ctx context.Context, id string) error
	Status(ctx context.Context, id string) (ServerStatus, error)
}
