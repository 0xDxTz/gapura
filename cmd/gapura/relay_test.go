//go:build linux

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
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

// Three machines: a panel, a node at home, and a relay that knows neither.
func TestStandaloneRelay(t *testing.T) {
	w := newWorld(t)
	dir := filepath.Join(w.dir, "relay")
	run := func() {
		go io.Copy(io.Discard, w.spawn("relay", "relay", "--data", dir, "--listen", "127.0.0.1:22080", "--public-host", "127.0.0.1", "--ports", "22081-22089"))
		w.eventually("the relay answers", func() bool {
			c, err := net.Dial("tcp", "127.0.0.1:22080")
			if err == nil {
				c.Close()
			}
			return err == nil
		})
	}
	command := func(args ...string) string {
		out, err := io.ReadAll(w.spawn("command", append([]string{"relay", args[0], "--data", dir}, args[1:]...)...))
		if err != nil {
			t.Fatal(err)
		}
		w.procs["command"].Wait()
		return string(out)
	}
	run()
	defer w.kill("relay")
	code := regexp.MustCompile(`gpr_\S+`).FindString(command("add", "home"))
	other := regexp.MustCompile(`gpr_\S+`).FindString(command("add", "other"))
	if code == "" || code == other || !strings.Contains(command("list"), "home") {
		t.Fatalf("codes %q %q", code, other)
	}
	for _, name := range []string{"tokens.json", "key.pem"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		info, err2 := os.Stat(filepath.Join(dir, name))
		if err != nil || err2 != nil || info.Mode().Perm() != 0o600 || bytes.Contains(b, []byte(code[:20])) {
			t.Errorf("%s: %v %v", name, info, err)
		}
	}

	g := w.create("world", "a")
	start, on := echoGame, true
	w.must(200, "PATCH", g.path(), api.UpdateServerRequest{Start: &start, Relay: &on}, nil)
	g.power("start", "running")
	invite := func() (i api.Invite) { w.must(200, "GET", g.path()+"/invite", nil, &i); return i }
	w.eventually("nothing to use", func() bool { return invite().Problem == "relay_disabled" })
	use := func(code string) {
		w.must(200, "PATCH", "/api/nodes/"+w.nodeIDs["a"], api.UpdateNodeRequest{RelayCode: &code}, nil)
	}
	use(code)
	w.eventually("a port on the relay", func() bool { return strings.HasPrefix(invite().Address, "127.0.0.1:2208") })
	address := invite().Address
	works := func() bool { return ask("tcp", address, "hi") == "echo hi" && ask("udp", address, "hi") == "echo hi" }
	w.eventually("players get through", works)
	var n api.Node
	w.eventually("the page of the node", func() bool {
		w.must(200, "GET", "/api/nodes/"+w.nodeIDs["a"], nil, &n)
		return n.Network != nil && n.Network.Relay == "open" && n.RelayAddress == "127.0.0.1:22080"
	})

	// The panel is not needed for playing.
	w.kill("panel")
	if !works() {
		t.Error("players need the panel")
	}
	w.startPanel()

	w.kill("relay") // without a word
	w.eventually("the panel says so", func() bool { return invite().Problem == "relay_down" })
	if invite().Address != address {
		t.Error("the address changed because the relay was away")
	}
	run()
	began := time.Now()
	w.eventually("players get through again", works)
	t.Logf("back %v after the relay", time.Since(began).Round(100*time.Millisecond))

	// Revoked: at once, and for one home only.
	command("revoke", "home")
	w.eventually("closed", func() bool { return ask("tcp", address, "hi") == "" })
	w.eventually("the reason", func() bool { return invite().Problem == "relay_token" })
	use(other)
	w.eventually("the other code works", func() bool { i := invite(); return i.Address != address && ask("tcp", i.Address, "hi") == "echo hi" })

	// Somebody else answers in place of the relay.
	w.kill("relay")
	if err := os.Remove(filepath.Join(dir, "key.pem")); err != nil {
		t.Fatal(err)
	}
	run()
	w.eventually("refused", func() bool { return invite().Problem == "relay_key" })

	none := ""
	w.must(200, "PATCH", "/api/nodes/"+w.nodeIDs["a"], api.UpdateNodeRequest{RelayCode: &none}, nil)
	w.eventually("back to the panel's", func() bool { return invite().Problem == "relay_disabled" })
	w.must(204, "DELETE", g.path(), nil, nil)
}
