package main

import (
	"context"
	"os"
	"strings"

	"github.com/0xDxTz/gapura/internal/report"
)

// serviceOf asks systemd, as a normal user first for a service of their own.
func serviceOf(ctx context.Context, _ string) (kind string, s *report.Service) {
	for _, own := range []bool{true, false} {
		scope, kind := "--user", report.UserService
		if !own {
			scope, kind = "--system", report.RootService
		} else if os.Geteuid() == 0 {
			continue
		}
		name, s := unitOf(runs(ctx, "systemctl", scope, "show", "gapura.service", "gapura-node.service",
			"--property=Id,LoadState,ActiveState,SubState,ExecMainStatus,NRestarts"))
		if s == nil {
			continue
		}
		if s.State == "failed" {
			args := []string{"--unit=" + strings.TrimSuffix(name, ".service"), "--lines=200", "--output=cat", "--no-pager", "--quiet"}
			if own {
				args = append(args, "--user")
			}
			s.Log = lastError(runs(ctx, "journalctl", args...))
		}
		return kind, s
	}
	return report.ByHand, &report.Service{State: "not-installed"}
}
