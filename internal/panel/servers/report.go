package servers

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/report"
	"github.com/0xDxTz/gapura/internal/template"
	"github.com/0xDxTz/gapura/internal/version"
)

// reportTimeout is short: a node that hangs may be the very problem.
const reportTimeout = 5 * time.Second

// serverReport is the report about one server. What the caller may not see in
// the panel is not in it: everything about the machine is for admins.
func (s *Service) serverReport(w http.ResponseWriter, c call) error {
	own, err := c.srv.Template()
	if err != nil {
		return err
	}
	var known *template.Template
	if t, ok := s.Templates.Builtin(c.srv.TemplateID); ok {
		known = &t
	}
	state, _, node := s.view(c.srv)
	f := s.facts(c.srv)
	f.bedrock = s.bedrockFacts(c.srv, own, state == "running" && node.RestartNeeded)
	v := judge(f)
	from, answered := s.askNode(c.Context(), c.srv.NodeID, c.srv.NodeName, c.srv.ID)

	one := report.Server{Template: report.Compare(own, known), GameVersion: node.GameVersion, State: state, Busy: node.Busy, Now: time.Now(),
		Ended: from.Ended, Started: from.Started, EndedUnknown: !answered, InstallError: node.InstallError, ClosedPort: node.ClosedPort, ClosedProto: node.ClosedProtocol, SleepMinutes: c.srv.SleepMinutes,
		Invite: &report.Invite{Way: v.way, Reach: v.reach, Problem: v.problem, Port: f.net.Router.Port},
		Limits: c.srv.Limits, CrashRestart: c.srv.CrashRestart, NeedsRestart: node.RestartNeeded}
	switch {
	case awaitsWorld(c.srv): // also when the panel is wrong about it
		one.Held = "waiting-for-world"
	case c.srv.Suspended:
		one.Held = "suspended"
	}
	if one.GameVersion == "" && known != nil && plainVersion.MatchString(c.srv.Variables["VERSION"]) { // as in invite
		one.GameVersion = c.srv.Variables["VERSION"]
	}
	if since := s.Started(c.srv.ID); !since.IsZero() {
		one.Since = time.Since(since)
	} else if e := from.Ended; e != nil && slices.Contains([]string{"offline", "crashed", "install_failed", "sleeping"}, state) {
		one.Since = time.Since(e.At)
	}
	write := slices.Contains(c.perms, api.PermSettingsWrite)
	if write || slices.Contains(c.perms, api.PermSettingsRead) {
		one.Settings = report.Changed(own, known, c.srv.Variables, c.srv.Start, write)
	}

	out := report.Report{Version: version.Version, Server: &one}
	if c.actor.Admin {
		n, err := s.Store.GetNode(c.Context(), c.srv.NodeID)
		if err != nil {
			return err
		}
		out.Program, out.Node = s.program(), s.nodeReport(n, from)
	}
	return sendReport(w, out)
}

// panelReport is about the panel and one node: ?node=, else the one inside the
// panel, else the first.
func (s *Service) panelReport(w http.ResponseWriter, r *http.Request) error {
	if _, err := core.RequireAdmin(r.Context()); err != nil {
		return err
	}
	list, err := s.Store.ListNodes(r.Context()) // the local one first
	if err != nil {
		return err
	}
	out := report.Report{Version: version.Version, Program: s.program()}
	id := r.FormValue("node")
	at := slices.IndexFunc(list, func(n store.Node) bool { return id == "" || n.ID == id })
	if at < 0 && id != "" {
		return httpx.NotFound("Node")
	}
	if at >= 0 {
		from, _ := s.askNode(r.Context(), list[at].ID, list[at].Name, "")
		out.Node = s.nodeReport(list[at], from)
	}
	return sendReport(w, out)
}

func sendReport(w http.ResponseWriter, r report.Report) error {
	return httpx.OK(w, api.Report{Text: r.Text(), IssueURL: report.IssueURL})
}

func (s *Service) program() *report.Program {
	p := report.ThisProgram()
	p.Schema = report.Schema{Have: store.Schema(), Known: store.Schema()} // it would not have opened another one
	return p
}

// askNode gets what only the node knows. Older nodes have no such route, and
// then the report says so.
func (s *Service) askNode(ctx context.Context, id, name, server string) (out nodeapi.Report, ok bool) {
	c, err := s.Nodes.Client(id, name)
	if err != nil {
		return out, false
	}
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()
	err = c.Do(ctx, "GET", "/v1/report?server="+server, nil, &out)
	return out, err == nil
}

func (s *Service) nodeReport(n store.Node, from nodeapi.Report) *report.Node {
	v := s.Nodes.View(n)
	out := &report.Node{Local: v.Local, Online: "no", Installation: from.Installation, Servers: v.ServerCount}
	if v.Online {
		out.Online = "yes"
	}
	if i := v.Info; i != nil { // of a node that is away: as it was
		out.Version, out.Driver, out.Isolation, out.Warnings = i.Version, i.Driver, i.Isolation, i.Warnings
		out.Machine = report.Machine{OS: i.OS, Kernel: i.Kernel, Arch: i.Arch}
		out.MemoryMB, out.DiskMB = i.MemoryMB, i.DiskMB
		if out.SameBuild = report.SameBuild(i.Version, from.Commit); v.Local { // the same program
			out.SameBuild = "yes"
		}
	}
	if v.Stats != nil {
		out.MemoryUsedMB, out.DiskUsedMB = v.Stats.MemoryUsedMB, v.Stats.DiskUsedMB
	} else {
		out.MemoryMB, out.DiskMB = 0, 0 // how much is free is not known
	}
	if v.Network != nil {
		out.Router = v.Network.Router.State
	}
	return out
}
