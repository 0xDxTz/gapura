package main

import (
	"os"
	"testing"
)

// Some tests start this test program as Gapura itself. This has to be there on every
// system: without it, such a program runs the tests again, which start it again.
func TestMain(m *testing.M) {
	if os.Getenv("GAPURA_TEST_RUN") != "" || (len(os.Args) > 1 && os.Args[1] == "shim") {
		os.Exit(run(os.Args[1:]))
	}
	os.Exit(m.Run())
}
