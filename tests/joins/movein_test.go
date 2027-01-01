//go:build linux

package joins

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/tests/joins/players"
)

// The old panel is a real one with its real Wings on this machine, installed by
// .github/scripts/old-panel.sh. The servers are made, played on and stopped over
// its own API, as its people would.
//
//	OLD_PANEL   the file that script wrote
//	JOINS_JAVA  a Java for the clients before this panel has downloaded one
type oldPanel struct {
	t    testing.TB
	node int
	egg  struct {
		ID      int
		Startup string
	}
	users   map[string]int
	free    map[int]int // ids of allocations by port
	jars    string
	pelican bool

	Kind           string
	URL            string
	IP             string
	Volumes        string
	SetupKey       string `json:"setup_key"`
	ApplicationKey string `json:"application_key"`
	ClientKey      string `json:"client_key"`
	Versions       struct{ Panel, Wings string }
}

type object = map[string]any

// answer is how all of these panels wrap one thing.
type answer[T any] struct {
	Attributes T
	Data       []answer[T]
}

func (o *oldPanel) try(method, path string, body, to any) error {
	key := o.SetupKey
	if strings.HasPrefix(path, "client/") {
		key = o.ClientKey
	}
	for {
		var in io.Reader
		kind := "application/json"
		switch b := body.(type) {
		case nil:
		case []byte:
			in, kind = bytes.NewReader(b), "text/plain"
		default:
			j, err := json.Marshal(b)
			if err != nil {
				return err
			}
			in = bytes.NewReader(j)
		}
		req, err := http.NewRequest(method, o.URL+"/api/"+path, in)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", kind)
		res, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
		if err != nil {
			return err
		}
		b, err := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode == http.StatusTooManyRequests {
			wait, _ := strconv.Atoi(res.Header.Get("Retry-After"))
			time.Sleep(time.Duration(wait+1) * time.Second)
			continue
		}
		if err == nil && res.StatusCode > 299 {
			err = fmt.Errorf("the old panel: %s %s: %s %.600s", method, path, res.Status, b)
		}
		if text, ok := to.(*string); ok && err == nil {
			*text = string(b)
		} else if to != nil && err == nil {
			err = json.Unmarshal(b, to)
		}
		return err
	}
}

func (o *oldPanel) api(method, path string, body, to any) {
	o.t.Helper()
	if err := o.try(method, path, body, to); err != nil {
		o.t.Fatal(err)
	}
}

func openOldPanel(t *testing.T) *oldPanel {
	t.Helper()
	o := &oldPanel{t: t, users: map[string]int{}, free: map[int]int{}, jars: cacheDir(t)}
	b, err := os.ReadFile(os.Getenv("OLD_PANEL"))
	if err == nil {
		err = json.Unmarshal(b, o)
	}
	if err != nil {
		t.Fatal(err)
	}
	o.pelican = o.Kind == "pelican"

	var nodes answer[struct{ ID int }]
	o.api("GET", "application/nodes", nil, &nodes)
	o.node = nodes.Data[0].Attributes.ID
	o.api("POST", fmt.Sprintf("application/nodes/%d/allocations", o.node), object{"ip": o.IP, "ports": []string{"25565-25569"}}, nil)
	var ports answer[struct{ ID, Port int }]
	o.api("GET", fmt.Sprintf("application/nodes/%d/allocations?per_page=100", o.node), nil, &ports)
	for _, a := range ports.Data {
		o.free[a.Attributes.Port] = a.Attributes.ID
	}

	for _, name := range []string{"ada", "bob"} {
		var u answer[struct{ ID int }]
		o.api("POST", "application/users", object{"username": name, "email": name + "@example.com", "first_name": name, "last_name": "Example", "password": rand.Text() + "-9a"}, &u)
		o.users[name] = u.Attributes.ID
	}
	o.findEgg()
	return o
}

// Pelican comes without eggs; its pages offer those of this repository.
const pelicanPaper = "https://raw.githubusercontent.com/pelican-eggs/minecraft/cf08ead7ed5e43576f686cd77f9a0b4f7164dc5d/java/paper/egg-paper.yaml"

func (o *oldPanel) findEgg() {
	o.t.Helper()
	places := []string{"application/eggs"}
	if o.pelican {
		res, err := http.Get(pelicanPaper)
		if err != nil {
			o.t.Fatal(err)
		}
		defer res.Body.Close()
		egg, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != 200 {
			o.t.Fatal(res.Status, err)
		}
		o.api("POST", "application/eggs/import", egg, nil)
	} else if strings.HasPrefix(o.Versions.Panel, "v1.") {
		var nests answer[struct{ ID int }]
		o.api("GET", "application/nests", nil, &nests)
		places = nil
		for _, n := range nests.Data {
			places = append(places, fmt.Sprintf("application/nests/%d/eggs", n.Attributes.ID))
		}
	}
	for _, place := range places {
		var eggs answer[struct {
			ID            int
			Name, Startup string
		}]
		o.api("GET", place+"?per_page=100", nil, &eggs)
		for _, e := range eggs.Data {
			if e.Attributes.Name == "Paper" {
				o.egg.ID, o.egg.Startup = e.Attributes.ID, e.Attributes.Startup
				return
			}
		}
	}
	o.t.Fatal("the old panel has no egg for Paper")
}

// ---------- a server over there ----------

type oldServer struct {
	*oldPanel
	version, java string
	port          int
	env           object
	ID            int
	UUID          string
}

func (o *oldPanel) create(name, version, java, startup string, port int, more ...int) *oldServer {
	o.t.Helper()
	s := &oldServer{oldPanel: o, version: version, java: java, port: port}
	s.env = object{"MINECRAFT_VERSION": version, "SERVER_JARFILE": "server.jar", "BUILD_NUMBER": "latest", "DL_PATH": ""}
	if o.pelican {
		s.env["PROJECT"], s.env["USER_AGENT"] = "paper", "gapura-ci (https://github.com/0xDxTz/gapura)"
	}
	extra := []int{}
	for _, p := range more {
		extra = append(extra, o.free[p])
	}
	var made answer[struct {
		ID   int
		UUID string
	}]
	o.api("POST", "application/servers", object{
		"name": name, "description": "Played on since the spring", "user": o.users["ada"], "egg": o.egg.ID, "docker_image": s.image(),
		"startup": cmp.Or(startup, o.egg.Startup), "environment": s.env, "oom_disabled": false, "start_on_completion": false,
		"limits":         object{"memory": 2560, "swap": 0, "disk": 6144, "io": 500, "cpu": 250},
		"feature_limits": object{"databases": 0, "allocations": 2, "backups": 1},
		"allocation":     object{"default": o.free[port], "additional": extra},
	}, &made)
	s.ID, s.UUID = made.Attributes.ID, made.Attributes.UUID
	return s
}

func (s *oldServer) at(path string) string { return "client/servers/" + s.UUID + "/" + path }

func (s *oldServer) volume(name ...string) string {
	return filepath.Join(append([]string{s.Volumes, s.UUID}, name...)...)
}

func (s *oldServer) installed() {
	s.t.Helper()
	eventually(s.t, 8*time.Minute, 3*time.Second, "Wings has installed it", func() error {
		var now answer[struct {
			Status    *string
			Container struct{ Installed any }
		}]
		s.api("GET", "application/servers/"+strconv.Itoa(s.ID), nil, &now)
		if st := now.Attributes.Status; st != nil {
			if strings.HasSuffix(*st, "failed") {
				log, _ := exec.Command("sh", "-c", "tail -n 40 /var/log/*/install/"+s.UUID+".log").CombinedOutput()
				s.t.Fatalf("%s:\n%s", *st, log)
			}
			return errors.New(*st)
		}
		return nil
	})
	if _, err := os.Stat(s.volume("server.jar")); err != nil {
		s.t.Fatal("Wings says it is installed, but ", err)
	}
}

func (s *oldServer) power(signal, state string, patience time.Duration) {
	s.t.Helper()
	s.api("POST", s.at("power"), object{"signal": signal}, nil)
	eventually(s.t, patience, 2*time.Second, "the old server is "+state, func() error {
		var now answer[struct {
			State string `json:"current_state"`
		}]
		if err := s.try("GET", s.at("resources"), nil, &now); err != nil {
			return err
		}
		if got := now.Attributes.State; got != state {
			log := s.console()
			return fmt.Errorf("it is %s\n%s", got, strings.Join(log[max(0, len(log)-25):], "\n"))
		}
		return nil
	})
}

func (s *oldServer) command(line string) {
	s.t.Helper()
	s.api("POST", s.at("command"), object{"command": line}, nil)
}

func (s *oldServer) console() []string {
	b, _ := exec.Command("docker", "logs", s.UUID).CombinedOutput()
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

func (s *oldServer) ask(command string, want ...string) {
	s.t.Helper()
	from := len(s.console())
	s.command(command)
	eventually(s.t, 20*time.Second, 300*time.Millisecond, "the old console says "+strings.Join(want, " … "), func() error {
		log := s.console()
		for _, l := range log[min(from, len(log)):] {
			if !slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(l, w) }) {
				return nil
			}
		}
		return fmt.Errorf("it says\n%s", strings.Join(log[max(0, len(log)-15):], "\n"))
	})
}

func (s *oldServer) write(name, content string) {
	s.t.Helper()
	s.api("POST", s.at("files/write?file="+url.QueryEscape("/"+name)), []byte(content), nil)
}

// prepare changes the settings as people do in the file manager.
func (s *oldServer) prepare(motd string) {
	s.t.Helper()
	s.write("eula.txt", "eula=true\n")
	var text string
	s.api("GET", s.at("files/contents?file=%2Fserver.properties"), nil, &text)
	want := map[string]string{"motd": motd, "max-players": "33", "difficulty": "hard", "online-mode": "false", "view-distance": "4",
		"simulation-distance": "4", "level-seed": seed, "white-list": "true", "spawn-protection": "0", "pvp": "false"}
	var lines []string
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		key, _, _ := strings.Cut(line, "=")
		if v, ok := want[key]; ok {
			line = key + "=" + v
			delete(want, key)
		}
		lines = append(lines, line)
	}
	for _, key := range slices.Sorted(maps.Keys(want)) {
		lines = append(lines, key+"="+want[key])
	}
	s.write("server.properties", strings.Join(lines, "\n")+"\n")
}

// play has two people in the world, who leave something behind, and stops it.
func (s *oldServer) play() {
	s.t.Helper()
	s.prepare("Old home of " + s.version)
	s.power("start", "running", 6*time.Minute)
	s.ask("seed", "Seed: [", seed)
	leaveMarks(s.t, s)
	address := s.IP + ":" + strconv.Itoa(s.port)
	v, err := players.LoadJavaVersion(soon(s.t, 5*time.Minute), s.version, cmp.Or(os.Getenv("JOINS_JAVA"), "java"), s.jars)
	if err != nil {
		s.t.Fatal(err)
	}
	for _, name := range []string{"Ada", "Bob"} {
		s.ask("whitelist add "+name, "Added "+name)
	}
	two := meet(s.t, func(ctx context.Context, name string) (player, error) {
		c, err := players.JoinJava(ctx, address, name, v)
		if err != nil {
			return nil, err
		}
		return c, nil
	})
	s.ask("give Ada minecraft:netherite_ingot 7", "Gave 7")
	for _, c := range two {
		c.Close()
	}
	time.Sleep(3 * time.Second)
	s.power("stop", "offline", 2*time.Minute)
}

// patiently comes in, a little later when Paper asks for that: two people have
// the same address here.
func patiently(t testing.TB, name string, join func(ctx context.Context, name string) (player, error)) (player, error) {
	c, err := join(soon(t, time.Minute), name)
	if err != nil && strings.Contains(err.Error(), "Connection throttled") {
		time.Sleep(5 * time.Second)
		c, err = join(soon(t, time.Minute), name)
	}
	return c, err
}

// meet has Ada and Bob come in and hear each other.
func meet(t testing.TB, join func(ctx context.Context, name string) (player, error)) []player {
	t.Helper()
	var in []player
	for _, name := range []string{"Ada", "Bob"} {
		c, err := patiently(t, name, join)
		if err != nil {
			t.Fatalf("%s did not get in: %v", name, err)
		}
		t.Cleanup(func() { c.Close() })
		in = append(in, c)
	}
	talk(t, in[0], in[1], "hello Bob")
	talk(t, in[1], in[0], "hello Ada")
	return in
}

// ---------- files ----------

// file is what should be the same after a move. Owners are not: every game here
// is a user of its own.
type file struct {
	Kind     string // file|link|folder
	Program  bool
	Mode     fs.FileMode
	Size     int64
	Modified int64 // seconds, rounded as in an archive
	Sum      string
	Target   string
}

func snapshot(t testing.TB, root string) map[string]file {
	t.Helper()
	all := map[string]file{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		f := file{Kind: "file", Mode: info.Mode().Perm(), Modified: info.ModTime().Round(time.Second).Unix()}
		switch {
		case d.IsDir():
			f.Kind, f.Modified = "folder", 0
		case d.Type()&fs.ModeSymlink != 0:
			f.Kind, f.Modified, f.Mode = "link", 0, 0
			f.Target, err = os.Readlink(path)
		case d.Type().IsRegular():
			f.Size, f.Program = info.Size(), info.Mode()&0o111 != 0
			var in *os.File
			if in, err = os.Open(path); err == nil {
				h := sha256.New()
				_, err = io.Copy(h, in)
				in.Close()
				f.Sum = hex.EncodeToString(h.Sum(nil))
			}
		default:
			f.Kind = d.Type().String()
		}
		rel, _ := filepath.Rel(root, path)
		all[rel] = f
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// total is one line for a whole directory.
func total(all map[string]file) string {
	h := sha256.New()
	n, size := 0, int64(0)
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if f := all[name]; f.Kind == "file" {
			fmt.Fprintf(h, "%s  %s\n", f.Sum, name)
			n++
			size += f.Size
		}
	}
	return fmt.Sprintf("%d files, %d bytes, sha256 of all sums %x", n, size, h.Sum(nil))
}

// differences are sentences about everything that is not in both.
func differences(a, b map[string]file) (list []string) {
	for _, name := range slices.Sorted(maps.Keys(a)) {
		if now, ok := b[name]; !ok {
			list = append(list, fmt.Sprintf("%s %s is missing", a[name].Kind, name))
		} else if now != a[name] {
			list = append(list, fmt.Sprintf("%s was %+v and is %+v", name, a[name], now))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(b)) {
		if _, ok := a[name]; !ok {
			list = append(list, fmt.Sprintf("%s %s is new", b[name].Kind, name))
		}
	}
	return list
}

// leave puts things into the server directory that no game makes: what people
// upload, and what may get lost in an archive.
func (s *oldServer) leave() {
	s.t.Helper()
	s.api("POST", s.at("files/create-folder"), object{"root": "/plugins", "name": "Marker"}, nil)
	s.api("POST", s.at("files/create-folder"), object{"root": "/plugins/Marker", "name": "notes"}, nil)
	s.write("plugins/Marker/notes/Old town #1 (50%) ünï.txt", "I was here before the move.\n")
	var owner *syscall.Stat_t
	info, err := os.Stat(s.volume("server.jar"))
	if err != nil {
		s.t.Fatal(err)
	}
	owner = info.Sys().(*syscall.Stat_t)
	big := make([]byte, 48<<20)
	rand.Read(big)
	long := strings.Repeat("a long name ", 15) + ".txt"
	must := func(err error) {
		s.t.Helper()
		if err != nil {
			s.t.Fatal(err)
		}
	}
	must(os.MkdirAll(s.volume("maps", "empty folder"), 0o755))
	must(os.WriteFile(s.volume("maps", "big.bin"), big, 0o600))
	must(os.WriteFile(s.volume("maps", "nothing.txt"), nil, 0o644))
	must(os.WriteFile(s.volume("maps", long), []byte("long"), 0o644))
	must(os.WriteFile(s.volume("maps", "backup.sh"), []byte("#!/bin/sh\necho hello\n"), 0o755))
	must(os.WriteFile(s.volume(".hidden"), []byte("hidden\n"), 0o640))
	must(os.Symlink("/home/container/maps/big.bin", s.volume("absolute link")))
	must(os.Symlink("../logs/latest.log", s.volume("maps", "relative link")))
	for _, name := range []string{"maps", "maps/empty folder", "maps/big.bin", "maps/nothing.txt", "maps/" + long, "maps/backup.sh", ".hidden", "absolute link", "maps/relative link"} {
		must(os.Lchown(s.volume(name), int(owner.Uid), int(owner.Gid)))
	}
}

// ---------- the move ----------

type imported struct {
	ID, State, Error string
	Panel            string
	Version          string `json:"panel_version"`
	CanFiles         bool   `json:"can_files"`
	Warnings         []string
	Users            []struct {
		SourceID                      string `json:"source_id"`
		Username, Email, State, Error string
		UserID                        string `json:"user_id"`
		Admin                         bool
	}
	Servers []movedServer
}

type movedServer struct {
	SourceID           string `json:"source_id"`
	Name, Owner, Egg   string
	TemplateID         string `json:"template_id"`
	ServerID           string `json:"server_id"`
	State, Error       string
	Converted, Running bool
	Warnings           []string
}

type details struct {
	Name, Description, Start string
	OwnerName                string `json:"owner_name"`
	TemplateID               string `json:"template_id"`
	Suspended                bool
	Busy                     string
	Variables                map[string]string
	UnknownVersion           string `json:"unknown_version"`
	Limits                   struct {
		Memory int `json:"memory_mb"`
		Disk   int `json:"disk_mb"`
		CPU    int `json:"cpu_percent"`
	}
	Ports []struct {
		Name string
		Port int
	}
}

func (s *server) details() (d details) {
	s.p.t.Helper()
	s.p.api("GET", "/servers/"+s.ID, nil, &d)
	return d
}

// again is what two players find in a world that they know.
func (s *server) again(t testing.TB, version string) {
	t.Helper()
	s.startUp()
	s.ask("seed", "Seed: [", seed)
	findMarks(s)
	st, err := players.AskJava(soon(t, 10*time.Second), s.address())
	if err != nil {
		t.Fatal(err)
	}
	if st.Release() != version || st.Players.Max != 33 {
		t.Errorf("the server list shows version %s with %d slots", st.Version.Name, st.Players.Max)
	}
	v := release(t, s, "")
	two := meet(t, func(ctx context.Context, name string) (player, error) {
		return players.JoinJava(ctx, s.address(), name, v)
	})
	s.counts(2)
	if eve, err := players.JoinJava(soon(t, time.Minute), s.address(), "Eve", v); err == nil {
		eve.Close()
		t.Error("Eve got in, who is not on the whitelist")
	} else if !strings.Contains(err.Error(), "whitelist") {
		t.Errorf("Eve was turned away for another reason: %v", err)
	}
	s.ask("data get entity Ada Inventory", "netherite_ingot", "7")
	for _, c := range two {
		c.Close()
	}
	s.counts(0)
	t.Logf("PROVED: Ada and Bob are in again, on %s, and find their blocks in three dimensions and Ada's things", st.Version.Name)
}

func properties(t testing.TB, file string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{}
	for line := range strings.Lines(string(b)) {
		if k, v, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "="); ok && !strings.HasPrefix(k, "#") {
			all[k] = v
		}
	}
	return all
}

// together runs f on behalf of both panels: what fails in it fails that step.
func together(t *testing.T, name string, o *oldPanel, p *panel, f func(t testing.TB)) bool {
	return t.Run(name, func(t *testing.T) {
		defer func() { o.t, p.t = p.top, p.top }()
		o.t, p.t = t, t
		begin := time.Now()
		f(t)
		t.Logf("took %s", time.Since(begin).Round(time.Second))
	})
}

// own is a start command of the kind that people copy from guides.
const own = "java -Xms512M -XX:MaxRAMPercentage=80.0 -XX:+UseG1GC -XX:+ParallelRefProcEnabled -XX:MaxGCPauseMillis=200 -XX:+DisableExplicitGC " +
	"-Dterminal.jline=false -Dterminal.ansi=true -Dold.panel=yes -jar {{SERVER_JARFILE}} --nogui"

// TestMoveIn moves three servers that were played on from a real old panel into
// this one: one from the stock egg; one that was installed long ago as "latest",
// which is another version by now; and one with its own start command.
func TestMoveIn(t *testing.T) {
	needMinecraft(t)
	if os.Getenv("OLD_PANEL") == "" {
		t.Skip("set OLD_PANEL to what .github/scripts/old-panel.sh wrote")
	}
	o, p := openOldPanel(t), startPanel(t)
	t.Logf("from %s %s with Wings %s", o.Kind, o.Versions.Panel, o.Versions.Wings)

	var home, veteran, tuned *oldServer
	ok := together(t, "Wings installs three servers", o, p, func(t testing.TB) {
		home = o.create("Home", afterMove, "25", "", 25565, 25566)
		veteran = o.create("Veteran", beforeMove, "21", "", 25567)
		tuned = o.create("Tuned", afterMove, "25", own, 25568)
		for _, s := range []*oldServer{home, veteran, tuned} {
			s.installed()
		}
	})
	if !ok {
		return
	}
	before := map[*oldServer]map[string]file{}
	for _, s := range []*oldServer{home, veteran, tuned} {
		if !together(t, fmt.Sprintf("Ada and Bob play there on %s (%d)", s.version, s.port), o, p, func(t testing.TB) { s.play() }) {
			return
		}
	}
	ok = together(t, "a schedule, another person, and files of their own", o, p, func(t testing.TB) {
		home.leave()
		var made answer[struct{ ID int }]
		o.api("POST", home.at("schedules"), object{"name": "Good night", "is_active": true, "minute": "0", "hour": "4", "day_of_month": "*", "month": "*", "day_of_week": "*", "only_when_online": true}, &made)
		o.api("POST", home.at(fmt.Sprintf("schedules/%d/tasks", made.Attributes.ID)), object{"action": "command", "payload": "say good night", "time_offset": 0}, nil)
		o.api("POST", home.at("users"), object{"email": "bob@example.com", "permissions": []string{"control.console", "control.start", "file.read"}}, nil)
		// Its egg still says latest, as on the day it was installed. By now that is another one.
		veteran.env["MINECRAFT_VERSION"] = "latest"
		o.api("PATCH", fmt.Sprintf("application/servers/%d/startup", veteran.ID), object{"startup": o.egg.Startup, "environment": veteran.env, "egg": o.egg.ID,
			"image": veteran.image(), "docker_image": veteran.image(), "skip_scripts": true}, nil)
		for _, s := range []*oldServer{home, veteran, tuned} {
			before[s] = snapshot(t, s.volume())
			t.Logf("server of %s: %s", s.version, total(before[s]))
		}
	})

	var plan imported
	ok = ok && together(t, "the plan", o, p, func(t testing.TB) {
		p.api("POST", "/imports", object{"url": o.URL, "application_key": o.ApplicationKey, "client_key": o.ClientKey}, &plan)
		version := strings.TrimPrefix(strings.Split(o.Versions.Panel, ".")[0], "v")
		if plan.Panel != o.Kind || plan.Version != version || !plan.CanFiles || len(plan.Users) != 3 || len(plan.Servers) != 3 {
			t.Errorf("the plan says %s %s, with %d users and %d servers", plan.Panel, plan.Version, len(plan.Users), len(plan.Servers))
		}
		for _, w := range plan.Warnings {
			t.Log("it says: ", w)
		}
		for _, s := range plan.Servers {
			t.Logf("%s, of %s, egg %s, becomes %s (converted: %v)\n  %s", s.Name, s.Owner, s.Egg, s.TemplateID, s.Converted, strings.Join(s.Warnings, "\n  "))
			if s.Converted != (s.SourceID == strconv.Itoa(tuned.ID)) || !s.Converted && s.TemplateID != "minecraft-paper" {
				t.Errorf("%s should not become %s", s.Name, s.TemplateID)
			}
			if s.Owner != "ada" || s.Running {
				t.Errorf("%s belongs to %s, running: %v", s.Name, s.Owner, s.Running)
			}
			warned := strings.Join(s.Warnings, "\n")
			if strings.Contains(warned, "EULA") {
				t.Errorf("it did not see that %s has accepted the EULA", s.Name)
			}
			for _, w := range []string{"1 schedule is", "1 other person has", "25566"} {
				if strings.Contains(warned, w) != (s.Name == "Home") {
					t.Errorf("%s: a warning with %q: %v", s.Name, w, strings.Contains(warned, w))
				}
			}
		}
	})

	if !ok {
		return
	}

	here := map[*oldServer]*server{}
	together(t, "the import", o, p, func(t testing.TB) {
		run := struct {
			Users   []string `json:"users"`
			Servers []object `json:"servers"`
		}{}
		for _, u := range plan.Users {
			if !u.Admin {
				run.Users = append(run.Users, u.SourceID)
			}
		}
		for _, s := range plan.Servers {
			run.Servers = append(run.Servers, object{"source_id": s.SourceID, "files": true})
		}
		p.api("POST", "/imports/"+plan.ID+"/run", run, nil)
		eventually(t, 12*time.Minute, time.Second, "the import is over", func() error {
			p.api("GET", "/imports/"+plan.ID, nil, &plan)
			if plan.State == "running" {
				return fmt.Errorf("%+v", plan.Servers)
			}
			return nil
		})
		if plan.State != "done" {
			t.Errorf("the import %s: %s", plan.State, plan.Error)
		}
		for _, u := range plan.Users {
			if want := map[bool]string{true: "new", false: "created"}[u.Admin]; u.State != want {
				t.Errorf("user %s is %s %s", u.Username, u.State, u.Error)
			}
		}
		for _, moved := range plan.Servers {
			t.Logf("%s is %s %s\n  %s", moved.Name, moved.State, moved.Error, strings.Join(moved.Warnings, "\n  "))
			for _, s := range []*oldServer{home, veteran, tuned} {
				if moved.SourceID == strconv.Itoa(s.ID) && moved.State == "done" {
					here[s] = &server{p: p, ID: moved.ServerID}
				}
			}
			if said := strings.Contains(strings.Join(moved.Warnings, "\n"), "It has Minecraft "+beforeMove); said != (moved.Name == "Veteran") {
				t.Errorf("%s: a word about its version: %v", moved.Name, said)
			}
		}
		// What follows is checked for those that are here.
		if len(here) != 3 {
			t.Fatalf("%d of 3 servers are here", len(here))
		}
	})

	together(t, "the old panel is as it was", o, p, func(t testing.TB) {
		for s, was := range before {
			if d := differences(was, snapshot(t, s.volume())); len(d) > 0 {
				t.Errorf("the import changed the old server of %s:\n%s", s.version, strings.Join(d, "\n"))
			}
		}
	})

	together(t, "every file, byte for byte", o, p, func(t testing.TB) {
		if len(here) != 3 {
			t.Errorf("only of %d servers", len(here))
		}
		for s := range here {
			was := before[s]
			s.compare(t, was, snapshot(t, here[s].volume()))
		}
	})

	together(t, "people, limits, settings and ports", o, p, func(t testing.TB) {
		if len(here) != 3 {
			t.Errorf("only of %d servers", len(here))
		}
		var users []struct{ Username, Email, Role string }
		p.api("GET", "/users", nil, &users)
		for _, name := range []string{"ada", "bob"} {
			if !slices.ContainsFunc(users, func(u struct{ Username, Email, Role string }) bool {
				return u.Username == name && u.Email == name+"@example.com" && u.Role == "user"
			}) {
				t.Errorf("%s is not among %+v", name, users)
			}
		}
		for s, h := range here {
			d := h.details()
			t.Logf("%s: %+v", d.Name, d)
			if d.OwnerName != "ada" || d.Suspended || d.Description != "Played on since the spring" {
				t.Errorf("%s belongs to %s, suspended %v, %q", d.Name, d.OwnerName, d.Suspended, d.Description)
			}
			if d.Limits.Memory != 2560 || d.Limits.Disk != 6144 || d.Limits.CPU != 250 {
				t.Errorf("%s has the limits %+v", d.Name, d.Limits)
			}
			if d.Ports[0].Port != s.port {
				t.Errorf("%s has the ports %+v, not %d", d.Name, d.Ports, s.port)
			}
			if d.UnknownVersion != "" {
				t.Errorf("nobody knows the version of %s", d.Name)
			}
			// Not what the old panel says, which is "latest" for one of them.
			want := map[string]string{"VERSION": s.version, "JAVA_VERSION": s.java, "EULA": "true", "MOTD": "Old home of " + s.version,
				"MAX_PLAYERS": "33", "DIFFICULTY": "hard", "GAMEMODE": "survival", "ONLINE_MODE": "false", "WHITELIST": "true"}
			if s == tuned {
				want = map[string]string{"MINECRAFT_VERSION": s.version, "JAVA_VERSION": s.java, "SERVER_JARFILE": "server.jar", "BUILD_NUMBER": "latest"}
				// A share of the memory becomes a number of megabytes.
				if !strings.Contains(d.Start, "-Dold.panel=yes") || !strings.Contains(d.Start, "-Xmx$((MEMORY_MB") {
					t.Errorf("its own start command became %q", d.Start)
				}
			}
			for k, v := range want {
				if d.Variables[k] != v {
					t.Errorf("%s: %s is %q and not %q", d.Name, k, d.Variables[k], v)
				}
			}
		}
	})

	together(t, "Ada gets a password link and sees her servers", o, p, func(t testing.TB) {
		ada := ""
		for _, u := range plan.Users {
			if u.Username == "ada" {
				ada = u.UserID
			}
		}
		var link struct{ URL string }
		p.api("POST", "/users/"+ada+"/password-link", nil, &link)
		_, token, _ := strings.Cut(link.URL, "token=")
		password := rand.Text() + "-9a"
		jar, _ := cookiejar.New(nil)
		browser := &http.Client{Jar: jar, Timeout: time.Minute}
		call := func(method, path string, body, to any) {
			t.Helper()
			b, _ := json.Marshal(body)
			req, _ := http.NewRequest(method, p.url+"/api"+path, bytes.NewReader(b))
			req.Header.Set("Origin", p.url)
			req.Header.Set("Content-Type", "application/json")
			res, err := browser.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if b, _ = io.ReadAll(res.Body); res.StatusCode > 299 {
				t.Fatalf("%s %s: %s %s", method, path, res.Status, b)
			}
			if to != nil {
				if err := json.Unmarshal(b, to); err != nil {
					t.Fatal(err)
				}
			}
		}
		call("POST", "/auth/password-link", object{"token": token, "password": password}, nil)
		call("POST", "/auth/login", object{"login": "ada@example.com", "password": password}, nil)
		var hers []struct{ Name string }
		call("GET", "/servers", nil, &hers)
		if len(hers) != len(here) {
			t.Errorf("she sees %+v", hers)
		}
	})

	for _, s := range []*oldServer{home, veteran, tuned} {
		if here[s] == nil {
			t.Errorf("nobody can play here on %s (%d)", s.version, s.port)
			continue
		}
		together(t, fmt.Sprintf("Ada and Bob play here on %s (%d)", s.version, s.port), o, p, func(t testing.TB) {
			h := here[s]
			was := properties(t, h.volume("server.properties"))
			h.again(t, s.version)
			h.shutDown()
			var changed []string
			is := properties(t, h.volume("server.properties"))
			for k := range was {
				if is[k] != was[k] {
					changed = append(changed, k)
				}
			}
			for k := range is {
				if _, ok := was[k]; !ok {
					changed = append(changed, k)
				}
			}
			slices.Sort(changed)
			t.Logf("DIFFERS in server.properties after the first start: %v", changed)
			for _, k := range changed {
				if !slices.Contains([]string{"server-ip", "query.port"}, k) {
					t.Errorf("%s changed from %q to %q", k, was[k], is[k])
				}
			}
		})
	}

	if here[home] == nil || here[veteran] == nil {
		return
	}
	// The old panel says "latest", which would convert the world by now.
	together(t, "installed again, Veteran stays what it is", o, p, func(t testing.TB) {
		h := here[veteran]
		was := snapshot(t, h.volume())
		if b, err := os.ReadFile(h.volume(".game-version")); err != nil || strings.TrimSpace(string(b)) != veteran.version {
			t.Errorf(".game-version says %q, %v", b, err)
		}
		p.api("POST", "/servers/"+h.ID+"/reinstall", object{"wipe": false}, nil)
		h.reach("offline", 5*time.Minute)
		for _, d := range differences(was, snapshot(t, h.volume())) {
			if !strings.HasPrefix(d, "server.jar was ") && !strings.HasPrefix(d, ".game-version was ") {
				t.Errorf("the installation changed more than the program: %s", d)
			}
		}
		if d := h.details(); d.Variables["VERSION"] != veteran.version {
			t.Errorf("it is set to %s", d.Variables["VERSION"])
		}
		h.again(t, veteran.version)
		h.shutDown()
	})
	together(t, "a backup brings it all back", o, p, func(t testing.TB) {
		h := here[home]
		saved := snapshot(t, h.volume())
		t.Logf("before the backup: %s", total(saved))
		p.api("POST", "/servers/"+h.ID+"/backups", object{"name": "After the move"}, nil)
		var backups []struct{ ID, State, Error string }
		p.eventually(3*time.Minute, "the backup is ready", func() error {
			p.api("GET", "/servers/"+h.ID+"/backups", nil, &backups)
			if len(backups) != 1 || backups[0].State != "ready" {
				return fmt.Errorf("%+v", backups)
			}
			return nil
		})

		h.startUp()
		for _, m := range marks {
			h.command(fmt.Sprintf("execute in minecraft:%s run setblock %s minecraft:air", m.dimension, m.at))
			h.ask(fmt.Sprintf("execute in minecraft:%s unless block %s minecraft:%s run say gone from %s", m.dimension, m.at, m.block, m.dimension), "gone from "+m.dimension)
		}
		h.shutDown()
		regions, nether := "", ""
		for name := range saved {
			if strings.HasSuffix(name, ".mca") && strings.HasSuffix(filepath.Dir(name), "/region") {
				if dir := filepath.Dir(name); strings.Contains(dir, "nether") {
					nether = dir
				} else if strings.Contains(dir, "overworld") || strings.Count(dir, "/") == 1 {
					regions = dir
				}
			}
		}
		if regions == "" || nether == "" {
			t.Fatal("where is the world?")
		}
		p.api("POST", "/servers/"+h.ID+"/files/ops", object{"op": "delete", "paths": []string{"/" + regions, "/" + nether, "/maps/big.bin"}}, nil)
		if err := os.WriteFile(h.volume("made-after-the-backup.txt"), []byte("new"), 0o644); err != nil {
			t.Fatal(err)
		}
		if d := differences(saved, snapshot(t, h.volume())); len(d) < 4 {
			t.Fatalf("hardly anything is broken: %v", d)
		} else {
			t.Logf("%d differences before the restore, among them %s and %s are gone", len(d), regions, nether)
		}

		p.api("POST", "/servers/"+h.ID+"/backups/"+backups[0].ID+"/restore", object{"wipe": true}, nil)
		p.eventually(3*time.Minute, "the backup is restored", func() error {
			if b := h.details().Busy; b != "" {
				return errors.New(b)
			}
			if _, err := os.Stat(h.volume("made-after-the-backup.txt")); err == nil {
				return errors.New("a newer file is still there")
			}
			_, err := os.Stat(h.volume("maps", "big.bin"))
			return err
		})
		now := snapshot(t, h.volume())
		if d := differences(saved, now); len(d) > 0 {
			t.Fatalf("the backup did not bring everything back:\n%s", strings.Join(d, "\n"))
		}
		t.Logf("PROVED: after the restore %s", total(now))
		h.again(t, home.version)
		h.shutDown()
	})
}

func (s *oldServer) image() string {
	if s.pelican {
		return "ghcr.io/pelican-eggs/yolks:java_" + s.java
	}
	return "ghcr.io/pterodactyl/yolks:java_" + s.java
}

// compare says what did not come along as it was. Two things may differ: Wings
// packs no empty folders, and only whether a file is a program is kept of its
// mode. The installation here leaves a file of its own.
func (s *oldServer) compare(t testing.TB, was, is map[string]file) {
	t.Helper()
	full := map[string]bool{}
	for name, f := range was {
		if f.Kind != "folder" {
			for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
				full[dir] = true
			}
		}
	}
	var empty []string
	bad := 0
	for _, name := range slices.Sorted(maps.Keys(was)) {
		a := was[name]
		b, ok := is[name]
		if a.Kind == "folder" && !ok && !full[name] {
			empty = append(empty, name)
			continue
		}
		a.Mode, b.Mode = 0, 0
		if inside, ok := strings.CutPrefix(a.Target, "/home/container/"); ok {
			a.Target, _ = filepath.Rel(filepath.Dir("/"+name), "/"+inside)
		}
		if a != b {
			bad++
			if bad <= 20 {
				t.Errorf("%s: %s was %+v and is %+v", s.version, name, a, b)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(is)) {
		if _, ok := was[name]; !ok && name != ".game-version" {
			bad++
			t.Errorf("%s: %s is new", s.version, name)
		}
	}
	delete(is, ".game-version")
	if len(empty) > 0 {
		t.Logf("DIFFERS: Wings packs no empty folders, so these did not come along: %s", strings.Join(empty, ", "))
	}
	if bad == 0 && total(was) == total(is) {
		t.Logf("PROVED: server of %s, before and after the move: %s", s.version, total(is))
	} else {
		t.Errorf("server of %s: before %s, after %s", s.version, total(was), total(is))
	}
}
