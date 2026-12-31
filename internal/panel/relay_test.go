package panel

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"testing"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/relay"
	"github.com/0xDxTz/gapura/internal/tunnel"
)

// A node in the wrong hands has its token and a link. It still gets no port that
// an admin did not give to one of its own servers.
func TestRelayPublishesOnlyWhatAnAdminAllowed(t *testing.T) {
	e := start(t, false)
	var j api.NodeJoin
	e.admin.must(201, "POST", "/api/nodes", api.CreateNodeRequest{Name: "home", PublicHost: "192.168.1.5", PortStart: 23500, PortEnd: 23510}, &j)
	e.connect(j)
	mine, quiet := e.server(e.admin, "mine"), e.server(e.admin, "quiet")

	member, _ := e.user("mona", api.Quota{Servers: 1})
	member.must(403, "GET", "/api/relay", nil, nil)
	member.must(403, "PUT", "/api/relay", api.Relay{Enabled: true}, nil)
	e.admin.must(201, "POST", "/api/servers/"+mine.ID+"/members", api.SaveMemberRequest{Login: "mona", Permissions: []string{"settings.read", "settings.write"}}, nil)
	on, off := true, false
	member.must(403, "PATCH", "/api/servers/"+mine.ID, api.UpdateServerRequest{Relay: &on}, nil)
	member.must(200, "PATCH", "/api/servers/"+mine.ID, api.UpdateServerRequest{AutoStart: &off}, nil)

	var set api.Relay
	e.admin.must(200, "GET", "/api/relay", nil, &set)
	if set.Enabled {
		t.Error("on without being asked")
	}
	set = api.Relay{Enabled: true, Host: "vps.example.com", PortStart: 23520, PortEnd: 23529}
	e.admin.must(200, "PUT", "/api/relay", set, nil)
	var d api.ServerDetail
	e.admin.must(200, "PATCH", "/api/servers/"+mine.ID, api.UpdateServerRequest{Relay: &on}, &d)
	if !d.Relay || !e.node.spec(mine.ID).Relay || e.node.spec(quiet.ID).Relay {
		t.Error("the node was not told, or too much")
	}

	home := relay.NewHome(relay.HomeOptions{Log: slog.New(slog.DiscardHandler), Dial: func(context.Context, string, string, netip.AddrPort) (net.Conn, error) {
		a, b := net.Pipe()
		go func() { io.WriteString(b, "hello"); b.Close() }()
		return a, nil
	}})
	port := mine.Ports[0]
	offer := func(id string, port int, protocol string) relay.Offer {
		return relay.Offer{ID: id, Protocol: protocol, Port: port}
	}
	good := offer(mine.ID+"/game", port.Port, port.Protocol)
	bad := []relay.Offer{
		offer(quiet.ID+"/game", quiet.Ports[0].Port, quiet.Ports[0].Protocol), // of a server that should not be public
		offer(mine.ID+"/ssh", 22, "tcp"),
		offer("somebody/game", port.Port, "tcp"),
	}
	home.Offer("x", append([]relay.Offer{good}, bad...))
	home.Offer("y", []relay.Offer{offer(mine.ID+"/game2", port.Port, port.Protocol)})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		tunnel.Run(ctx, tunnel.Options{Panel: e.srv.URL, Path: relay.PanelPath, Many: true, Token: j.Token, Handler: home.Handler(), Log: slog.New(slog.DiscardHandler)})
	}()
	defer func() { cancel(); <-done }()
	e.eventually("a public port", func() bool { return home.Status().Ports[good.ID].Port != 0 })
	s := home.Status()
	if s.Host != "vps.example.com" || s.Ports[good.ID].Port < 23520 || s.Ports[good.ID].Port > 23529 {
		t.Errorf("%+v", s)
	}
	for id, a := range s.Ports {
		if id != good.ID && (a.Port != 0 || a.Error != "denied") {
			t.Errorf("%s: %+v", id, a)
		}
	}
	heard := func() string {
		c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", "23520"))
		if err != nil {
			return ""
		}
		defer c.Close()
		b, _ := io.ReadAll(c)
		return string(b)
	}
	// Not the same as hearing nothing, which somebody who asks too often gets too.
	closed := func() bool {
		c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", "23520"))
		if err == nil {
			c.Close()
		}
		return err != nil
	}
	if got := heard(); got != "hello" {
		t.Errorf("a player heard %q", got)
	}

	// The node does not withdraw it, but the panel does not ask.
	for name, change := range map[string]func(){
		"suspended": func() {
			e.admin.must(200, "PATCH", "/api/servers/"+mine.ID, api.UpdateServerRequest{Suspended: &on}, nil)
		},
		"given a relay of its own": func() {
			code := relay.Code{Host: "other.example.com", Port: 8421, Pin: make([]byte, 32)}
			code.Token, _ = relay.NewToken()
			text := code.String()
			e.admin.must(200, "PATCH", "/api/nodes/"+j.Node.ID, api.UpdateNodeRequest{RelayCode: &text}, nil)
		},
		"turned off": func() { e.admin.must(200, "PATCH", "/api/servers/"+mine.ID, api.UpdateServerRequest{Relay: &off}, nil) },
	} {
		none := ""
		e.admin.must(200, "PATCH", "/api/nodes/"+j.Node.ID, api.UpdateNodeRequest{RelayCode: &none}, nil)
		e.admin.must(200, "PATCH", "/api/servers/"+mine.ID, api.UpdateServerRequest{Relay: &on, Suspended: &off}, nil)
		e.eventually("open", func() bool { return heard() == "hello" })
		change()
		e.eventually(name, closed)
	}
	none := ""
	e.admin.must(200, "PATCH", "/api/nodes/"+j.Node.ID, api.UpdateNodeRequest{RelayCode: &none}, nil)
	e.admin.must(200, "PATCH", "/api/servers/"+mine.ID, api.UpdateServerRequest{Relay: &on, Suspended: &off}, nil)
	e.eventually("open", func() bool { return heard() == "hello" })

	// A replaced token ends the link at once, and it does not come back.
	e.admin.must(200, "POST", "/api/nodes/"+j.Node.ID+"/token", nil, nil)
	e.eventually("closed with its token", closed)
}

func TestRelayLeavesTheLocalNodeItsPorts(t *testing.T) {
	e := start(t, true)
	err := e.admin.must(400, "PUT", "/api/relay", api.Relay{Enabled: true, Host: "vps.example.com", PortStart: 28000, PortEnd: 28600}, nil)
	if !strings.Contains(err.Fields["port_start"], "25565 to 28564") {
		t.Errorf("%+v", err)
	}
	for _, bad := range []api.Relay{{Host: "x y", PortStart: 30000, PortEnd: 30001}, {Host: "a.example", PortStart: 80, PortEnd: 90}, {Host: "a.example", PortStart: 30000, PortEnd: 29999},
		{Host: "a.example", PortStart: 30000, PortEnd: 40000}, {Host: "a.example", PortStart: 30000, PortEnd: 30001, Mbit: -1}} {
		e.admin.must(400, "PUT", "/api/relay", bad, nil)
	}

	// The code of a node's own relay is a secret: it is never shown again.
	var nodes []api.Node
	e.admin.must(200, "GET", "/api/nodes", nil, &nodes)
	code := relay.Code{Host: "vps.example.com", Port: 8421, Pin: make([]byte, 32)}
	code.Token, _ = relay.NewToken()
	text, junk := code.String(), "gpr_x@y:1"
	e.admin.must(400, "PATCH", "/api/nodes/"+nodes[0].ID, api.UpdateNodeRequest{RelayCode: &junk}, nil)
	res := e.admin.send("PATCH", "/api/nodes/"+nodes[0].ID, api.UpdateNodeRequest{RelayCode: &text})
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || strings.Contains(string(b), code.Token) || !strings.Contains(string(b), `"relay_address":"vps.example.com:8421"`) {
		t.Errorf("%d %s", res.StatusCode, b)
	}
	e.node.mu.Lock()
	got := e.node.settings[len(e.node.settings)-1]
	e.node.mu.Unlock()
	if got.RelayCode != text {
		t.Error("the node did not get the code")
	}
	var saved string
	if err := e.p.st.R.QueryRow("SELECT relay_code FROM nodes").Scan(&saved); err != nil || saved == "" || strings.Contains(saved, code.Token) {
		t.Errorf("in the database: %q %v", saved, err)
	}
	none := ""
	e.admin.must(200, "PATCH", "/api/nodes/"+nodes[0].ID, api.UpdateNodeRequest{RelayCode: &none}, &nodes[0])
	if nodes[0].RelayAddress != "" {
		t.Errorf("%+v", nodes[0])
	}
}
