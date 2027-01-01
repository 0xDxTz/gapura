package joins

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The panel under test is the real program, used from outside as its owner and
// the players do: over its API and over the ports of the games.
//
//	GAPURA_BIN             the program
//	GAPURA_BIN_NEW         another version, for the update; without it the same one
//	GAPURA_DRIVER          how it runs games, "process" when not set
//	GAPURA_TEST_MINECRAFT_EULA=true  accepts https://aka.ms/MinecraftEULA
//	JOINS_KEEP             a directory to keep downloads in

const panelPort = 22590

type panel struct {
	t    testing.TB // of the step that runs
	top  *testing.T
	dir  string
	bin  string
	cmd  *exec.Cmd
	key  string
	node string
	log  *os.File
	url  string
}

func needPanel(t testing.TB) {
	t.Helper()
	if os.Getenv("GAPURA_BIN") == "" {
		t.Skip("set GAPURA_BIN to the program to test")
	}
}

func needMinecraft(t testing.TB) {
	t.Helper()
	needPanel(t)
	if os.Getenv("GAPURA_TEST_MINECRAFT_EULA") != "true" {
		t.Skip("set GAPURA_TEST_MINECRAFT_EULA=true to accept https://aka.ms/MinecraftEULA")
	}
}

func cacheDir(t testing.TB) string {
	if d := os.Getenv("JOINS_KEEP"); d != "" {
		return d
	}
	return t.TempDir()
}

func startPanel(t *testing.T) *panel {
	t.Helper()
	dir, err := os.MkdirTemp("", "joins") // t.TempDir is too long for a unix socket
	if err != nil {
		t.Fatal(err)
	}
	os.Chmod(dir, 0o755) // each game may be a user of its own
	if c, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(panelPort)); err == nil {
		c.Close()
		t.Fatalf("something else uses port %d; does another of these tests run?", panelPort)
	}
	bin := filepath.Join(dir, "gapura")
	p := &panel{t: t, top: t, dir: filepath.Join(dir, "data"), bin: bin, url: "http://127.0.0.1:" + strconv.Itoa(panelPort)}
	p.install(os.Getenv("GAPURA_BIN"))
	if p.log, err = os.Create(filepath.Join(dir, "panel.log")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			b, _ := os.ReadFile(p.log.Name())
			t.Logf("the log of the panel:\n%s", b[max(0, len(b)-6000):])
		}
		// Games go on without the panel, so it has to be there to end them.
		if p.cmd == nil {
			p.start()
		}
		var servers []server
		err := p.try("GET", "/servers", nil, &servers)
		for _, s := range servers {
			p.try("POST", "/servers/"+s.ID+"/power", map[string]any{"action": "kill"}, nil)
			err = errors.Join(err, p.try("DELETE", "/servers/"+s.ID, nil, nil))
		}
		if err != nil {
			t.Errorf("a game may still run: %v", err)
		}
		p.stop()
		p.log.Close()
		if err := os.RemoveAll(dir); err != nil {
			t.Log(err)
		}
	})
	code := p.start()

	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar}
	post := func(path string, body any, to any) {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", p.url+"/api"+path, bytes.NewReader(b))
		req.Header.Set("Origin", p.url)
		req.Header.Set("Content-Type", "application/json")
		res, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode > 299 {
			b, _ := io.ReadAll(res.Body)
			t.Fatalf("%s: %s %s", path, res.Status, b)
		}
		json.NewDecoder(res.Body).Decode(to)
	}
	var user, key map[string]any
	post("/setup", map[string]any{"token": code, "username": "ci", "email": "ci@example.com", "password": "only for this run"}, &user)
	post("/account/keys", map[string]any{"name": "ci"}, &key)
	p.key = key["key"].(string)
	p.eventually(30*time.Second, "the node is online", p.nodeOnline)
	return p
}

func (p *panel) nodeOnline() error {
	var nodes []struct {
		ID     string
		Online bool
	}
	if err := p.try("GET", "/nodes", nil, &nodes); err != nil {
		return err
	}
	if len(nodes) == 0 || !nodes[0].Online {
		return errors.New("it is not")
	}
	p.node = nodes[0].ID
	return nil
}

// install puts a program where the running one is, as the installer does.
func (p *panel) install(bin string) {
	p.t.Helper()
	b, err := os.ReadFile(bin)
	if err == nil {
		err = os.WriteFile(p.bin+".new", b, 0o755)
	}
	if err == nil {
		err = os.Rename(p.bin+".new", p.bin)
	}
	if err != nil {
		p.t.Fatal(err)
	}
}

// start returns the setup code, if there is one.
func (p *panel) start() string {
	p.t.Helper()
	driver := os.Getenv("GAPURA_DRIVER")
	if driver == "" {
		driver = "process"
	}
	p.cmd = exec.Command(p.bin, "serve", "--data", p.dir, "--listen", "127.0.0.1:"+strconv.Itoa(panelPort), "--sftp-listen", "", "--public-host", "127.0.0.1", "--driver", driver)
	from, _ := p.log.Seek(0, io.SeekEnd)
	p.cmd.Stdout, p.cmd.Stderr = p.log, p.log
	if err := p.cmd.Start(); err != nil {
		p.t.Fatal(err)
	}
	p.eventually(30*time.Second, "the panel answers", func() error {
		res, err := http.Get(p.url + "/healthz")
		if err == nil {
			res.Body.Close()
		}
		return err
	})
	b, _ := os.ReadFile(p.log.Name())
	if m := regexp.MustCompile(`Setup code: (\S+)`).FindSubmatch(b[from:]); m != nil {
		return string(m[1])
	}
	return ""
}

func (p *panel) stop() {
	p.cmd.Process.Signal(syscall.SIGTERM)
	p.cmd.Wait()
	p.cmd = nil
}

func (p *panel) try(method, path string, body, to any) error {
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		in = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, p.url+"/api"+path, in)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: time.Minute}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err == nil && res.StatusCode > 299 {
		err = fmt.Errorf("%s %s: %s %s", method, path, res.Status, b)
	}
	if err == nil && to != nil {
		err = json.Unmarshal(b, to)
	}
	return err
}

func (p *panel) api(method, path string, body, to any) {
	p.t.Helper()
	if err := p.try(method, path, body, to); err != nil {
		p.t.Fatal(err)
	}
}

func (p *panel) eventually(patience time.Duration, what string, ok func() error) {
	p.t.Helper()
	eventually(p.t, patience, 200*time.Millisecond, what, ok)
}

func eventually(t testing.TB, patience, every time.Duration, what string, ok func() error) {
	t.Helper()
	for begin := time.Now(); ; time.Sleep(every) {
		err := ok()
		if err == nil {
			return
		}
		if time.Since(begin) > patience {
			t.Fatalf("%s: not within %s: %v", what, patience, err)
		}
	}
}

// ---------- servers ----------

type server struct {
	p     *panel
	ID    string
	State string
	// ClosedPort is one that players need and that nothing listens on.
	ClosedPort int `json:"closed_port"`
	Ports      []struct {
		Name string
		Port int
	}
	Stats struct {
		Players *struct {
			Online, Max int
			Names       []string
		}
	}
}

// create installs a server and does not start it.
func (p *panel) create(template, name string, port int, variables map[string]string, memory int) *server {
	p.t.Helper()
	// Not by listening: that fails for a minute after a game let go of a port.
	if c, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port)); err == nil {
		c.Close()
		p.t.Fatalf("something else uses port %d", port)
	}
	s := &server{p: p}
	p.api("POST", "/servers", map[string]any{
		"name": "Joins " + template, "template_id": template, "variables": variables, "node_id": p.node,
		"ports": map[string]int{name: port}, "limits": map[string]int{"memory_mb": memory},
	}, s)
	s.reach("offline", 8*time.Minute)
	return s
}

func (s *server) look() {
	s.p.t.Helper()
	s.Stats.Players, s.ClosedPort = nil, 0
	s.p.api("GET", "/servers/"+s.ID, nil, s)
}

func (s *server) reach(state string, patience time.Duration) {
	s.p.t.Helper()
	for begin := time.Now(); ; time.Sleep(100 * time.Millisecond) {
		if s.look(); s.State == state {
			return
		}
		if time.Since(begin) > patience || s.State == "crashed" || s.State == "install_failed" {
			log := s.console()
			s.p.t.Fatalf("%s instead of %s after %s:\n%s", s.State, state, time.Since(begin).Round(time.Second), strings.Join(log[max(0, len(log)-40):], "\n"))
		}
	}
}

func (s *server) power(action string) {
	s.p.t.Helper()
	s.p.api("POST", "/servers/"+s.ID+"/power", map[string]any{"action": action}, nil)
}

func (s *server) startUp() {
	s.p.t.Helper()
	s.power("start")
	s.reach("running", 5*time.Minute)
}

func (s *server) shutDown() {
	s.p.t.Helper()
	s.power("stop")
	s.reach("offline", 2*time.Minute)
}

func (s *server) command(line string) {
	s.p.t.Helper()
	s.p.api("POST", "/servers/"+s.ID+"/command", map[string]any{"command": line}, nil)
}

func (s *server) change(what map[string]any) {
	s.p.t.Helper()
	s.p.api("PATCH", "/servers/"+s.ID, what, nil)
}

func (s *server) port() int { return s.Ports[0].Port }

func (s *server) address() string { return "127.0.0.1:" + strconv.Itoa(s.port()) }

func (s *server) volume(name ...string) string {
	return filepath.Join(append([]string{s.p.dir, "node", "volumes", s.ID}, name...)...)
}

func (s *server) console() []string {
	f, err := os.Open(filepath.Join(s.p.dir, "node", "run", s.ID, "console.log"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	for lines := bufio.NewScanner(f); lines.Scan(); {
		var l struct{ Text string }
		if json.Unmarshal(lines.Bytes(), &l) == nil {
			out = append(out, l.Text)
		}
	}
	return out
}

// says waits for a line after the first from ones.
func (s *server) says(from int, patience time.Duration, want ...string) {
	s.p.t.Helper()
	s.p.eventually(patience, "the console says "+strings.Join(want, " … "), func() error {
		log := s.console()
		for _, l := range log[min(from, len(log)):] {
			if !slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(l, w) }) {
				return nil
			}
		}
		return fmt.Errorf("it says\n%s", strings.Join(log[max(0, len(log)-15):], "\n"))
	})
}

// counts waits until the panel shows that many players.
func (s *server) counts(online int) {
	s.p.t.Helper()
	s.p.eventually(40*time.Second, fmt.Sprintf("the panel counts %d players", online), func() error {
		if s.look(); s.Stats.Players == nil {
			return errors.New("it knows no number")
		}
		if n := s.Stats.Players.Online; n != online {
			return fmt.Errorf("it counts %d", n)
		}
		return nil
	})
}

func soon(t testing.TB, d time.Duration) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), d)
	t.Cleanup(cancel)
	return ctx
}
