package joins

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/tests/joins/players"
)

func java(template string, port int) game {
	return game{
		template: template, memory: 2048, port: port,
		variables: map[string]string{"EULA": "true", "ONLINE_MODE": "false", "MOTD": "Joins"},
		list:      "There are %d of a max",
		join: func(t testing.TB, s *server, address, name string) (player, error) {
			c, err := players.JoinJava(soon(t, 60*time.Second), address, name, release(t, s, ""))
			if err != nil {
				return nil, err
			}
			return c, nil
		},
	}
}

// release is the version of a server, from its own answer. Behind a proxy,
// which knows many, version has to say it.
func release(t testing.TB, s *server, version string) *players.JavaVersion {
	t.Helper()
	if version == "" {
		st, err := players.AskJava(soon(t, 10*time.Second), s.address())
		if err != nil {
			t.Fatalf("the server list gets no answer: %v", err)
		}
		if version = st.Release(); version == "" {
			t.Fatalf("no version in %q", st.Version.Name)
		}
	}
	// The Java that the panel itself downloaded for the game.
	java, _ := filepath.Glob(filepath.Join(s.p.dir, "node", "runtimes", "java-*", "bin", "java"))
	if len(java) == 0 {
		t.Fatal("the panel has no Java")
	}
	v, err := players.LoadJavaVersion(soon(t, 5*time.Minute), version, java[len(java)-1], cacheDir(t))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestJava(t *testing.T) {
	needMinecraft(t)
	everyday(t, startPanel(t), java("minecraft-paper", 22720))
}

// Wake a sleeping server, come back and get in; twice, and with friends who
// were turned away before.
func TestJavaSleep(t *testing.T) {
	needMinecraft(t)
	p, g := startPanel(t), java("minecraft-paper", 22740)
	s := g.add(p, g.port)
	s.startUp()
	s.change(map[string]any{"sleep_minutes": 5})
	v := release(t, s, "")
	for _, name := range []string{"Ada", "Bob"} {
		p.step(name+" wakes it and gets in", func(t testing.TB) {
			g.enter(t, s, s.address(), name).Close()
			s.reach("sleeping", 8*time.Minute)
			st, err := players.AskJava(soon(t, 10*time.Second), s.address())
			if err != nil {
				t.Fatalf("it is not in the server list: %v", err)
			}
			if s.look(); s.State != "sleeping" || st.Players.Max != 20 {
				t.Errorf("after a look at the list it is %s and shows %+v", s.State, st)
			}
			c, err := players.JoinJava(soon(t, 20*time.Second), s.address(), name, v)
			if err == nil {
				c.Close()
				t.Fatal("a sleeping server let somebody in")
			}
			if !strings.Contains(err.Error(), "turned away at the login") {
				t.Fatalf("no message for the player: %v", err)
			}
			t.Log(err)
			s.reach("running", 3*time.Minute)
			c, err = players.JoinJava(soon(t, 30*time.Second), s.address(), name, v)
			if err != nil {
				t.Fatalf("not in after it woke up: %v", err)
			}
			defer c.Close()
			if err := c.Say("good morning"); err != nil {
				t.Fatal(err)
			}
			if err := c.Hear(soon(t, 15*time.Second), "good morning"); err != nil {
				t.Fatal(err)
			}
			s.counts(1)
		})
	}
}

// relayed is where "gapura relay" runs.
type relayed struct {
	host        string
	first, last int      // of its public ports
	in          []string // the command that runs programs over there
}

var nextDoor = relayed{"127.0.0.1", 22780, 22789, nil}

const relayPort = 22591

// startRelay runs "gapura relay" and publishes the server there.
func startRelay(t testing.TB, s *server, r relayed) (address string) {
	t.Helper()
	p := s.p
	dir := filepath.Join(filepath.Dir(p.dir), "relay")
	run := func(args ...string) *exec.Cmd {
		args = append(append(r.in[:len(r.in):len(r.in)], p.bin, "relay"), args...)
		return exec.Command(args[0], args[1:]...)
	}
	log, err := os.Create(filepath.Join(filepath.Dir(p.dir), "relay.log"))
	if err != nil {
		t.Fatal(err)
	}
	relay := run("--data", dir, "--listen", fmt.Sprintf("%s:%d", r.host, relayPort), "--ports", fmt.Sprintf("%d-%d", r.first, r.last), "--public-host", r.host)
	relay.Stdout, relay.Stderr = log, log
	if err := relay.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		relay.Process.Signal(os.Interrupt)
		relay.Wait()
		if t.Failed() {
			b, _ := os.ReadFile(log.Name())
			t.Logf("the log of the relay:\n%s", b[max(0, len(b)-3000):])
		}
	})
	var code string
	p.eventually(20*time.Second, "the relay gives out a code", func() error {
		out, err := run("add", "--data", dir, "home").CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		if code = regexp.MustCompile(`gpr_\S+`).FindString(string(out)); code == "" {
			return errors.New(string(out))
		}
		return nil
	})
	p.api("PATCH", "/nodes/"+p.node, map[string]any{"relay_code": code}, nil)
	s.change(map[string]any{"relay": true})
	p.eventually(60*time.Second, "the server is published", func() error {
		var i struct{ Address, Way, Problem string }
		if err := p.try("GET", "/servers/"+s.ID+"/invite", nil, &i); err != nil {
			return err
		}
		address = i.Address
		// Until the relay has answered, this is still the address at home.
		_, port, _ := net.SplitHostPort(address)
		if n, _ := strconv.Atoi(port); i.Way != "relay" || i.Problem == "relay_connecting" || n < r.first || n > r.last {
			return fmt.Errorf("%+v", i)
		}
		return nil
	})
	return address
}

func TestJavaRelay(t *testing.T) {
	needMinecraft(t)
	p, g := startPanel(t), java("minecraft-paper", 22745)
	s := g.add(p, g.port)
	s.startUp()
	address := startRelay(t, s, nextDoor)
	p.step("two friends get in through the relay", func(t testing.TB) {
		from := len(s.console())
		ada := g.enter(t, s, address, "Ada")
		// Stand-in addresses prove that the way was the relay's.
		s.says(from, 10*time.Second, "Ada[/127.", "logged in")
		for _, l := range s.console()[from:] {
			if strings.Contains(l, "Ada[/127.0.0.1:") {
				t.Errorf("not through the relay: %s", l)
			}
		}
		bob := g.enter(t, s, s.address(), "Bob") // who sits at home
		talk(t, ada, bob, "hello home")
		talk(t, bob, ada, "hello out there")
		s.counts(2)
	})
	p.step("stopped while they played, and started at once", func(t testing.TB) {
		s.ensure("running")
		g.enter(t, s, address, "Ada")
		s.shutDown()
		s.startUp()
		p.eventually(30*time.Second, "Ada is back", func() error {
			c, err := g.join(t, s, address, "Ada")
			if err == nil {
				c.Close()
			}
			return err
		})
	})
	p.step("wake it through the relay", func(t testing.TB) {
		s.ensure("running")
		v := release(t, s, "")
		s.change(map[string]any{"sleep_minutes": 5})
		s.reach("sleeping", 8*time.Minute)
		p.eventually(20*time.Second, "it is in the server list", func() error {
			_, err := players.AskJava(soon(t, 5*time.Second), address)
			return err
		})
		if c, err := players.JoinJava(soon(t, 20*time.Second), address, "Ada", v); err == nil {
			c.Close()
			t.Fatal("a sleeping server let somebody in")
		} else {
			t.Log(err)
		}
		s.reach("running", 3*time.Minute)
		p.eventually(30*time.Second, "Ada gets in", func() error {
			c, err := players.JoinJava(soon(t, 30*time.Second), address, "Ada", v)
			if err == nil {
				c.Close()
			}
			return err
		})
	})
}

// Two servers behind Velocity, set up as its template says: modern forwarding,
// with the secret of the proxy in the settings of the servers.
func TestVelocity(t *testing.T) {
	needMinecraft(t)
	p, g := startPanel(t), java("minecraft-paper", 22750)
	g.memory = 1536
	s := g.add(p, g.port)
	s.startUp() // writes its settings
	version := release(t, s, "")
	s.shutDown()
	proxy := p.create("minecraft-velocity", "game", g.port+1, map[string]string{"ONLINE_MODE": "false"}, 768)
	secret, err := os.ReadFile(proxy.volume("forwarding.secret"))
	if err != nil {
		t.Fatal(err)
	}
	edit(t, s.volume("config", "paper-global.yml"), `(?s)(velocity:\s*enabled: )false(\s*online-mode: )true(\s*secret: )\S*`, "${1}true${2}false${3}'"+string(secret)+"'")
	edit(t, proxy.volume("velocity.toml"), `(?s)\[servers\].*?\n\[`, fmt.Sprintf("[servers]\nlobby = \"%s\"\ntry = [\"lobby\"]\n\n[", s.address()))
	edit(t, proxy.volume("velocity.toml"), `(?s)\[forced-hosts\].*?\n\[`, "[forced-hosts]\n\n[")
	s.startUp()
	proxy.startUp()
	in := func(name string) player {
		t.Helper()
		c, err := players.JoinJava(soon(t, 60*time.Second), proxy.address(), name, version)
		if err != nil {
			log, more := proxy.console(), s.console()
			t.Fatalf("%s did not get in: %v\n%s\n%s", name, err, strings.Join(log[max(0, len(log)-15):], "\n"), strings.Join(more[max(0, len(more)-15):], "\n"))
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	ada, bob := in("Ada"), in("Bob")
	talk(t, ada, bob, "hello through the proxy")
	s.counts(2)
	proxy.counts(2)
	if c, err := g.join(t, s, s.address(), "Eve"); err == nil {
		c.Close()
		t.Error("the server lets people in past the proxy")
	}
}

func edit(t testing.TB, file, old, new string) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(old)
	if !re.Match(b) {
		t.Fatalf("%s has changed:\n%s", file, b)
	}
	if err := os.WriteFile(file, re.ReplaceAll(b, []byte(new)), 0o644); err != nil {
		t.Fatal(err)
	}
}
