package joins

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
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

// The way around that: the same number on both sides, and the address of the
// relay as public address. It needs a second machine, or a network of its own.
func TestBedrockRelaySameNumber(t *testing.T) {
	needMinecraft(t)
	if os.Getuid() != 0 || os.Getenv("CI") == "" {
		t.Skip("sets up a network, so it runs as root on machines to throw away")
	}
	const ns, home, away = "joins-relay", "10.99.22.1", "10.99.22.2"
	t.Cleanup(func() { exec.Command("ip", "netns", "del", ns).Run() })
	for _, line := range []string{
		"ip netns add " + ns,
		"ip link add joins0 type veth peer name joins1 netns " + ns,
		"ip addr add " + home + "/24 dev joins0",
		"ip link set joins0 up",
		"ip -n " + ns + " addr add " + away + "/24 dev joins1",
		"ip -n " + ns + " link set joins1 up",
		"ip -n " + ns + " link set lo up",
	} {
		f := strings.Fields(line)
		if out, err := exec.Command(f[0], f[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", line, err, out)
		}
	}
	p, g := startPanel(t), bedrock
	g.port = 22875
	g.variables = maps.Clone(g.variables)
	g.variables["PUBLIC_IP"] = away
	s := g.add(p, g.port)
	s.startUp()
	address := startRelay(t, s, relayed{away, g.port, g.port, []string{"ip", "netns", "exec", ns}})
	if want := fmt.Sprintf("%s:%d", away, g.port); address != want {
		t.Fatalf("published at %s, not %s", address, want)
	}
	bob := g.enter(t, s, s.address(), "Bob")
	out, _ := exec.Command("ss", "-Hlun", fmt.Sprintf("sport = :%d", g.port)).Output()
	t.Logf("while Bob is in, the server listens on\n%s", out)
	ada := g.enter(t, s, address, "Ada")
	talk(t, ada, bob, "hello home")
	talk(t, bob, ada, "hello out there")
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
