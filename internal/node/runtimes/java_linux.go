package runtimes

import (
	"path/filepath"
	"runtime"
)

const noJava = "linux/" + runtime.GOARCH

// inJava is where the files of a build are in its archive.
var inJava place = belowFirst

// javaBuilds lists what this machine can run, best first.
func javaBuilds() []javaBuild {
	goos := "linux"
	if m, _ := filepath.Glob("/lib/ld-musl-*"); len(m) > 0 {
		goos = "alpine-linux"
	}
	return []javaBuild{{goos, adoptiumArch()}}
}
