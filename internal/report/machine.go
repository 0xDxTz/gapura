package report

import (
	"os"
	"regexp"
	"runtime"
	"strings"

	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/version"
)

// Kinds of installation. "by hand" is everything that no service starts.
const (
	ByHand      = "by hand"
	UserService = "user service"
	RootService = "root service"
	MacService  = "macOS service"
	OnWindows   = "Windows"
	Container   = "container"
)

var Installations = []string{ByHand, UserService, RootService, MacService, OnWindows, Container}

// ThisMachine describes where this program runs.
func ThisMachine() Machine {
	name, kernel := platform.Release()
	return Machine{OS: name, Kernel: kernel, Arch: runtime.GOARCH}
}

var ownUnit = regexp.MustCompile(`/gapura(-node)?\.service(/|\s|$)`)

// Running tells how this process was started.
func Running() string {
	if kind := fixed(); kind != "" {
		return kind
	}
	if platform.Name == platform.MacOS {
		if strings.HasPrefix(os.Getenv("XPC_SERVICE_NAME"), "dev.dxtz.gapura") { // launchd names its agents this way
			return MacService
		}
		return ByHand
	}
	cgroup, _ := os.ReadFile("/proc/self/cgroup")
	switch {
	case !ownUnit.Match(cgroup):
		return ByHand
	case os.Geteuid() == 0:
		return RootService
	}
	return UserService
}

// fixed is the kind of installation where there is only one.
func fixed() string {
	if platform.Name == platform.Windows {
		return OnWindows
	}
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(mark); err == nil {
			return Container
		}
	}
	return ""
}

// ThisProgram is for a panel or node about itself.
func ThisProgram() *Program {
	return &Program{Commit: version.Commit, Machine: ThisMachine(), Installation: Running()}
}
