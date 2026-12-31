package servers

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

func TestJudge(t *testing.T) {
	now := time.Now()
	ago := func(d time.Duration) *time.Time { at := now.Add(-d); return &at }
	router := func(state, ip string) nodeapi.ServerNetwork {
		return nodeapi.ServerNetwork{Router: api.PortStatus{State: state, ExternalIP: ip}}
	}
	at := func(state, host string, port int, more func(*nodeapi.RelayPort)) nodeapi.ServerNetwork {
		r := nodeapi.RelayPort{State: state, Host: host, Port: port}
		if more != nil {
			more(&r)
		}
		return nodeapi.ServerNetwork{Relay: r}
	}
	seen := func(n nodeapi.ServerNetwork, at *time.Time) nodeapi.ServerNetwork { n.OutsideAt = at; return n }
	tried := func(address string, ok bool, d time.Duration) check { return check{address, ok, now.Add(-d)} }
	for name, c := range map[string]struct {
		f                       facts
		address, way, reach, by string // by: the problem or the kind of proof
		first                   string // step
	}{
		"nothing done yet":              {facts{host: "192.168.1.5"}, "192.168.1.5:25565", "local", "unlikely", "lan", "open_ports"},
		"a cloud machine's own address": {facts{host: "10.0.0.5"}, "10.0.0.5:25565", "local", "unlikely", "lan", "open_ports"},
		"a name of the home network":    {facts{host: "nas.local"}, "nas.local:25565", "local", "unlikely", "lan", "open_ports"},
		"the router does it":            {facts{host: "192.168.1.5", openPorts: true, net: router("open", "8.8.4.4")}, "8.8.4.4:25565", "router", "unverified", "", "friend"},
		"still looking":                 {facts{host: "192.168.1.5", openPorts: true, net: router("searching", "")}, "192.168.1.5:25565", "local", "unverified", "searching", ""},
		"open but without an address":   {facts{host: "192.168.1.5", openPorts: true, net: router("open", "")}, "192.168.1.5:25565", "local", "unverified", "searching", ""},
		"shared by the provider":        {facts{host: "192.168.1.5", openPorts: true, net: router("cgnat", "100.70.1.1")}, "192.168.1.5:25565", "local", "unlikely", "cgnat", "provider"},
		"two routers":                   {facts{host: "192.168.1.5", openPorts: true, net: router("double_nat", "192.168.0.2")}, "192.168.1.5:25565", "local", "unlikely", "double_nat", "forward"},
		"no UPnP":                       {facts{host: "192.168.1.5", openPorts: true, net: router("none", "")}, "192.168.1.5:25565", "local", "unlikely", "none", "router"},
		"taken by the TV":               {facts{host: "192.168.1.5", openPorts: true, net: router("conflict", "8.8.4.4")}, "192.168.1.5:25565", "local", "unlikely", "conflict", "port"},
		"a public host":                 {facts{host: "play.example.com"}, "play.example.com:25565", "direct", "unverified", "", "friend"},
		"by hand, although UPnP is off": {facts{host: "8.8.4.4", openPorts: true, net: router("none", "")}, "8.8.4.4:25565", "direct", "unverified", "none", "friend"},
		"yesterday's address":           {facts{host: "8.8.8.8", openPorts: true, net: router("open", "8.8.4.4")}, "8.8.4.4:25565", "router", "unverified", "", "friend"},
		"a name stays a name":           {facts{host: "home.example.com", openPorts: true, net: router("open", "8.8.4.4")}, "home.example.com:25565", "direct", "unverified", "", "friend"},
		"public by itself":              {facts{host: "myvps", openPorts: true, net: router("direct", "8.8.4.4")}, "8.8.4.4:25565", "direct", "unverified", "", "friend"},

		"somebody joined":            {facts{host: "192.168.1.5", openPorts: true, net: seen(router("open", "8.8.4.4"), ago(time.Hour))}, "8.8.4.4:25565", "router", "proven", "joined", ""},
		"somebody joined last week":  {facts{host: "8.8.4.4", net: seen(router("", ""), ago(170*time.Hour))}, "8.8.4.4:25565", "direct", "unverified", "", "friend"},
		"joined, address unknown":    {facts{host: "192.168.1.5", net: seen(router("", ""), ago(time.Hour))}, "192.168.1.5:25565", "local", "unlikely", "no_address", "host"},
		"the panel got through":      {facts{host: "8.8.4.4", check: tried("8.8.4.4:25565", true, time.Minute)}, "8.8.4.4:25565", "direct", "proven", "checked", ""},
		"the panel did not":          {facts{host: "8.8.4.4", check: tried("8.8.4.4:25565", false, time.Minute)}, "8.8.4.4:25565", "direct", "unlikely", "closed", "firewall"},
		"tried another address":      {facts{host: "8.8.4.4", check: tried("8.8.8.8:25565", true, time.Minute)}, "8.8.4.4:25565", "direct", "unverified", "", "friend"},
		"closed after somebody left": {facts{host: "8.8.4.4", net: seen(router("", ""), ago(time.Hour)), check: tried("8.8.4.4:25565", false, time.Minute)}, "8.8.4.4:25565", "direct", "unlikely", "closed", "firewall"},
		"joined after a failed try":  {facts{host: "8.8.4.4", net: seen(router("", ""), ago(time.Minute)), check: tried("8.8.4.4:25565", false, time.Hour)}, "8.8.4.4:25565", "direct", "proven", "joined", ""},

		"shared, but there is a relay":   {facts{host: "192.168.1.5", relays: true, openPorts: true, net: router("cgnat", "100.70.1.1")}, "192.168.1.5:25565", "local", "unlikely", "cgnat", "relay"},
		"nothing done, a relay is there": {facts{host: "192.168.1.5", relays: true}, "192.168.1.5:25565", "local", "unlikely", "lan", "open_ports"},
		"through a relay":                {facts{host: "192.168.1.5", relay: true, net: at("open", "vps.example.com", 30001, func(r *nodeapi.RelayPort) { r.OutsideAt = ago(time.Hour) })}, "vps.example.com:30001", "relay", "proven", "joined", ""},
		"the node got through itself":    {facts{host: "192.168.1.5", relay: true, net: at("open", "vps.example.com", 30001, func(r *nodeapi.RelayPort) { r.OutsideAt, r.Tried = ago(time.Minute), true })}, "vps.example.com:30001", "relay", "proven", "checked", ""},
		"nobody came yet":                {facts{host: "192.168.1.5", relay: true, net: at("open", "vps.example.com", 30001, nil)}, "vps.example.com:30001", "relay", "unverified", "relay_connecting", ""},
		"its firewall is closed":         {facts{host: "192.168.1.5", relay: true, net: at("open", "vps.example.com", 30001, func(r *nodeapi.RelayPort) { r.Closed = true })}, "vps.example.com:30001", "relay", "unlikely", "relay_closed", "relay_firewall"},
		"a relay in the living room":     {facts{host: "192.168.1.5", relay: true, net: at("open", "192.168.1.9", 30001, func(r *nodeapi.RelayPort) { r.OutsideAt = ago(time.Hour) })}, "192.168.1.9:30001", "relay", "unlikely", "relay_lan", "relay_look"},
		"the relay is gone":              {facts{host: "192.168.1.5", relay: true, net: at("down", "vps.example.com", 30001, func(r *nodeapi.RelayPort) { r.OutsideAt = ago(time.Hour) })}, "vps.example.com:30001", "relay", "unlikely", "relay_down", "relay_look"},
		"there never was one":            {facts{host: "192.168.1.5", relay: true, net: at("missing", "", 0, nil)}, "192.168.1.5:25565", "relay", "unlikely", "relay_missing", "relay_look"},
	} {
		c.f.port, c.f.now = 25565, now
		v := judge(c.f)
		by, first := v.problem, ""
		if v.proof != nil {
			by = v.proof.Kind
		}
		if len(v.steps) > 0 {
			first = v.steps[0]
		}
		if got, want := []string{v.address(), v.way, v.reach, by, first}, []string{c.address, c.way, c.reach, c.by, c.first}; !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
		if (v.reach == "proven") != (v.proof != nil) {
			t.Errorf("%s: %s with proof %v", name, v.reach, v.proof)
		}
	}
}

func TestOutside(t *testing.T) {
	for _, c := range []struct {
		from, local, own string
		want             bool
	}{
		{"8.8.4.4", "192.168.1.5", "9.9.9.9", true},
		{"8.8.4.4", "192.168.1.5", "172.31.7.7", true},     // a cloud that hides the public address
		{"8.8.4.4", "192.168.1.5", "192.168.1.9", false},   // both at home, seen through the router
		{"8.8.4.4", "192.168.1.5", "8.8.4.4", false},       // the same machine
		{"192.168.1.5", "192.168.1.5", "9.9.9.9", false},   // over a VPN
		{"100.99.1.1", "192.168.1.5", "100.98.1.1", false}, // over Tailscale
		{"8.8.4.4", "", "172.31.7.7", false},               // the node does not say
		{"", "192.168.1.5", "9.9.9.9", false},              // the local node
	} {
		addr := func(s string) netip.Addr { a, _ := netip.ParseAddr(s); return a }
		if got := outside(addr(c.from), addr(c.local), addr(c.own)); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}
