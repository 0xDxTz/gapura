package node

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/netguard"
	"github.com/0xDxTz/gapura/internal/node/driver"
	"github.com/0xDxTz/gapura/internal/node/portmap"
	"github.com/0xDxTz/gapura/internal/node/portmap/igdtest"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/template"
)

// atHome is a node behind a simulated router. Nothing leaves loopback.
func atHome(t *testing.T, dir string, r *igdtest.Router) *harness {
	t.Helper()
	return startWith(t, Options{DataDir: dir, Driver: driver.Process, Router: portmap.Options{SSDP: r.SSDP, SSDPPort: r.SSDP.Port(), PMPPort: r.PMPPort,
		Route: func() (portmap.Route, error) {
			return portmap.Route{Gateway: r.LAN, Local: netip.MustParseAddr("127.0.0.1")}, nil
		}}})
}

// watch keeps the last word about each server's network, as the panel does.
type watch struct {
	mu   sync.Mutex
	node api.NodeNetwork
	last map[string]nodeapi.ServerNetwork
}

func (h *harness) watchNetwork() *watch {
	w := &watch{last: map[string]nodeapi.ServerNetwork{}}
	res, err := http.Get(h.srv.URL + "/v1/events")
	if err != nil {
		h.t.Fatal(err)
	}
	go func() {
		defer res.Body.Close()
		d := json.NewDecoder(res.Body)
		for {
			var e nodeapi.Event
			if d.Decode(&e) != nil {
				return
			}
			w.mu.Lock()
			if e.Network != nil {
				w.last[e.ServerID] = *e.Network
			}
			if e.NodeNetwork != nil {
				w.node = *e.NodeNetwork
			}
			w.mu.Unlock()
		}
	}()
	return w
}

func (w *watch) of(id string) nodeapi.ServerNetwork {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last[id]
}

func (w *watch) waitRouter(t *testing.T, id, want string) {
	t.Helper()
	eventually(t, "router to be "+want, func() bool { return w.of(id).Router.State == want }, func() string { return fmt.Sprintf("%+v", w.of(id)) })
}

func router(t *testing.T) *igdtest.Router {
	t.Helper()
	r, err := igdtest.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

// From switching it on to playing from outside, sleeping and waking included.
func TestRouterFollowsTheServer(t *testing.T) {
	r := router(t)
	dir := t.TempDir()
	h := atHome(t, dir, r)
	id, port := newID("home"), 22430
	sp := javaSpec(t, id, port)
	sp.SleepMinutes = 0
	sp.Ports = append(sp.Ports, api.ServerPort{Name: "rcon", Protocol: "tcp", Port: port + 1}, api.ServerPort{Name: "map", Protocol: "udp", Port: port + 2})
	sp.Template.Ports = append(sp.Template.Ports, template.Port{Name: "rcon", Protocol: "tcp", Default: 2}, template.Port{Name: "map", Protocol: "udp", Default: 3})
	h.create(sp)
	w := h.watchNetwork()
	h.power(id, "start")
	if v := h.waitState(id, running); v.State != running {
		t.Fatal(v)
	}
	time.Sleep(200 * time.Millisecond)
	if calls := r.Calls(); len(calls) > 0 {
		t.Fatalf("the router was asked before the admin allowed it: %v", calls)
	}
	h.must("PUT", "/v1/settings", nodeapi.NodeSettings{OpenPorts: true})
	w.waitRouter(t, id, portmap.Open)
	if got := w.of(id).Router; got.ExternalIP != "8.8.4.4" {
		t.Errorf("%+v", got)
	}
	table := r.Table()
	if _, ok := table[fmt.Sprint("tcp ", port+1)]; ok || len(table) != 2 {
		t.Errorf("only the ports for players may be open: %+v", table)
	}
	status := func() bool { // through the router, as a friend
		c, err := net.DialTimeout("tcp", net.JoinHostPort(r.WAN.String(), fmt.Sprint(port)), time.Second)
		if err != nil {
			return false
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(2 * time.Second))
		c.Write([]byte{1, 0})
		b, _ := bufio.NewReader(c).Peek(20)
		return len(b) == 20
	}
	if !status() {
		t.Error("a friend cannot reach the running server")
	}
	s, _ := h.n.server(id)
	eventually(t, "the version", func() bool { return s.status().GameVersion == "1.21.8" }, func() string { return s.status().GameVersion })

	// A restart of the node is no reason to throw players out.
	h.leave()
	if len(r.Table()) != 2 {
		t.Error("the ports were closed with the node")
	}
	h = atHome(t, dir, r)
	defer func() { h.finish() }()
	w = h.watchNetwork()
	w.waitRouter(t, id, portmap.Open)

	sp.SleepMinutes = 1
	h.must("PUT", "/v1/servers/"+id, sp)
	h.waitState(id, sleeping)
	if len(r.Table()) != 2 {
		t.Errorf("a sleeping server must stay reachable: %+v", r.Table())
	}
	c, err := net.Dial("tcp", net.JoinHostPort(r.WAN.String(), fmt.Sprint(port)))
	if err != nil {
		t.Fatal(err)
	}
	c.Write(loginPackets(772, "friend"))
	io.ReadAll(io.LimitReader(c, 100))
	c.Close()
	if by := h.waitState(id, running).WokenBy; by != "friend" {
		t.Errorf("woken by %q", by)
	}

	h.power(id, "stop")
	h.waitState(id, offline)
	w.waitRouter(t, id, portmap.Off)
	eventually(t, "closed", func() bool { return len(r.Table()) == 0 }, func() string { return fmt.Sprint(r.Table()) })
	h.power(id, "start")
	w.waitRouter(t, id, portmap.Open)
	h.must("PUT", "/v1/settings", nodeapi.NodeSettings{})
	eventually(t, "closed", func() bool { return len(r.Table()) == 0 }, func() string { return fmt.Sprint(r.Table()) })
}

func TestSettingsSurvive(t *testing.T) {
	r := router(t)
	dir := t.TempDir()
	h := atHome(t, dir, r)
	h.must("POST", "/v1/sync", nodeapi.SyncRequest{Settings: &nodeapi.NodeSettings{OpenPorts: true}})
	h.must("POST", "/v1/sync", nodeapi.SyncRequest{}) // an older panel says nothing about it
	h.leave()
	if i, err := os.Stat(h.n.path("settings.json")); err != nil || i.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", i, err)
	}
	h = atHome(t, dir, r)
	defer h.finish()
	if !h.n.settings.OpenPorts {
		t.Error("the node forgot what it is allowed")
	}
	h.must("POST", "/v1/sync", nodeapi.SyncRequest{Settings: &nodeapi.NodeSettings{}})
	if h.n.router.Router().State != portmap.Off {
		eventually(t, "off", func() bool { return h.n.router.Router().State == portmap.Off }, func() string { return "" })
	}
}

func TestSeesWhoComesFromOutside(t *testing.T) {
	h := start(t, t.TempDir(), driver.Process)
	defer h.finish()
	outside := netip.MustParseAddr("127.0.0.9")
	h.n.private = func(a netip.Addr) bool { return a != outside && netguard.IsPrivate(a) }
	id, port := newID("seen"), 22440
	sp := javaSpec(t, id, port)
	sp.SleepMinutes = 0
	h.create(sp)
	h.power(id, "start")
	h.waitState(id, running)
	w := h.watchNetwork()
	from := func(ip string) net.Conn {
		d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(ip)}}
		c, err := d.Dial("tcp", fmt.Sprint("127.0.0.1:", port))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	near := from("127.0.0.1")
	h.n.watchNetwork()
	near.Close()
	time.Sleep(100 * time.Millisecond)
	if at := w.of(id).OutsideAt; at != nil {
		t.Errorf("somebody at home counted as outside: %v", at)
	}
	far := from(outside.String())
	defer far.Close()
	h.n.watchNetwork()
	eventually(t, "the sighting", func() bool { return w.of(id).OutsideAt != nil }, func() string { return "" })
}

func TestParsePeer(t *testing.T) {
	for line, want := range map[string]string{
		"   1: 0100007F:63DD 04040808:C350 01 00000000:00000000 00:00000000 00000000  1000        0 1 1 0 20 4 30 10 -1": "25565 8.8.4.4",
		"   2: 0000000000000000FFFF00000100007F:63DD 0000000000000000FFFF000004040808:C350 01 x":                         "25565 8.8.4.4",
		"   3: 0100007F:63DD 00000000:0000 0A x":                                                                         "", // it listens
		"  sl  local_address rem_address   st":                                                                           "",
		"4: zz:63DD zz:1 01":                                                                                             "",
		"5: 01:63DD 0101:1 01":                                                                                           "",
		"":                                                                                                               "",
	} {
		port, peer, ok := parsePeer(line)
		got := ""
		if ok {
			got = fmt.Sprint(port, " ", peer)
		}
		if got != want {
			t.Errorf("%q gave %q, want %q", strings.TrimSpace(line), got, want)
		}
	}
}
