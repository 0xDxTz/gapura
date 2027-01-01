//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node"
	"github.com/0xDxTz/gapura/internal/node/portmap"
	"github.com/0xDxTz/gapura/internal/node/portmap/igdtest"
	"github.com/0xDxTz/gapura/internal/panel"
	"github.com/0xDxTz/gapura/internal/template"
)

// echoGame answers every line on its port, as a game for these tests.
const echoGame = `exec python3 -uIc '
import os, signal, socketserver, sys, threading
signal.signal(signal.SIGINT, lambda *_: os._exit(0))
class H(socketserver.StreamRequestHandler):
    def handle(self):
        for line in self.rfile: self.wfile.write(b"echo " + line)
class S(socketserver.ThreadingTCPServer): allow_reuse_address = True; daemon_threads = True
class U(socketserver.BaseRequestHandler):
    def handle(self): self.request[1].sendto(b"echo " + self.request[0], self.client_address)
p = int(os.environ["PORT"])
u = socketserver.UDPServer(("0.0.0.0", p), U); threading.Thread(target=u.serve_forever, daemon=True).start()
S(("0.0.0.0", p), H).serve_forever()
'`

// ask sends one line and returns the answer, or "" when nobody answers.
func ask(network, address, line string) string {
	c, err := net.DialTimeout(network, address, 2*time.Second)
	if err != nil {
		return ""
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	io.WriteString(c, line+"\n")
	s, _ := bufio.NewReader(c).ReadString('\n')
	return string(bytes.TrimSpace([]byte(s)))
}

// A panel with its own node at home, behind a simulated router: from the first
// look at the invitation to a friend who plays, and back.
func TestInviteThroughTheRouter(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a game")
	}
	r, err := igdtest.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	dir := t.TempDir()
	log := slog.New(slog.NewTextHandler(t.Output(), nil))
	ctx, cancel := context.WithCancel(context.Background())
	n, err := node.New(node.Options{DataDir: dir, Log: log, Driver: "process", Router: portmap.Options{SSDP: r.SSDP, SSDPPort: r.SSDP.Port(), PMPPort: r.PMPPort,
		Route: func() (portmap.Route, error) {
			return portmap.Route{Gateway: r.LAN, Local: netip.MustParseAddr("127.0.0.1")}, nil
		}}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := panel.New(ctx, panel.Options{DataDir: dir, DetectedHost: "192.168.1.20", LocalNode: n.Handler()})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(p.Handler())
	done := make(chan error, 2)
	go func() { done <- n.Run(ctx) }()
	go func() { done <- p.Run(ctx) }()
	defer func() {
		cancel()
		srv.CloseClientConnections()
		srv.Close()
		for range 2 {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
		n.Close()
		p.Close()
	}()
	jar, _ := cookiejar.New(nil)
	client := http.Client{Jar: jar, Timeout: time.Minute}
	call := func(method, path string, in, out any) int {
		t.Helper()
		b, _ := json.Marshal(in)
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if out != nil {
			if err := json.NewDecoder(res.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
		return res.StatusCode
	}
	eventually := func(what string, ok func() bool) {
		t.Helper()
		for range 400 {
			if ok() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("timed out: ", what)
	}

	call("POST", "/api/setup", api.SetupRequest{Token: p.SetupCode(), Username: "root", Email: "root@example.com", Password: "only for this test"}, nil)
	var nodes []api.Node
	eventually("the node", func() bool { call("GET", "/api/nodes", nil, &nodes); return len(nodes) == 1 && nodes[0].Online })
	var d api.ServerDetail
	if code := call("POST", "/api/servers", api.CreateServerRequest{Name: "World", TemplateID: "generic", Limits: template.Limits{MemoryMB: 128}, Ports: map[string]int{"game": 22091}}, &d); code != 201 {
		t.Fatal(code)
	}
	path := "/api/servers/" + d.ID
	state := func() string { call("GET", path, nil, &d); return d.State }
	eventually("installed", func() bool { return state() == "offline" })
	start := echoGame
	call("PATCH", path, api.UpdateServerRequest{Start: &start}, nil)
	call("POST", path+"/power", api.PowerRequest{Action: "start"}, nil)
	eventually("running", func() bool { return state() == "running" })

	invite := func() (i api.Invite) { call("GET", path+"/invite", nil, &i); return i }
	if i := invite(); i.Address != "192.168.1.20:22091" || i.Reach != "unlikely" || i.Problem != "lan" || i.Steps[0] != "open_ports" {
		t.Errorf("%+v", i)
	}
	// The generic template marks the process running before it binds its sockets.
	eventually("the game answering locally", func() bool {
		return ask("tcp", "127.0.0.1:22091", "hi") == "echo hi" && ask("udp", "127.0.0.1:22091", "hi") == "echo hi"
	})
	outside := igdtest.Outside(22091)
	if got := ask("tcp", outside, "hi"); got != "" || len(r.Calls()) != 0 {
		t.Fatalf("open before anybody allowed it: %q, %v", got, r.Calls())
	}
	on := true
	if code := call("PATCH", "/api/nodes/"+nodes[0].ID, api.UpdateNodeRequest{OpenPorts: &on}, nil); code != 200 {
		t.Fatal(code)
	}
	eventually("the router's address in the invitation", func() bool { return invite().Address == "8.8.4.4:22091" })
	if i := invite(); i.Way != "router" || i.Reach != "unverified" || i.Proof != nil {
		t.Errorf("nobody has tried yet: %+v", i)
	}
	for _, network := range []string{"tcp", "udp"} {
		if got := ask(network, outside, "hi"); got != "echo hi" {
			t.Errorf("a friend over %s heard %q", network, got)
		}
	}
	call("POST", path+"/power", api.PowerRequest{Action: "stop"}, nil)
	eventually("closed after the stop", func() bool { return len(r.Table()) == 0 && ask("tcp", outside, "hi") == "" })

	r.Do(func(r *igdtest.Router) { r.External = "100.80.1.2" }) // the provider moves the customer
	call("POST", path+"/power", api.PowerRequest{Action: "start"}, nil)
	eventually("the bad news", func() bool { return invite().Problem == "cgnat" })
	if i := invite(); i.Reach != "unlikely" || i.Address != "192.168.1.20:22091" || len(r.Table()) != 0 {
		t.Errorf("%+v %v", i, r.Table())
	}
	if code := call("DELETE", path, nil, nil); code != 204 {
		t.Error(fmt.Sprint("delete: ", code))
	}
}
