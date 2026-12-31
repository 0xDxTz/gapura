//go:build !linux

package driver

import (
	"context"
	"fmt"
	"os"
)

// Detect describes the one way to run games there is without systemd and
// bubblewrap: as ordinary processes of the user.
func Detect(_ context.Context, o Options) (*Driver, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if o.Force != "" && o.Force != Process {
		return nil, fmt.Errorf("the driver %q needs Linux; use %s or leave it out", o.Force, Process)
	}
	warnings, err := warnings()
	if err != nil {
		return nil, err
	}
	return &Driver{Name: Process, Isolation: None, exe: exe, runtimes: o.Runtimes, dataDir: o.DataDir, Warnings: warnings}, nil
}

const notIsolated = "Games are not isolated: Gapura can only do that on Linux. A game, its plugins and anyone who can edit " +
	"a server's files can do everything the user %s can. Only run what you trust, and only invite people you trust."

// Bubblewrap tells whether Wrap uses it.
func (d *Driver) Bubblewrap() bool { return false }

// OwnCgroup tells whether each shim gets a cgroup to itself.
func (d *Driver) OwnCgroup() bool { return false }

// Dir is the working directory to start Wrap's result in.
func (d *Driver) Dir(u Unit) string { return u.Volume }

// Paths returns where the game finds its directory and the runtimes.
func (d *Driver) Paths(u Unit) (home, runtimes string) { return u.Volume, d.runtimes }

// Wrap returns argv: there is no sandbox to put it in.
func (d *Driver) Wrap(_ Unit, argv []string) []string { return argv }
