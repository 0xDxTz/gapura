package node

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/platform/platformtest"
	"github.com/0xDxTz/gapura/internal/template"
)

func TestGuests(t *testing.T) {
	const (
		on     = "#Minecraft server properties\nmotd=a=b\nwhite-list=true\n"
		listed = `[{"uuid":"0-0","name":"Dxtz"}]`
		ops    = `[{"uuid":"0-1","name":"Admin","level":4}]`
	)
	for name, tc := range map[string]struct {
		props, whitelist, ops string // "" = no such file
		forced, fill          map[string]string
		yes, no               string
	}{
		"listed, any case":           {on, listed, ops, nil, nil, "dXTZ Admin", "Stranger"},
		"enforced only":              {"enforce-whitelist = TRUE\r\n", listed, "[]", nil, nil, "Dxtz", "Admin"},
		"empty list":                 {on, "[]", ops, nil, nil, "Admin", "Dxtz"},
		"off":                        {"white-list=false\n", listed, ops, nil, nil, "Stranger", ""},
		"no properties":              {"", listed, ops, nil, nil, "Stranger", ""},
		"no whitelist":               {on, "", ops, nil, nil, "Stranger", ""},
		"no operators":               {on, listed, "", nil, nil, "Stranger", ""},
		"broken whitelist":           {on, `[{"name":`, ops, nil, nil, "Stranger", ""},
		"huge whitelist":             {on, listed + strings.Repeat(" ", maxGuestList), ops, nil, nil, "Stranger", ""},
		"turned on in the settings":  {"white-list=false\n", listed, ops, map[string]string{"white-list": "true"}, nil, "Dxtz", "Stranger"},
		"turned off there":           {on, listed, ops, map[string]string{"white-list": "false"}, nil, "Stranger", ""},
		"on, and the file is silent": {"motd=x\n", listed, ops, nil, map[string]string{"white-list": "true"}, "Dxtz", "Stranger"},
		"off, but turned on in-game": {on, listed, ops, nil, map[string]string{"white-list": "false"}, "Dxtz", "Stranger"},
	} {
		dir := t.TempDir()
		for file, text := range map[string]string{"server.properties": tc.props, "whitelist.json": tc.whitelist, "ops.json": tc.ops} {
			if text != "" {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
		var g guests
		g.set(volume.Volume{Dir: dir}, tc.forced, tc.fill)
		for range 2 { // fresh, and from memory
			for _, player := range strings.Fields(tc.yes) {
				if !g.mayWake(player) {
					t.Errorf("%s: %s may not wake it", name, player)
				}
			}
			for _, player := range strings.Fields(tc.no) {
				if g.mayWake(player) {
					t.Errorf("%s: %s may wake it", name, player)
				}
			}
		}
	}
}

// A game controls these files. They can neither block the node nor lead it out.
func TestGuestsHostileFiles(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "whitelist.json")
	os.WriteFile(outside, []byte(`[]`), 0o600)
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("white-list=true"), 0o600)
	os.WriteFile(filepath.Join(dir, "ops.json"), []byte(`[]`), 0o600)
	list := filepath.Join(dir, "whitelist.json")
	var g guests
	g.set(volume.Volume{Dir: dir}, nil, nil)
	answer := func() bool {
		t.Helper()
		done := make(chan bool, 1)
		go func() { done <- g.mayWake("dxtz") }()
		select {
		case yes := <-done:
			return yes
		case <-time.After(5 * time.Second):
			t.Fatal("blocked")
			return false
		}
	}
	if err := platformtest.Mkfifo(list, 0o600); err != nil {
		t.Fatal(err)
	}
	if !answer() {
		t.Error("a pipe counts as unreadable")
	}
	os.Remove(list)
	os.Symlink(outside, list)
	if !answer() {
		t.Error("a link that leads out was followed")
	}
	os.Remove(list)
	os.WriteFile(list, []byte(`[]`), 0o600)
	if answer() {
		t.Error("the new list was not read")
	}
	os.WriteFile(list, []byte(`[{"name":"dxtz"}]`), 0o600)
	if !answer() {
		t.Error("the change was not noticed")
	}
}

func TestOnlyInvitedPlayersWake(t *testing.T) {
	const port = 22408
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("invited")
	sp := javaSpec(t, id, port)
	sp.Template.Files = []template.ConfigFile{{Path: "server.properties", Format: "properties", Create: true, Set: map[string]string{"white-list": "{{WHITELIST}}"}}}
	sp.Template.Variables = []template.Variable{{Key: "WHITELIST", Name: "Only invited players", Type: "bool", Default: "false"}}
	sp.Variables = map[string]string{"WHITELIST": "true"}
	h.create(sp)
	h.power(id, "start") // writes server.properties
	h.waitState(id, running)
	h.power(id, "stop")
	h.waitState(id, offline)
	list := h.n.path("volumes", id, "whitelist.json")
	os.WriteFile(list, []byte(`[]`), 0o600)
	os.WriteFile(h.n.path("volumes", id, "ops.json"), []byte(`[]`), 0o600)
	h.doze(id)
	const no = "You are not white-listed on this server!"
	if got := join(t, port, "dxtz"); got != no {
		t.Errorf("told %q", got)
	}
	os.WriteFile(list, []byte(`[{"name":"DXTZ"}]`), 0o600) // edited in the file manager
	if got := join(t, port, "dxtz"); !strings.Contains(got, "Join once more") {
		t.Errorf("told %q", got)
	}
	if got := join(t, port, "Stranger"); got != no {
		t.Errorf("told %q", got)
	}
	h.waitState(id, sleeping)
	sp.Variables = map[string]string{"WHITELIST": "false"} // in the settings, not yet in the file
	h.must("PUT", "/v1/servers/"+id, sp)
	join(t, port, "Stranger")
	join(t, port, "Stranger")
	h.waitState(id, running)
}

// "whitelist on" in the console must not be undone by the next start, least of
// all by one that happens while nobody looks.
func TestWhitelistChangedInTheGameStays(t *testing.T) {
	const port = 22409
	dir := t.TempDir()
	h := start(t, dir, "")
	id := newID("kept")
	props := filepath.Join(dir, "node", "volumes", id, "server.properties")
	sp := javaSpec(t, id, port)
	// The template of a server from before "keep" existed.
	sp.Template.Files = []template.ConfigFile{{Path: "server.properties", Format: "properties", Create: true, Set: map[string]string{"white-list": "{{WHITELIST}}", "motd": "{{MOTD}}"}}}
	sp.Template.Variables = []template.Variable{{Key: "WHITELIST", Name: "Only invited players", Type: "bool", Default: "false"}, {Key: "MOTD", Name: "Motd", Type: "string"}}
	sp.Variables = map[string]string{"WHITELIST": "false", "MOTD": "ours"}
	inFile := func(when, list string) {
		t.Helper()
		b, err := os.ReadFile(props)
		if want := "motd=ours\nwhite-list=" + list + "\n"; err != nil || string(b) != want {
			t.Fatalf("%s: %q %v, want %q", when, b, err, want)
		}
	}
	inGame := func(list string) {
		t.Helper()
		if err := os.WriteFile(props, []byte("motd=theirs\nwhite-list="+list+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func() {
		t.Helper()
		h.power(id, "start")
		h.waitState(id, running)
	}
	stop := func() {
		t.Helper()
		h.power(id, "stop")
		h.waitState(id, offline)
	}
	set := func(list string) {
		sp.Variables = map[string]string{"WHITELIST": list, "MOTD": "ours"}
		h.must("PUT", "/v1/servers/"+id, sp)
	}

	h.create(sp)
	run()
	inFile("the first start", "false")
	inGame("true")
	stop()
	run()
	inFile("a restart", "true")
	stop()
	h.leave() // and a new node process
	h = start(t, dir, "")
	defer func() { h.finish() }()
	h.doze(id)
	join(t, port, "dxtz")
	join(t, port, "dxtz")
	h.waitState(id, running)
	inFile("a sleep", "true")
	stop()

	set("true")
	run()
	stop()
	inGame("false")
	set("false")
	run()
	inFile("the setting is off, as in the game", "false")
	stop()
	inGame("false")
	set("true")
	run()
	inFile("turned on in the panel", "true")
	inGame("false")
	stop()
	run()
	inFile("off again in the game", "false")
	stop()

	h.must("POST", "/v1/servers/"+id+"/install", nodeapi.InstallRequest{})
	h.waitState(id, offline)
	run()
	inFile("installed over it", "false")
	stop()
	h.must("POST", "/v1/servers/"+id+"/install", nodeapi.InstallRequest{Wipe: true})
	h.waitState(id, offline)
	run()
	inFile("everything deleted", "true")
	stop()

	// A server from before: only its file knows.
	s, _ := h.n.server(id)
	s.remember(nil)
	inGame("false")
	run()
	inFile("an older server", "false")
	stop()
	set("false")
	run()
	stop()
	set("true")
	run()
	inFile("an older server, turned on since", "true")
	stop()

	set("false")
	sp.Moving = true
	h.must("PUT", "/v1/servers/"+id, sp)
	inFile("turned off, and then moved", "false")
	if err := h.n.MovedIn(id, nodeapi.WorldState{}); err != nil { // what the other node does
		t.Fatal(err)
	}
	inGame("true")
	sp.Moving = false
	h.must("PUT", "/v1/servers/"+id, sp)
	run()
	inFile("on the other node", "true")
}

// What the invitation says about who may join is what the game does.
func TestAllowList(t *testing.T) {
	java := template.ConfigFile{Path: "server.properties", Format: "properties", Create: true, Keep: []string{"white-list"}, Set: map[string]string{"white-list": "{{WHITELIST}}"}}
	bedrock := java
	bedrock.Keep, bedrock.Set = []string{"allow-list"}, map[string]string{"allow-list": "{{WHITELIST}}"}
	run := &operation{Kind: shim.KindRun}
	for name, tc := range map[string]struct {
		query, file, setting string
		op                   *operation
		last                 string // what the last start wrote, "" = there was none
		want                 string
	}{
		"before the first start":           {"minecraft", "", "true", nil, "", "on"},
		"the same, open":                   {"minecraft", "", "false", nil, "", "off"},
		"runs as set":                      {"minecraft", "white-list=true\n", "true", run, "true", "on"},
		"whitelist on, typed in the game":  {"minecraft", "white-list=true\n", "false", run, "false", "on"},
		"and after it stopped":             {"minecraft", "white-list=true\n", "false", nil, "false", "on"},
		"whitelist off, typed in the game": {"minecraft", "white-list=false\n", "true", run, "true", "off"},
		"changed here, not restarted":      {"minecraft", "white-list=false\n", "true", run, "false", "off"},
		"changed here while it is stopped": {"minecraft", "white-list=false\n", "true", nil, "false", "on"},
		"the running game does not say":    {"minecraft", "motd=x\n", "true", run, "true", ""},
		"only enforced":                    {"minecraft", "white-list=false\nenforce-whitelist=true\n", "false", run, "false", ""},
		"nonsense":                         {"minecraft", "white-list=maybe\n", "false", run, "false", ""},
		"Bedrock":                          {"bedrock", "allow-list=true\n", "false", run, "false", "on"},
		"another game":                     {"source", "white-list=true\n", "true", run, "true", ""},
	} {
		n := &Node{dir: t.TempDir()}
		s := &server{n: n, id: "x"}
		file := java
		if tc.query == "bedrock" {
			file = bedrock
		}
		s.spec.Template = template.Template{Query: &template.Query{Type: tc.query}, Files: []template.ConfigFile{file}}
		s.spec.Variables = map[string]string{"WHITELIST": tc.setting}
		s.saved.Op = tc.op
		s.saved.Written = map[string]map[string]string{}
		if tc.last != "" {
			s.saved.Written["server.properties"] = map[string]string{"white-list": tc.last, "allow-list": tc.last}
		}
		if err := os.MkdirAll(s.volumeDir(), 0o700); err != nil {
			t.Fatal(err)
		}
		if tc.file != "" {
			if err := os.WriteFile(filepath.Join(s.volumeDir(), "server.properties"), []byte(tc.file), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := s.allowList().State; got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
