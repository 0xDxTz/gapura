package panel

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/template"
)

const canary = "cAnArY"

func (c *client) report(path string) string {
	c.e.Helper()
	var r api.Report
	c.must(200, "GET", path, nil, &r)
	if !strings.HasSuffix(r.IssueURL, "/issues/new?template=bug.yml") { // the address stays in the history of the browser
		c.e.Errorf("the form is at %s", r.IssueURL)
	}
	return r.Text
}

func line(t *testing.T, text, key string) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^- `+regexp.QuoteMeta(key)+`: (.*)$`).FindAllStringSubmatch(text, -1)
	if len(m) == 0 {
		t.Errorf("no %q in\n%s", key, text)
		return ""
	}
	return m[len(m)-1][1]
}

func valheim(name string) api.CreateServerRequest {
	return api.CreateServerRequest{Name: name, Description: canary, TemplateID: "valheim", Limits: template.Limits{MemoryMB: 1024},
		Variables: map[string]string{"SERVER_PASSWORD": canary + "-password", "WORLD_NAME": canary}}
}

// Everything that somebody typed in, and everything a node says, has the canary
// in it. None of it may come out.
func TestCanarySecretsNeverAppearInAReport(t *testing.T) {
	e := start(t, false)
	e.p.opts.DataDir += canary
	node := newFakeNode()
	node.info.Store(&nodeapi.Info{Info: api.NodeInfo{Version: "v0.2.1-" + canary, Hostname: canary, System: "linux", OS: "Ubuntu 24.04 " + canary, Kernel: "6.8.0-" + canary,
		Arch: canary, CPUModel: canary, MemoryMB: 8192, DiskMB: 100_000, Driver: canary, Isolation: canary, Warnings: []string{
			"Servers stop when " + canary + " logs out and do not start at boot. To fix it run: sudo loginctl enable-linger " + canary, canary}}})
	node.report.Store(&nodeapi.Report{Commit: canary, Installation: canary, Started: &nodeapi.Start{Wait: canary, Seconds: 9, Check: canary},
		Ended: &nodeapi.Ending{Kind: canary, Code: 3, Signal: canary, By: canary, Why: canary, At: time.Now()}})
	var join api.NodeJoin
	e.admin.must(201, "POST", "/api/nodes", api.CreateNodeRequest{Name: canary, PublicHost: canary + ".example.com"}, &join)
	e.node = node
	leave := e.connect(join)
	owner, _ := e.user(canary, api.Quota{Servers: 2})
	e.admin.must(201, "POST", "/api/webhooks", api.SaveWebhookRequest{Name: canary, URL: "https://hooks.example.com/" + canary, Format: "json", Events: []string{"*"}, Enabled: true}, nil)
	var d api.ServerDetail
	owner.must(201, "POST", "/api/servers", valheim(canary), &d)
	e.eventually("installed", func() bool { return e.state(d.ID) == "offline" })
	path := "/api/servers/" + d.ID
	command := "./" + canary
	owner.must(200, "PATCH", path, api.UpdateServerRequest{Start: &command, PublicStatus: &api.PublicStatusSettings{Slug: strings.ToLower(canary)}}, nil)

	check := func(what string, c *client, path string) {
		t.Helper()
		res := c.send("GET", path, nil)
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		if text := strings.ToLower(string(body)); res.StatusCode != 200 || strings.Contains(text, strings.ToLower(canary)) || strings.Contains(text, d.ID) ||
			strings.Contains(text, "203.0.113") || strings.Contains(text, "192.168.") || strings.Contains(text, "10.0.0") {
			t.Errorf("%s: %d %s", what, res.StatusCode, body)
		}
	}
	all := func(what string) {
		t.Helper()
		check(what+", owner", owner, path+"/report")
		check(what+", admin", e.admin, path+"/report")
		check(what+", panel", e.admin, "/api/report")
		check(what+", node", e.admin, "/api/report?node="+join.Node.ID)
	}
	all("offline")

	say := func(st nodeapi.ServerStatus) {
		t.Helper()
		st.ID = d.ID
		node.emit(nodeapi.Event{Type: "network", NodeNetwork: &api.NodeNetwork{LocalIP: "192.168.1.5", Router: api.PortStatus{State: "cgnat", ExternalIP: "203.0.113.7", Method: canary, Detail: canary}}})
		node.emit(nodeapi.Event{Type: "network", ServerID: d.ID, Network: &nodeapi.ServerNetwork{Router: api.PortStatus{State: "conflict", ExternalIP: "203.0.113.7", Port: 2456, Detail: canary},
			Relay: nodeapi.RelayPort{State: canary, Host: canary + ".example.net", Port: 1}}})
		node.emit(nodeapi.Event{Type: "state", ServerID: d.ID, Status: &st})
		e.eventually(st.State, func() bool { return e.state(d.ID) == st.State })
	}
	say(nodeapi.ServerStatus{State: "crashed", Busy: canary, GameVersion: "1-" + canary, WokenBy: canary})
	all("crashed")
	say(nodeapi.ServerStatus{State: "running", ClosedPort: 2456, ClosedProtocol: canary, GameVersion: "10.0.0.5", WokenBy: canary,
		Stats: &api.ServerStats{UptimeSeconds: 100, Players: &api.Players{Names: []string{canary}, Online: 1}}})
	all("running")
	if got := line(t, e.admin.report(path+"/report"), "Closed port"); got != "2456, protocol not known" {
		t.Error(got)
	}
	for text, want := range map[string]string{
		"The install script failed (exit code 1): rm: cannot remove '/home/" + canary + "/x': No space left on device": "disk-full",
		"password " + canary + " was refused by " + canary + ".example.com":                                            "other",
	} {
		say(nodeapi.ServerStatus{State: "install_failed", InstallError: text})
		all("install failed")
		if got := line(t, owner.report(path+"/report"), "Install error"); got != want {
			t.Errorf("%s: %s, want %s", text, got, want)
		}
	}

	// A template of somebody's own is not called by its name, nor are its settings.
	e.admin.must(200, "POST", "/api/templates/import", api.ImportTemplateRequest{Content: fmt.Sprintf(`
id: %[1]s-game
name: %[2]s
game: %[2]s
category: generic
description: %[2]s
version: 1
variables: [{key: %[3]s, name: x, type: string, default: a}]
ports: [{name: game, protocol: tcp, default: 27100}]
limits: {memory_mb: 256}
install: {script: "true"}
start: ./%[2]s
stop: {signal: SIGTERM}
`, strings.ToLower(canary), canary, strings.ToUpper(canary))}, nil)
	e.admin.must(201, "POST", "/api/servers", api.CreateServerRequest{Name: canary, TemplateID: strings.ToLower(canary) + "-game", Limits: template.Limits{MemoryMB: 256},
		Variables: map[string]string{strings.ToUpper(canary): canary}}, &d)
	path = "/api/servers/" + d.ID
	check("own template", e.admin, path+"/report")
	text := e.admin.report(path + "/report")
	if line(t, text, "Template") != "custom" || line(t, text, "Changed settings") != "1 of a custom template" {
		t.Error(text)
	}

	// What goes wrong while asking says no more: the one thing that can is a node that leaves.
	leave()
	e.eventually("the node is gone", func() bool { return e.state(d.ID) == "unknown" })
	check("node away", e.admin, path+"/report")
	check("node away", e.admin, "/api/report")
}

// A member gets what the panel shows them about this one server, and nothing else.
func TestALimitedMemberLearnsNothingBeyondWhatThePanelShows(t *testing.T) {
	e := start(t, true)
	const token = "3f2a9c17d0e84b6f5a1c2d3e4f5a6b7c8d9e0f1a" // looks like a commit
	e.node.report.Store(&nodeapi.Report{Commit: token, Installation: "root service", Ended: &nodeapi.Ending{Kind: "run", Code: 1, Why: "port-in-use", At: time.Now()}})
	var d api.ServerDetail
	e.admin.must(201, "POST", "/api/servers", valheim("s"), &d)
	path := "/api/servers/" + d.ID
	member, u := e.user("mona", api.Quota{})
	member.must(404, "GET", path+"/report", nil, nil)
	member.must(403, "GET", "/api/report", nil, nil)
	member.must(403, "GET", "/api/report?node="+d.NodeID, nil, nil)
	e.client().must(401, "GET", path+"/report", nil, nil)
	e.client().must(401, "GET", "/api/report", nil, nil)

	e.admin.must(201, "POST", path+"/members", api.SaveMemberRequest{Login: "mona", Permissions: []string{"files.read", "settings.read"}}, nil)
	member.must(403, "GET", path+"/report", nil, nil) // it tells how the last run ended, which is on the console

	can := func(perms ...string) string {
		t.Helper()
		e.admin.must(200, "PATCH", path+"/members/"+u.ID, api.SaveMemberRequest{Permissions: perms}, nil)
		return member.report(path + "/report")
	}
	text := can("console.read")
	for _, key := range []string{"System", "Installation", "Database", "Isolation", "Warnings", "Free memory", "Free disk", "Router", "Kind", "Servers"} {
		if strings.Contains(text, "- "+key+":") {
			t.Errorf("a member reads %s:\n%s", key, text)
		}
	}
	if strings.Contains(text, token) || strings.Contains(text, "WORLD_NAME") || strings.Contains(text, "SERVER_PASSWORD") || strings.Contains(text, "root") {
		t.Error(text)
	}
	if got := line(t, text, "Changed settings"); !strings.HasPrefix(got, "not shown") {
		t.Error(got)
	}
	if got := line(t, text, "Start command"); !strings.HasPrefix(got, "not shown") {
		t.Error(got)
	}
	if line(t, text, "Template") != "valheim, built-in" || line(t, text, "Reason") != "port-in-use" || line(t, text, "Gapura") != "dev" {
		t.Error(text)
	}
	// Whether a secret is set is not theirs to know: the panel shows it empty.
	if got := line(t, can("console.read", "settings.read"), "Changed settings"); got != "WORLD_NAME" {
		t.Error(got)
	}
	if got := line(t, can("console.read", "settings.write"), "Changed settings"); got != "SERVER_PASSWORD, WORLD_NAME" {
		t.Error(got)
	}
	if text := e.admin.report(path + "/report"); !strings.Contains(text, "- Installation: root service\n") || strings.Contains(text, token) || !strings.Contains(text, "same build as the panel: yes") || line(t, text, "Changed settings") != "SERVER_PASSWORD, WORLD_NAME" {
		t.Error(text)
	}
	e.admin.must(404, "GET", "/api/report?node=nope", nil, nil)
}

// A node that is older than the route answers 404, and the rest of the report stands.
func TestReportWithAnOlderNode(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	text := e.admin.report("/api/servers/" + d.ID + "/report")
	if line(t, text, "Last end") != "not known" || line(t, text, "Reason") != "not known" || line(t, text, "State") != "offline" || !strings.Contains(text, "- Isolation: none, ") ||
		!strings.Contains(text, "connected: yes") {
		t.Error(text)
	}
	if line(t, text, "Ports before the start") != "not known" {
		t.Error(text)
	}
	e.node.report.Store(&nodeapi.Report{})
	if text = e.admin.report("/api/servers/" + d.ID + "/report"); line(t, text, "Last end") != "not recorded" || line(t, text, "Ports after the start") != "not recorded" {
		t.Error(text)
	}

	// It knows that a port is closed, but not which half of it. Later ones do.
	for protocol, want := range map[string]string{"": "27015, protocol not known", "tcp": "27015, protocol tcp", "udp": "27015, protocol udp"} {
		e.node.emit(nodeapi.Event{Type: "state", ServerID: d.ID, Status: &nodeapi.ServerStatus{State: "running", ClosedPort: 27015, ClosedProtocol: protocol}})
		e.eventually(want, func() bool { return line(t, e.admin.report("/api/servers/"+d.ID+"/report"), "Closed port") == want })
	}
}
