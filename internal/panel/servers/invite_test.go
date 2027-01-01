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

		"shared, but there is a relay":     {facts{host: "192.168.1.5", relays: true, openPorts: true, net: router("cgnat", "100.70.1.1")}, "192.168.1.5:25565", "local", "unlikely", "cgnat", "relay"},
		"nothing done, a relay is there":   {facts{host: "192.168.1.5", relays: true}, "192.168.1.5:25565", "local", "unlikely", "lan", "open_ports"},
		"through a relay":                  {facts{host: "192.168.1.5", relay: true, net: at("open", "vps.example.com", 30001, func(r *nodeapi.RelayPort) { r.OutsideAt = ago(time.Hour) })}, "vps.example.com:30001", "relay", "proven", "joined", ""},
		"the node got through itself":      {facts{host: "192.168.1.5", relay: true, net: at("open", "vps.example.com", 30001, func(r *nodeapi.RelayPort) { r.OutsideAt, r.Tried = ago(time.Minute), true })}, "vps.example.com:30001", "relay", "proven", "checked", ""},
		"nobody came yet":                  {facts{host: "192.168.1.5", relay: true, net: at("open", "vps.example.com", 30001, nil)}, "vps.example.com:30001", "relay", "unverified", "relay_connecting", ""},
		"its firewall is closed":           {facts{host: "192.168.1.5", relay: true, net: at("open", "vps.example.com", 30001, func(r *nodeapi.RelayPort) { r.Closed = true })}, "vps.example.com:30001", "relay", "unlikely", "relay_closed", "relay_firewall"},
		"a relay in the living room":       {facts{host: "192.168.1.5", relay: true, net: at("open", "192.168.1.9", 30001, func(r *nodeapi.RelayPort) { r.OutsideAt = ago(time.Hour) })}, "192.168.1.9:30001", "relay", "unlikely", "relay_lan", "relay_look"},
		"the relay is gone":                {facts{host: "192.168.1.5", relay: true, net: at("down", "vps.example.com", 30001, func(r *nodeapi.RelayPort) { r.OutsideAt = ago(time.Hour) })}, "vps.example.com:30001", "relay", "unlikely", "relay_down", "relay_look"},
		"a tunnel":                         {facts{host: "192.168.1.5", custom: "abc.ply.gg:41234", openPorts: true, net: router("cgnat", "100.70.1.1")}, "abc.ply.gg:41234", "custom", "unverified", "", "custom_try"},
		"a name for the router's address":  {facts{host: "192.168.1.5", custom: "play.example.com", openPorts: true, net: router("open", "8.8.4.4")}, "play.example.com:25565", "custom", "unverified", "", "custom_try"},
		"over IPv6":                        {facts{host: "192.168.1.5", custom: "[2001:4860::1]:30001"}, "[2001:4860::1]:30001", "custom", "unverified", "", "custom_try"},
		"it wins over the relay":           {facts{host: "192.168.1.5", custom: "abc.ply.gg:41234", relay: true, net: at("open", "vps.example.com", 30001, func(r *nodeapi.RelayPort) { r.OutsideAt = ago(time.Hour) })}, "abc.ply.gg:41234", "custom", "unverified", "", "custom_try"},
		"somebody came another way":        {facts{host: "8.8.4.4", custom: "abc.ply.gg:41234", net: seen(router("", ""), ago(time.Minute))}, "abc.ply.gg:41234", "custom", "unverified", "", "custom_try"},
		"another port of the same address": {facts{host: "8.8.4.4", custom: "8.8.4.4:30001", net: seen(router("", ""), ago(time.Minute))}, "8.8.4.4:30001", "custom", "unverified", "", "custom_try"},
		"a check of it proves nothing":     {facts{host: "8.8.4.4", custom: "abc.ply.gg:41234", check: tried("abc.ply.gg:41234", true, time.Minute)}, "abc.ply.gg:41234", "custom", "unverified", "", "custom_try"},
		"exactly what was found anyway":    {facts{host: "192.168.1.5", custom: "8.8.4.4", openPorts: true, net: seen(router("open", "8.8.4.4"), ago(time.Hour))}, "8.8.4.4:25565", "router", "proven", "joined", ""},
		"the address at home, entered":     {facts{host: "192.168.1.5", custom: "192.168.1.5:25565"}, "192.168.1.5:25565", "local", "unlikely", "lan", "open_ports"},
		"a VPN with friends":               {facts{host: "192.168.1.5", custom: "100.101.102.103"}, "100.101.102.103:25565", "custom", "unverified", "custom_private", "custom_try"},
		"broken in the database":           {facts{host: "192.168.1.5", custom: "evil example"}, "192.168.1.5:25565", "local", "unlikely", "lan", "open_ports"},
		"there never was one":              {facts{host: "192.168.1.5", relay: true, net: at("missing", "", 0, nil)}, "192.168.1.5:25565", "relay", "unlikely", "relay_missing", "relay_look"},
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

// The server of Bedrock tells players itself where to go on over UDP. So an
// open TCP port is no proof, and the public address has to be in its settings.
func TestJudgeBedrock(t *testing.T) {
	now := time.Now()
	hour := now.Add(-time.Hour)
	const here, before = "8.8.4.4", "8.8.8.8"
	open := nodeapi.ServerNetwork{Router: api.PortStatus{State: "open", ExternalIP: here}, OutsideAt: &hour}
	home := func(told string) *bedrock { return &bedrock{local: "192.168.1.5", told: told, setting: true} }
	seen := nodeapi.ServerNetwork{OutsideAt: &hour}
	for name, c := range map[string]struct {
		f                    facts
		reach, problem, tell string
		steps                []string
	}{
		"somebody connected, nobody got in": {facts{host: "192.168.1.5", openPorts: true, net: open, bedrock: home("")}, "unlikely", "public_ip", here, []string{"public_ip"}},
		"nobody tried yet": {facts{host: "192.168.1.5", openPorts: true, net: nodeapi.ServerNetwork{Router: open.Router}, bedrock: home("")},
			"unlikely", "public_ip", here, []string{"public_ip", "friend", "firewall"}},
		"told, and somebody connected":   {facts{host: "192.168.1.5", openPorts: true, net: open, bedrock: home(here)}, "proven", "", here, nil},
		"the address of last week":       {facts{host: "192.168.1.5", openPorts: true, net: open, bedrock: home(before)}, "unlikely", "public_ip_changed", here, []string{"public_ip"}},
		"told the address at home":       {facts{host: "192.168.1.5", openPorts: true, net: open, bedrock: home("192.168.1.5")}, "unlikely", "public_ip", here, []string{"public_ip"}},
		"told its IPv6 address":          {facts{host: "192.168.1.5", openPorts: true, net: open, bedrock: home("2001:4860:4860::8888")}, "proven", "", here, nil},
		"told, but not restarted":        {facts{host: "192.168.1.5", openPorts: true, net: open, bedrock: &bedrock{"192.168.1.5", here, true, true}}, "unverified", "public_ip_restart", here, []string{"restart"}},
		"forwarded by hand":              {facts{host: here, net: seen, bedrock: home("")}, "unlikely", "public_ip", here, []string{"public_ip"}},
		"a name, address unknown":        {facts{host: "home.example.com", net: seen, bedrock: home("")}, "unlikely", "public_ip", "", []string{"public_ip"}},
		"a name, told something":         {facts{host: "home.example.com", net: seen, bedrock: home(before)}, "proven", "", "", nil},
		"the router knows it":            {facts{host: "home.example.com", openPorts: true, net: open, bedrock: home(before)}, "unlikely", "public_ip_changed", here, []string{"public_ip"}},
		"the port is closed as well":     {facts{host: here, check: check{here + ":19132", false, hour}, bedrock: home("")}, "unlikely", "closed", here, []string{"firewall", "open_ports", "forward", "public_ip", "rented"}},
		"the machine is public itself":   {facts{host: here, net: seen, bedrock: &bedrock{local: here, setting: true}}, "proven", "", "", nil},
		"where it stands is not known":   {facts{host: here, net: seen, bedrock: &bedrock{setting: true}}, "unverified", "", "", nil},
		"a template without the setting": {facts{host: here, net: seen, bedrock: &bedrock{local: "10.0.0.4"}}, "unverified", "", "", nil},

		// The port that the game names is its own, so another one cannot work.
		"a tunnel":              {facts{host: "192.168.1.5", custom: "abc.ply.gg:41234", bedrock: home("")}, "unlikely", "custom_game", "", []string{"custom_try", "custom_look"}},
		"a name of its own":     {facts{host: "192.168.1.5", custom: "play.example.com", openPorts: true, net: open, bedrock: home(here)}, "unverified", "custom_game", "", []string{"custom_try", "custom_look"}},
		"what was found anyway": {facts{host: "192.168.1.5", custom: here, openPorts: true, net: open, bedrock: home("")}, "unlikely", "public_ip", here, []string{"public_ip"}},

		// No relay is ever offered, although there is one.
		"nothing done yet":       {facts{host: "192.168.1.5", relays: true, bedrock: home("")}, "unlikely", "lan", "", []string{"open_ports", "forward", "host", "rented"}},
		"shared by the provider": {facts{host: "192.168.1.5", relays: true, openPorts: true, net: nodeapi.ServerNetwork{Router: api.PortStatus{State: "cgnat"}}, bedrock: home("")}, "unlikely", "cgnat", "", []string{"provider", "rented"}},
		"published through one": {facts{host: "192.168.1.5", relay: true, relays: true, bedrock: home(here),
			net: nodeapi.ServerNetwork{Relay: nodeapi.RelayPort{State: "open", Host: "vps.example.com", Port: 30001, OutsideAt: &hour}}}, "unlikely", "relay_game", "", []string{"relay_leave"}},
	} {
		c.f.port, c.f.now = 19132, now
		v := judge(c.f)
		if v.reach != c.reach || v.problem != c.problem || v.publicIP != c.tell || !slices.Equal(v.steps, c.steps) {
			t.Errorf("%s: got %s %q %q %q, want %s %q %q %q", name, v.reach, v.problem, v.publicIP, v.steps, c.reach, c.problem, c.tell, c.steps)
		}
		if (v.reach == "proven") != (v.proof != nil) {
			t.Errorf("%s: %s with proof %v", name, v.reach, v.proof)
		}
		// What the server list says must not depend on the game.
		plain := c.f
		plain.bedrock = nil
		if got, want := v.address(), judge(plain).address(); got != want {
			t.Errorf("%s: %s, elsewhere %s", name, got, want)
		}
	}
}

// A tunnel is offered where nothing can be opened, and the address for the same
// network stays known next to it.
func TestTunnelIsAWayOutOfCGNAT(t *testing.T) {
	behind := func(state string, more facts) facts {
		more.host, more.port, more.openPorts, more.net.Router, more.now = "192.168.1.5", 25565, true, api.PortStatus{State: state}, time.Now()
		return more
	}
	for name, c := range map[string]struct {
		f    facts
		want []string
	}{
		"nothing else":    {behind("cgnat", facts{}), []string{"provider", "custom", "relay_setup"}},
		"a relay":         {behind("cgnat", facts{relays: true}), []string{"relay", "provider", "custom"}},
		"two routers":     {behind("double_nat", facts{}), []string{"forward", "provider", "custom", "relay_setup"}},
		"Bedrock":         {behind("cgnat", facts{bedrock: &bedrock{local: "192.168.1.5", setting: true}}), []string{"provider", "rented"}},
		"UPnP is off":     {behind("none", facts{}), []string{"router", "forward", "relay_setup"}},
		"one is in place": {behind("cgnat", facts{custom: "abc.ply.gg:41234"}), []string{"custom_try", "custom_look"}},
	} {
		if v := judge(c.f); !slices.Equal(v.steps, c.want) {
			t.Errorf("%s: %q, want %q", name, v.steps, c.want)
		}
	}
	if v := judge(behind("cgnat", facts{custom: "abc.ply.gg:41234"})); v.home != "192.168.1.5:25565" {
		t.Errorf("at home: %q", v.home)
	}
	public := facts{host: "8.8.4.4", port: 25565, custom: "abc.ply.gg:41234", now: time.Now()}
	if v := judge(public); v.home != "" {
		t.Errorf("a public address is no home: %q", v.home)
	}
}

// Another address does not close the relay, so whoever looks at the invitation is told about it.
func TestCustomAddressBesideTheRelay(t *testing.T) {
	now := time.Now()
	with := func(custom string, r nodeapi.RelayPort, b *bedrock) verdict {
		return judge(facts{host: "192.168.1.5", port: 25565, custom: custom, relay: true, relays: true, net: nodeapi.ServerNetwork{Relay: r}, bedrock: b, now: now})
	}
	open := nodeapi.RelayPort{State: "open", Host: "vps.example.com", Port: 30001, OutsideAt: &now}
	down, missing := open, nodeapi.RelayPort{State: "missing"}
	down.State = "down"
	for name, c := range map[string]struct {
		relay            nodeapi.RelayPort
		bedrock          *bedrock
		address, problem string
	}{
		"open":    {open, nil, "vps.example.com:30001", ""},
		"down":    {down, nil, "vps.example.com:30001", "relay_down"},
		"missing": {missing, nil, "", "relay_missing"},
		"Bedrock": {open, &bedrock{local: "192.168.1.5"}, "vps.example.com:30001", ""},
	} {
		v := with("abc.ply.gg:41234", c.relay, c.bedrock)
		if v.way != "custom" || v.reach == "proven" || v.relay == nil || v.relay.Address != c.address || v.relay.Problem != c.problem {
			t.Errorf("%s: %+v, relay %+v", name, v, v.relay)
		}
	}
	// Without an address of its own the whole verdict is about the relay, also when somebody typed that one.
	for _, custom := range []string{"", "vps.example.com:30001"} {
		if v := with(custom, open, nil); v.way != "relay" || v.reach != "proven" || v.relay != nil {
			t.Errorf("%q: %+v", custom, v)
		}
	}
	if v := judge(facts{host: "192.168.1.5", port: 25565, custom: "abc.ply.gg:41234", now: now}); v.relay != nil {
		t.Errorf("a relay that nobody asked for: %+v", v.relay)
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
