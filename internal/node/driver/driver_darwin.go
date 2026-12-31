package driver

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/0xDxTz/gapura/internal/node/shim"
)

func warnings() ([]string, error) {
	if os.Geteuid() == 0 {
		return nil, errors.New("on macOS games run with the rights of whoever starts Gapura, so it does not run as root. Start it as a normal user")
	}
	return []string{
		fmt.Sprintf(notIsolated, username()),
		"macOS cannot limit the memory and processor of a server. The limits only tell the game how much to take, and the panel how much to give out.",
	}, nil
}

// Launch starts `gapura shim <run dir>` in a session of its own.
func (d *Driver) Launch(_ context.Context, u Unit) error {
	cmd := exec.Command(d.exe, "shim", u.RunDir)
	cmd.Env = append(shimEnv, "PATH="+os.Getenv("PATH"))
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // the zombie; the shim's end is reported through its socket
	return nil
}

// Kill is the last resort when a shim does not answer: it ends the shim and
// everything below it.
func (d *Driver) Kill(_ context.Context, _, runDir string) error {
	if pid := shim.PID(runDir); pid > 1 {
		for _, p := range append([]int{pid}, shim.Descendants(pid)...) {
			syscall.Kill(p, syscall.SIGKILL)
		}
	}
	shim.KillLeftovers(runDir) // what a killed shim could not
	return nil
}
