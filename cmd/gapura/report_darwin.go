package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/0xDxTz/gapura/internal/report"
)

// serviceOf asks launchd for the agents that the installer makes.
func serviceOf(ctx context.Context, _ string) (kind string, s *report.Service) {
	for _, name := range []string{"gapura", "gapura-node"} {
		for _, domain := range []string{"gui", "user"} {
			s := agentOf(runs(ctx, "launchctl", "print", fmt.Sprintf("%s/%d/dev.dxtz.%s", domain, os.Getuid(), name)))
			if s == nil {
				continue
			}
			if home, err := os.UserHomeDir(); err == nil && s.State == "failed" {
				s.Log = lastError(tailOf(filepath.Join(home, "Library", "Logs", name+".log")))
			}
			return report.MacService, s
		}
	}
	return report.ByHand, &report.Service{State: "not-installed"}
}
