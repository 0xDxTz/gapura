package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
)

// The panel and a node are processes of their own; a player only knows the
// panel's machine.
func TestPanelAsRelay(t *testing.T) {
	w := newWorld(t)
	g := w.create("world", "a")
	start, on := echoGame, true
	w.must(200, "PATCH", g.path(), api.UpdateServerRequest{Start: &start}, nil)
	g.power("start", "running")
	d := g.get()
	port := d.Ports[0].Port

	// Off: nothing listens, whatever a node says.
	w.must(200, "PATCH", g.path(), api.UpdateServerRequest{Relay: &on}, nil)
	invite := func() (i api.Invite) { w.must(200, "GET", g.path()+"/invite", nil, &i); return i }
	w.eventually("the relay is off", func() bool { i := invite(); return i.Problem == "relay_disabled" && !i.RelayReady })
	time.Sleep(8 * time.Second) // by now the node tries less and less often
	w.must(400, "PUT", "/api/relay", api.Relay{Enabled: true, Host: "not a host", PortStart: 80, PortEnd: 90}, nil)
	w.must(200, "PUT", "/api/relay", api.Relay{Enabled: true, Host: "127.0.0.1", PortStart: 22070, PortEnd: 22079, Mbit: 500}, nil)
	began := time.Now()
	w.eventually("a public port", func() bool { return strings.HasPrefix(invite().Address, "127.0.0.1:2207") })
	t.Logf("open %v after the relay was turned on", time.Since(began).Round(100*time.Millisecond))
	i := invite()
	if i.Way != "relay" || i.Reach == "proven" || !i.RelayReady || i.Address == fmt.Sprint("127.0.0.1:", port) {
		t.Errorf("%+v", i) // on one machine nobody comes from outside
	}
	for _, network := range []string{"tcp", "udp"} {
		if got := ask(network, i.Address, "hi"); got != "echo hi" {
			t.Errorf("%s: %q", network, got)
		}
	}
	var list []api.Server
	w.must(200, "GET", "/api/servers", nil, &list)
	if list[0].Address != i.Address {
		t.Errorf("the list says %s", list[0].Address)
	}

	// The link breaks: first the node dies, then it freezes. Friends keep the address.
	w.kill("a")
	w.eventually("closed while the node is away", func() bool { return ask("tcp", i.Address, "hi") == "" })
	w.startNode("a")
	began = time.Now()
	w.eventually("back", func() bool { return ask("tcp", i.Address, "hi") == "echo hi" })
	t.Logf("back %v after the node", time.Since(began).Round(100*time.Millisecond))
	if again := invite().Address; again != i.Address {
		t.Errorf("friends know %s, now it is %s", i.Address, again)
	}
	w.kill("panel")
	w.startPanel()
	began = time.Now()
	w.eventually("back after a restart of the panel", func() bool { return ask("udp", i.Address, "hi") == "echo hi" })
	t.Logf("back %v after the panel", time.Since(began).Round(100*time.Millisecond))

	// A connection that is in use ends when an admin says so.
	c, err := net.Dial("tcp", i.Address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io.WriteString(c, "hi\n")
	r := bufio.NewReader(c)
	if s, _ := r.ReadString('\n'); s != "echo hi\n" {
		t.Errorf("%q", s)
	}
	off := false
	w.must(200, "PATCH", g.path(), api.UpdateServerRequest{Relay: &off}, nil)
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := r.ReadByte(); err == nil || strings.Contains(err.Error(), "timeout") {
		t.Errorf("still connected: %v", err)
	}
	w.eventually("closed", func() bool { return ask("tcp", i.Address, "hi") == "" })
	w.must(200, "PATCH", g.path(), api.UpdateServerRequest{Relay: &on}, nil)
	w.eventually("open", func() bool { return ask("tcp", i.Address, "hi") == "echo hi" })
	w.must(200, "PUT", "/api/relay", api.Relay{Host: "127.0.0.1", PortStart: 22070, PortEnd: 22079}, nil)
	w.eventually("closed with the relay", func() bool { return ask("tcp", i.Address, "hi") == "" })

	// Nobody gets a link without a token.
	for _, token := range []string{"", "gpn_wrong"} {
		req, _ := http.NewRequest("GET", "http://"+panelAddr+"/api/node/relay", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.Body.Close(); res.StatusCode != 401 {
			t.Errorf("token %q: %d", token, res.StatusCode)
		}
	}
	w.signal("a", syscall.SIGCONT)
	w.must(204, "DELETE", g.path(), nil, nil)
}
