package node

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node/driver"
	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/report"
	"github.com/0xDxTz/gapura/internal/version"
)

// ending takes note of how a run ended, for problem reports. What the console
// says about the reason becomes one word here, so that the lines stay on the
// node. Called with s.mu held.
func (s *server) ending(op operation, exit shim.Exit) *nodeapi.Ending {
	e := &nodeapi.Ending{Kind: op.Kind, Code: exit.Code, Signal: exit.Signal, By: exit.Reason, Ready: exit.Ready, OutOfMemory: exit.OutOfMemory, At: exit.At}
	if e.At.IsZero() {
		e.At = time.Now().UTC().Truncate(time.Second)
	}
	switch {
	case exit.Reason != shim.ByItself || exit.Clean() || op.Kind != shim.KindRun:
	case exit.Error != "":
		e.Why = report.Reason(exit.Error)
	default:
		e.Why = report.Cause(shim.Tail(s.logFile(), shim.Cursor{Run: exit.Run}, 200))
	}
	return e
}

// noteStart changes what is known about the last start. Called with s.mu held.
func (s *server) noteStart(change func(*nodeapi.Start)) {
	if s.saved.Started == nil {
		return // an older node started it, and nobody noted how
	}
	now := *s.saved.Started
	change(&now)
	if now != *s.saved.Started {
		s.saved.Started = &now
		s.save()
	}
}

// heldBack takes note of a start that waits for a port since begin, or did.
func (s *server) heldBack(wait string, begin time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noteStart(func(st *nodeapi.Start) { st.Wait, st.Seconds = wait, int(time.Since(begin).Seconds()) })
}

func (n *Node) report(w http.ResponseWriter, r *http.Request) error {
	out := nodeapi.Report{Commit: version.Commit, Installation: report.Running()}
	if id := r.FormValue("server"); id != "" {
		s, err := n.server(id)
		if err != nil {
			return err
		}
		s.mu.Lock()
		out.Ended, out.Started = s.saved.Ended, s.saved.Started
		s.mu.Unlock()
	}
	volume.JSON(w, http.StatusOK, out)
	return nil
}

// Seen is a server as its files say.
type Seen struct {
	Spec         nodeapi.ServerSpec
	State        api.ServerState
	InstallError string
	GameVersion  string
	ClosedPort   int
	ClosedProto  string // tcp|udp, "" = not known
	Ended        *nodeapi.Ending
	Started      *nodeapi.Start
	Broken       bool // its files cannot be read
}

// Look reads what a node has saved in the data directory, whether one is running
// there or not. It takes no lock and writes nothing, unlike New.
func Look(data string) ([]Seen, error) {
	dir := filepath.Join(data, "node", "servers")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Seen
	for _, e := range entries {
		if driver.CheckID(e.Name()) != nil {
			continue
		}
		var one Seen
		var st saved
		if err := readJSON(filepath.Join(dir, e.Name(), "spec.json"), &one.Spec); errors.Is(err, fs.ErrNotExist) {
			continue // as in load
		} else if err != nil {
			one.Broken = true
		}
		if readJSON(filepath.Join(dir, e.Name(), "state.json"), &st) != nil {
			one.Broken = true
		}
		one.Spec.ID = e.Name()
		one.State, one.InstallError, one.GameVersion, one.Ended, one.Started = st.State, st.InstallError, st.GameVersion, st.Ended, st.Started
		if st.Op != nil && st.State == running {
			one.ClosedPort, one.ClosedProto = st.Op.ClosedPort, st.Op.ClosedProtocol
		}
		out = append(out, one)
	}
	return out, nil
}

// Describe tells what a node on this machine would offer. name is the driver, as
// in Options.
func Describe(ctx context.Context, data, name string) (api.NodeInfo, api.NodeStats, error) {
	d, err := driver.Detect(ctx, driver.Options{DataDir: data, Runtimes: filepath.Join(data, "node", "runtimes"), Force: name})
	if err != nil {
		return api.NodeInfo{}, api.NodeStats{}, err
	}
	return hostInfo(data, d), new(hostMeter).sample(data), nil
}
