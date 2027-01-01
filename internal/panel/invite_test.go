package panel

import (
	"fmt"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/template"
)

// Nobody is invited to a server that cannot be joined, whoever follows a link
// to the invitation.
func TestNobodyIsInvitedYet(t *testing.T) {
	e := start(t, true)
	ask := func(id, want string) {
		t.Helper()
		var i api.Invite
		e.admin.must(200, "GET", "/api/servers/"+id+"/invite", nil, &i)
		if i.Wait != want || (i.Address == "") != (want != "") || want != "" && (i.Up || i.Home != "" || i.Checkable || len(i.Steps)+len(i.Ports) > 0) {
			t.Errorf("want %q: %+v", want, i)
		}
	}
	d := e.server(e.admin, "s")
	ask(d.ID, "")
	for _, on := range []bool{true, false} {
		e.admin.must(200, "PATCH", "/api/servers/"+d.ID, api.UpdateServerRequest{Suspended: &on}, nil)
		ask(d.ID, map[bool]string{true: "suspended"}[on])
	}
	e.node.set(d.ID, "installing")
	e.eventually("installing", func() bool { return e.state(d.ID) == "installing" })
	ask(d.ID, "installing")
	e.node.refuseInstall.Store(true)
	var failed api.ServerDetail
	e.admin.must(201, "POST", "/api/servers", generic("broken"), &failed)
	ask(failed.ID, "install_failed")
}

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

// An open port is not enough for Bedrock, and the API says so, not only the page.
func TestInviteToBedrock(t *testing.T) {
	e := start(t, true)
	req := api.CreateServerRequest{Name: "pocket", TemplateID: "minecraft-bedrock", Limits: template.Limits{MemoryMB: 256}, Variables: map[string]string{"EULA": "true"}}
	var d api.ServerDetail
	e.admin.must(201, "POST", "/api/servers", req, &d)
	e.eventually("installed", func() bool { return e.state(d.ID) == "offline" })
	path, at := "/api/servers/"+d.ID, time.Now().UTC()
	router := api.PortStatus{State: "open", ExternalIP: "8.8.4.4"}
	e.node.set(d.ID, "running")
	e.node.emit(nodeapi.Event{Type: "network", NodeNetwork: &api.NodeNetwork{LocalIP: "192.168.1.5", Router: router}})
	e.node.emit(nodeapi.Event{Type: "network", ServerID: d.ID, Network: &nodeapi.ServerNetwork{Router: router, OutsideAt: &at}})
	var i api.Invite
	e.eventually("the way through the router", func() bool {
		i = api.Invite{}
		e.admin.must(200, "GET", path+"/invite", nil, &i)
		return i.Way == "router"
	})
	if i.Reach != "unlikely" || i.Problem != "public_ip" || i.PublicIP != "8.8.4.4" || i.Proof != nil || i.Steps[0] != "public_ip" {
		t.Errorf("%+v", i)
	}

	told := func(ip string) api.Invite {
		t.Helper()
		e.admin.must(200, "PATCH", path, api.UpdateServerRequest{Variables: map[string]string{"PUBLIC_IP": ip}}, nil)
		var i api.Invite
		e.admin.must(200, "GET", path+"/invite", nil, &i)
		return i
	}
	if i := told("8.8.8.8"); i.Problem != "public_ip_changed" || i.PublicIP != "8.8.4.4" {
		t.Errorf("%+v", i)
	}
	if i := told("8.8.4.4"); i.Reach != "proven" || i.Problem != "" {
		t.Errorf("%+v", i)
	}

	on := true
	if err := e.admin.must(409, "PATCH", path, api.UpdateServerRequest{Relay: &on}, nil); !strings.Contains(err.Message, "relay") {
		t.Errorf("%+v", err)
	}
	other := e.server(e.admin, "other")
	e.admin.must(200, "PATCH", "/api/servers/"+other.ID, api.UpdateServerRequest{Relay: &on}, nil)
}

// The address of a tunnel is entered by whoever may change the settings. It is
// shown, and nothing connects to it.
func TestPublicAddressOfAServer(t *testing.T) {
	e := start(t, false)
	var j api.NodeJoin
	e.admin.must(201, "POST", "/api/nodes", api.CreateNodeRequest{Name: "home", PublicHost: "192.168.1.5", PortStart: 23500, PortEnd: 23510}, &j)
	e.connect(j)
	d := e.server(e.admin, "s")
	path := "/api/servers/" + d.ID
	member, _ := e.user("mona", api.Quota{})
	e.admin.must(201, "POST", path+"/members", api.SaveMemberRequest{Login: "mona", Permissions: []string{"settings.read"}}, nil)
	set := func(s string) api.UpdateServerRequest { return api.UpdateServerRequest{PublicAddress: &s} }
	invite := func(c *client) (i api.Invite) {
		t.Helper()
		c.must(200, "GET", path+"/invite", nil, &i)
		return i
	}

	member.must(403, "PATCH", path, set("abc.ply.gg:41234"), nil)
	member2, _ := e.user("mila", api.Quota{})
	e.admin.must(201, "POST", path+"/members", api.SaveMemberRequest{Login: "mila", Permissions: []string{"settings.write"}}, nil)
	for _, bad := range []string{"https://abc.ply.gg", "abc.ply.gg:0", "abc.ply.gg\nmore", "localhost"} {
		if err := member2.must(400, "PATCH", path, set(bad), nil); err.Fields["public_address"] == "" {
			t.Errorf("%q: %+v", bad, err)
		}
	}

	// A listener that would notice the panel: names and addresses typed here are never tried.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var knocked atomic.Bool
	go func() {
		if c, err := ln.Accept(); err == nil {
			knocked.Store(true)
			c.Close()
		}
	}()
	member2.must(200, "PATCH", path, set(fmt.Sprint("localtest.me:", ln.Addr().(*net.TCPAddr).Port)), nil)
	e.node.set(d.ID, "running")
	e.eventually("running", func() bool { return e.state(d.ID) == "running" })
	if i := invite(member2); i.Checkable || i.Way != "custom" {
		t.Errorf("%+v", i)
	}
	member2.must(409, "POST", path+"/invite/check", nil, nil)
	if knocked.Load() {
		t.Error("the panel connected to an address that somebody typed")
	}

	var got api.ServerDetail
	member2.must(200, "PATCH", path, set(" ABC.ply.gg:41234 "), &got)
	if got.PublicAddress != "abc.ply.gg:41234" || got.Address != "abc.ply.gg:41234" {
		t.Errorf("%q, %q", got.PublicAddress, got.Address)
	}
	// People without rights on the settings read it, and everybody still learns the one at home.
	if i := invite(member); i.Address != "abc.ply.gg:41234" || i.Reach != "unverified" || i.Proof != nil || i.Home != fmt.Sprint("192.168.1.5:", d.Ports[0].Port) || i.LocalIP != "" {
		t.Errorf("%+v", i)
	}
	at := time.Now().UTC()
	e.node.emit(nodeapi.Event{Type: "network", ServerID: d.ID, Network: &nodeapi.ServerNetwork{OutsideAt: &at}})
	time.Sleep(50 * time.Millisecond)
	if i := invite(e.admin); i.Reach != "unverified" || i.Proof != nil {
		t.Errorf("somebody who came straight proves the tunnel: %+v", i)
	}

	// It was entered for players, so strangers on the public page may see it.
	slug := api.PublicStatusSettings{Slug: "our-world"}
	e.admin.must(200, "PATCH", path, api.UpdateServerRequest{PublicStatus: &slug}, nil)
	var public api.PublicStatus
	e.client().must(200, "GET", "/api/public/status/our-world", nil, &public)
	if public.Address != "abc.ply.gg:41234" {
		t.Errorf("strangers see %s", public.Address)
	}

	// Without a port it follows that of the server.
	member2.must(200, "PATCH", path, set("play.example.com"), nil)
	e.admin.must(200, "PATCH", path, api.UpdateServerRequest{Ports: map[string]int{"game": 23507}}, &got)
	if got.Address != "play.example.com:23507" {
		t.Error(got.Address)
	}
	var log api.Page[api.Activity]
	e.admin.must(200, "GET", path+"/activity", nil, &log)
	if !slices.ContainsFunc(log.Items, func(a api.Activity) bool {
		changed, _ := a.Data["changed"].([]any)
		return a.Event == "server.settings" && a.ActorName == "mila" && slices.Contains(changed, any("public_address"))
	}) {
		t.Errorf("%+v", log.Items)
	}
	member2.must(200, "PATCH", path, set(""), &got)
	if got.PublicAddress != "" || got.Address != "192.168.1.5:23507" {
		t.Errorf("%q, %q", got.PublicAddress, got.Address)
	}
}

// The relay goes on publishing a server that has another address, and the API says so until an admin stops it.
func TestPublicAddressBesideTheRelay(t *testing.T) {
	e := start(t, true)
	d := e.server(e.admin, "s")
	path, on, off, own := "/api/servers/"+d.ID, true, false, "abc.ply.gg:41234"
	invite := func() (i api.Invite) { e.admin.must(200, "GET", path+"/invite", nil, &i); return i }
	e.admin.must(200, "PATCH", path, api.UpdateServerRequest{Relay: &on}, nil)
	e.node.emit(nodeapi.Event{Type: "network", ServerID: d.ID, Network: &nodeapi.ServerNetwork{Relay: nodeapi.RelayPort{State: "open", Host: "vps.example.com", Port: 30001}}})
	e.eventually("the relay", func() bool { return invite().Address == "vps.example.com:30001" })
	if i := invite(); i.Way != "relay" || !i.Relay || i.BesideRelay != nil {
		t.Errorf("%+v", i)
	}
	e.admin.must(200, "PATCH", path, api.UpdateServerRequest{PublicAddress: &own}, nil)
	if i := invite(); i.Way != "custom" || i.Address != own || !i.Relay || i.BesideRelay == nil || i.BesideRelay.Address != "vps.example.com:30001" {
		t.Errorf("%+v, relay %+v", i, i.BesideRelay)
	}
	if !e.node.spec(d.ID).Relay {
		t.Error("the relay was turned off without anybody asking for it")
	}
	e.admin.must(200, "PATCH", path, api.UpdateServerRequest{Relay: &off}, nil)
	if i := invite(); i.Way != "custom" || i.Relay || i.BesideRelay != nil || e.node.spec(d.ID).Relay {
		t.Errorf("%+v", i)
	}
}

// Whether only listed players may join is the game's word, not that of the setting.
func TestInviteSaysWhoMayJoin(t *testing.T) {
	e := start(t, true)
	paper, plain := e.paper(e.admin, "Survival"), e.server(e.admin, "Plain")
	on := api.UpdateServerRequest{Variables: map[string]string{"WHITELIST": "true"}}
	e.admin.must(200, "PATCH", "/api/servers/"+paper.ID, on, nil)
	for said, want := range map[string]string{"": "", "on": "on", "off": "off", "maybe <b>": ""} {
		e.node.mu.Lock()
		e.node.allow = said
		e.node.mu.Unlock()
		var i, other api.Invite
		e.admin.must(200, "GET", "/api/servers/"+paper.ID+"/invite", nil, &i)
		e.admin.must(200, "GET", "/api/servers/"+plain.ID+"/invite", nil, &other)
		if i.AllowList != want || other.AllowList != "" {
			t.Errorf("%q: %q, and for another game %q", said, i.AllowList, other.AllowList)
		}
	}
}
