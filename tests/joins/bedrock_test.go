package joins

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/tests/joins/players"
)

var bedrock = game{
	template: "minecraft-bedrock", memory: 2048, port: 22700,
	variables: map[string]string{"EULA": "true", "ONLINE_MODE": "false"},
	list:      "There are %d/",
	// Every server also wants UDP 7551, for the list of worlds in the network.
	// At home that port may belong to the games of whoever runs this. Without
	// it the server does not tell how many are on.
	uncounted: os.Getenv("CI") == "",
	installed: func(t testing.TB, s *server) {
		if os.Getenv("CI") != "" {
			return
		}
		file := s.volume("server.properties")
		b, err := os.ReadFile(file)
		if err == nil {
			err = os.WriteFile(file, []byte(strings.Replace(string(b), "enable-lan-visibility=true", "enable-lan-visibility=false", 1)), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	},
	join: func(t testing.TB, s *server, address, name string) (player, error) {
		c, err := players.JoinBedrock(soon(t, 40*time.Second), address, name)
		if err != nil {
			return nil, err // not c, which would be a player that is nil
		}
		return c, nil
	},
}

func TestBedrock(t *testing.T) {
	needMinecraft(t)
	everyday(t, startPanel(t), bedrock)
}

// The server tells players to continue over UDP on the number of its own port.
// A relay has another number, so they get no further than the first question.
func TestBedrockRelay(t *testing.T) {
	needMinecraft(t)
	p, g := startPanel(t), bedrock
	g.port = 22870
	s := g.add(p, g.port)
	s.startUp()
	address := startRelay(t, s, nextDoor)
	p.step("it is in the server list", func(t testing.TB) {
		if g.uncounted {
			t.Skip("it does not tell without its port for the network at home")
		}
		st, err := players.AskBedrock(soon(t, 10*time.Second), address)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(st)
	})
	p.step("at home they get in", func(t testing.TB) { g.enter(t, s, s.address(), "Bob") })
	noWay := &flaw{
		what: "through a relay Bedrock names a UDP port that the relay does not have",
		is: func(message string) bool {
			return strings.Contains(message, "login: ") && !strings.Contains(message, "refused")
		},
	}
	p.expect(noWay, "a friend gets in through the relay", func(t testing.TB) { g.enter(t, s, address, "Ada") })
}

// A network of its own that stands for a machine elsewhere.
const elsewhere, home, away = "joins-away", "10.99.22.1", "10.99.22.2"

func secondNetwork(t *testing.T) {
	t.Helper()
	if os.Getuid() != 0 || os.Getenv("CI") == "" {
		t.Skip("sets up a network, so it runs as root on machines to throw away")
	}
	t.Cleanup(func() { exec.Command("ip", "netns", "del", elsewhere).Run() })
	shell(t,
		"ip netns add "+elsewhere,
		"ip link add joins0 type veth peer name joins1 netns "+elsewhere,
		"ip addr add "+home+"/24 dev joins0",
		"ip link set joins0 up",
		"ip -n "+elsewhere+" addr add "+away+"/24 dev joins1",
		"ip -n "+elsewhere+" link set joins1 up",
		"ip -n "+elsewhere+" link set lo up",
	)
}

func shell(t *testing.T, lines ...string) {
	t.Helper()
	for _, line := range lines {
		f := strings.Fields(line)
		if out, err := exec.Command(f[0], f[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", line, err, out)
		}
	}
}

func bedrockAt(t *testing.T, port int, publicIP string) (game, *server) {
	g := bedrock
	g.port, g.variables = port, maps.Clone(g.variables)
	g.variables["PUBLIC_IP"] = publicIP
	s := g.add(startPanel(t), port)
	s.startUp()
	return g, s
}

// lostUDP is a failure after the HTTP request got an answer.
func lostUDP(what string) *flaw {
	return &flaw{what: what, is: func(message string) bool {
		return strings.Contains(message, "start ICE") && !strings.Contains(message, "refused")
	}}
}

// Through a relay the same number on both sides and the address of the relay as
// public address are not enough either.
func TestBedrockRelaySameNumber(t *testing.T) {
	needMinecraft(t)
	secondNetwork(t)
	g, s := bedrockAt(t, 22875, away)
	address := startRelay(t, s, relayed{away, g.port, g.port, []string{"ip", "netns", "exec", elsewhere}})
	if want := fmt.Sprintf("%s:%d", away, g.port); address != want {
		t.Fatalf("published at %s, not %s", address, want)
	}
	bob := g.enter(t, s, s.address(), "Bob")
	s.p.expect(lostUDP("the node passes UDP on to 127.0.0.1, where Bedrock does not listen"), "a friend gets in through the relay", func(t testing.TB) {
		out, _ := exec.Command("ss", "-Hlun", fmt.Sprintf("sport = :%d", g.port)).Output()
		t.Logf("while Bob is in, the server listens on\n%s", out)
		ada := g.enter(t, s, address, "Ada")
		talk(t, ada, bob, "hello home")
		talk(t, bob, ada, "hello out there")
	})
}

// A friend comes over the internet, and the router at home passes the port on.
func TestBedrockRouter(t *testing.T) {
	needMinecraft(t)
	secondNetwork(t)
	const port = 22877
	in := "ip netns exec " + elsewhere + " "
	shell(t, in+"sysctl -qw net.ipv4.ip_forward=1", in+"iptables -t nat -A POSTROUTING -j MASQUERADE")
	for _, protocol := range []string{"tcp", "udp"} {
		shell(t, fmt.Sprintf("%siptables -t nat -A PREROUTING -d %s -p %s --dport %d -j DNAT --to-destination %s", in, away, protocol, port, home))
	}
	g, s := bedrockAt(t, port, "")
	address := fmt.Sprintf("%s:%d", away, port)
	s.p.expect(lostUDP("without the setting for the public address Bedrock only names addresses at home"), "without a public address", func(t testing.TB) {
		g.enter(t, s, address, "Ada")
	})
	s.p.step("with the public address in its settings", func(t testing.TB) {
		s.ensure("offline")
		s.change(map[string]any{"variables": map[string]string{"PUBLIC_IP": away}})
		s.startUp()
		ada, bob := g.enter(t, s, address, "Ada"), g.enter(t, s, s.address(), "Bob")
		talk(t, ada, bob, "hello home")
		talk(t, bob, ada, "hello out there")
	})
}

// The public address is for friends elsewhere. Somebody on the same Wi-Fi, whose
// router does not lead back in, still has to get in at the address at home.
func TestBedrockHome(t *testing.T) {
	needMinecraft(t)
	secondNetwork(t)
	program := os.Getenv("JOINS_PLAYER")
	if program == "" {
		t.Fatal("set JOINS_PLAYER to the program from join/")
	}
	const nowhere = "203.0.113.7" // kept free for documentation
	g, s := bedrockAt(t, 22879, nowhere)
	s.p.step("the server names its addresses at home too", func(t testing.TB) {
		c := g.enter(t, s, fmt.Sprintf("%s:%d", home, g.port), "Bob").(*players.BedrockClient)
		t.Logf("for UDP the server named %q", c.Offered)
		for _, ip := range []string{home, nowhere} {
			if !slices.Contains(c.Offered, fmt.Sprintf("%s:%d", ip, g.port)) {
				t.Errorf("%s is not among them", ip)
			}
		}
	})
	s.p.step("a phone on the same network gets in", func(t testing.TB) {
		there := func(args ...string) ([]byte, error) {
			return exec.Command("ip", append([]string{"netns", "exec", elsewhere}, args...)...).CombinedOutput()
		}
		out, err := there("ip", "route", "get", nowhere)
		if err == nil {
			t.Fatalf("there is a way to the public address, so this would prove nothing: %s", out)
		}
		t.Logf("to the public address: %s", out)
		out, err = there(program, "-template", "minecraft-bedrock", "-host", home, "-port", fmt.Sprintf("game=%d", g.port))
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		t.Logf("%s", out)
	})
}

// Bedrock leaves connections behind that keep every other game from its port
// for a minute. The panel waits for that.
func TestPaperAfterBedrock(t *testing.T) {
	needMinecraft(t)
	p, first, next := startPanel(t), bedrock, java("minecraft-paper", 22894)
	first.port = 22890
	s, paper := first.add(p, first.port), next.add(p, next.port)
	s.startUp()
	first.enter(t, s, s.address(), "Ada") // is still there when it stops
	s.shutDown()
	s.change(map[string]any{"ports": map[string]int{"game": first.port + 1}})
	paper.change(map[string]any{"ports": map[string]int{"game": first.port}})
	begin := time.Now()
	paper.startUp()
	t.Logf("Paper runs %s after Bedrock ended", time.Since(begin).Round(time.Second))
	next.enter(t, paper, fmt.Sprintf("127.0.0.1:%d", first.port), "Bob")
}
