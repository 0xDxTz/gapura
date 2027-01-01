package main

import (
	"context"
	"path/filepath"

	"github.com/0xDxTz/gapura/internal/report"
)

// serviceOf looks whether the panel answers: there is no service on Windows.
func serviceOf(_ context.Context, data string) (kind string, s *report.Service) {
	s = &report.Service{State: "stopped", ExitCode: -1, Restarts: -1}
	if err := desktopSettings(data); err != nil {
		s.Log = err.Error()
		return report.OnWindows, s
	}
	if address, _ := running(); address != "" {
		s.State = "running"
	} else {
		s.Log = lastError(tailOf(filepath.Join(data, logFile)))
	}
	return report.OnWindows, s
}
