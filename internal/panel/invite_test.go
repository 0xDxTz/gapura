package panel

import (
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

func TestInvite(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	path := "/api/servers/" + d.ID + "/invite"
	invite := func(c *client) (i api.Invite) {
		t.Helper()
		c.must(200, "GET", path, nil, &i)
		return i
	}
	if i := invite(e.admin); i.Up || i.Reach != "unlikely" || i.Problem != "lan" || i.Game != "Anything" || i.Address != "192.0.2.1:27015" || i.Checkable {
		t.Errorf("%+v", i)
	}
	e.admin.must(409, "POST", path+"/check", nil, nil)

	// Allowing it is up to an admin, and the node hears it at once.
	var nodes []api.Node
	e.admin.must(200, "GET", "/api/nodes", nil, &nodes)
	if nodes[0].OpenPorts {
		t.Error("on without being asked")
	}
	on := true
	member, _ := e.user("mona", api.Quota{Servers: 1})
	member.must(403, "PATCH", "/api/nodes/"+nodes[0].ID, api.UpdateNodeRequest{OpenPorts: &on}, nil)
	member.must(404, "GET", path, nil, nil)
	e.admin.must(200, "PATCH", "/api/nodes/"+nodes[0].ID, api.UpdateNodeRequest{OpenPorts: &on}, &nodes[0])
	e.node.mu.Lock()
	got := e.node.settings
	e.node.mu.Unlock()
	if len(got) != 2 || got[0].OpenPorts || !got[1].OpenPorts || !nodes[0].OpenPorts {
		t.Errorf("the node was told %+v", got)
	}

	at := time.Now().UTC().Truncate(time.Second)
	e.node.set(d.ID, "running")
	e.node.emit(nodeapi.Event{Type: "network", NodeNetwork: &api.NodeNetwork{LocalIP: "192.168.1.5", Router: api.PortStatus{State: "open", ExternalIP: "8.8.4.4"}}})
	e.node.emit(nodeapi.Event{Type: "network", ServerID: d.ID, Network: &nodeapi.ServerNetwork{Router: api.PortStatus{State: "open", ExternalIP: "8.8.4.4"}, OutsideAt: &at}})
	e.eventually("the router's address", func() bool { return invite(e.admin).Address == "8.8.4.4:27015" })
	i := invite(e.admin)
	if i.Reach != "proven" || i.Proof.Kind != "joined" || !i.Proof.At.Equal(at) || i.LocalIP != "192.168.1.5" || !i.Up {
		t.Errorf("%+v", i)
	}
	var list []api.Server
	e.admin.must(200, "GET", "/api/servers", nil, &list)
	if list[0].Address != "8.8.4.4:27015" {
		t.Errorf("the list says %s", list[0].Address)
	}
	e.admin.must(200, "GET", "/api/nodes", nil, &nodes)
	if n := nodes[0].Network; n == nil || n.LocalIP != "192.168.1.5" {
		t.Errorf("%+v", n)
	}

	// Members see the address, but not the inside of the network.
	e.admin.must(201, "POST", "/api/servers/"+d.ID+"/members", api.SaveMemberRequest{Login: "mona", Permissions: []string{"console.read"}}, nil)
	if i := invite(member); i.Address != "8.8.4.4:27015" || i.LocalIP != "" {
		t.Errorf("%+v", i)
	}

	// The address of a home is not for the public page, unless somebody entered it.
	slug := api.PublicStatusSettings{Slug: "our-world"}
	e.admin.must(200, "PATCH", "/api/servers/"+d.ID, api.UpdateServerRequest{PublicStatus: &slug}, nil)
	var public api.PublicStatus
	e.client().must(200, "GET", "/api/public/status/our-world", nil, &public)
	if public.Address != "192.0.2.1:27015" {
		t.Errorf("strangers see %s", public.Address)
	}
}

// People are told to send this to others, so a node must not be able to write
// anything into it.
func TestNodesCannotWriteInvitations(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	long := strings.Repeat("x", 1<<20)
	e.node.emit(nodeapi.Event{Type: "state", ServerID: d.ID, Status: &nodeapi.ServerStatus{State: "running", GameVersion: "1.0 visit evil.example"}})
	e.node.emit(nodeapi.Event{Type: "network", ServerID: d.ID, Network: &nodeapi.ServerNetwork{Router: api.PortStatus{State: "open", ExternalIP: "evil.example", Method: long, Detail: long, Port: -4}}})
	e.node.emit(nodeapi.Event{Type: "network", NodeNetwork: &api.NodeNetwork{LocalIP: "<b>", Router: api.PortStatus{State: long}}})
	var i api.Invite
	e.eventually("running", func() bool {
		e.admin.must(200, "GET", "/api/servers/"+d.ID+"/invite", nil, &i)
		return i.Up && i.LocalIP == ""
	})
	if i.Address != "192.0.2.1:27015" || i.Version != "" || i.Reach == "proven" || i.ProblemPort != 0 {
		t.Errorf("%+v", i)
	}
}
