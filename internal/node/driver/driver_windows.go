package driver

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	"golang.org/x/sys/windows"

	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/platform"
)

func warnings() ([]string, error) {
	out := []string{fmt.Sprintf(notIsolated, username()),
		"Servers stop when you sign out of Windows or shut it down."}
	if windows.GetCurrentProcessToken().IsElevated() {
		out = append(out, "Gapura runs as administrator, and so does every game. Start it without administrator rights.")
	}
	return out, nil
}

// Launch starts `gapura shim <run dir>` so that it goes on without us.
func (d *Driver) Launch(_ context.Context, u Unit) error {
	p, err := platform.Detach(func() *exec.Cmd {
		cmd := exec.Command(d.exe, "shim", u.RunDir)
		cmd.Env = append(shimEnv, "PATH="+os.Getenv("PATH"))
		cmd.Dir = os.Getenv("SYSTEMROOT") // not ours, which would keep that directory from being deleted
		return cmd
	})
	if err != nil {
		return err
	}
	return p.Release() // its end is reported through its socket
}

// Kill is the last resort when a shim does not answer. The game is in a job
// object that ends with it.
func (d *Driver) Kill(_ context.Context, _, runDir string) error {
	pid := shim.PID(runDir)
	if pid <= 0 {
		return nil
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if err := windows.TerminateProcess(h, 1); err != nil {
		return err
	}
	_, err = windows.WaitForSingleObject(h, 5000)
	return err
}
