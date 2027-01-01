package driver

import (
	"fmt"
	"slices"
	"testing"

	"github.com/0xDxTz/gapura/internal/report"
)

// A problem report has no sentences, so every warning needs a word of its own in
// package report. Nodes of other versions send the same sentences.
func known(t *testing.T, warnings ...string) []string {
	t.Helper()
	got := report.Warnings(warnings)
	if slices.Contains(got, report.Other) {
		t.Errorf("package report does not know one of %q", warnings)
	}
	return got
}

func TestReportKnowsTheWarnings(t *testing.T) {
	d, err := Detect(t.Context(), Options{DataDir: t.TempDir(), Runtimes: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	known(t, d.Warnings...)
	known(t, fmt.Sprintf("Games are not isolated: Gapura can only do that on Linux. A game, its plugins and anyone who can edit "+
		"a server's files can do everything the user %s can. Only run what you trust, and only invite people you trust.", "bob"))
	known(t, "macOS cannot limit the memory and processor of a server. The limits only tell the game how much to take, and the panel how much to give out.",
		"Servers stop when you sign out of Windows or shut it down.", "Gapura runs as administrator, and so does every game. Start it without administrator rights.")
}
