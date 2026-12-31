package runtimes

import (
	"os"
	"runtime"
	"strings"
)

const noJava = "this Mac. The oldest versions are only made for Intel processors; a Mac with Apple silicon runs them after: softwareupdate --install-rosetta"

// inJava leaves the wrapping of a macOS bundle behind.
func inJava(name string) string {
	_, name, _ = strings.Cut(name, "/Contents/Home/")
	return name
}

// javaBuilds lists what this machine can run, best first.
func javaBuilds() []javaBuild {
	builds := []javaBuild{{"mac", adoptiumArch()}}
	if runtime.GOARCH == "arm64" {
		if _, err := os.Stat("/Library/Apple/usr/libexec/oah/libRosettaRuntime"); err == nil {
			builds = append(builds, javaBuild{"mac", "x64"})
		}
	}
	return builds
}
