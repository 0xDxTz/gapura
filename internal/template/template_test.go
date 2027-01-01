package template

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

const sample = `id: demo-game
name: Demo
game: Demo
category: sandbox
description: A demo.
version: 1
variables:
  - { key: LEVEL, name: Level, type: int, default: "3", min: 1, max: 9 }
  - { key: MODE, name: Mode, type: select, options: [easy, hard], default: easy }
  - { key: EULA, name: Accept, type: bool, required: true, default: "false" }
  - { key: TITLE, name: Title, type: string, pattern: "[a-z ]+", max: 10 }
  - { key: CORE, name: Core, type: string, default: x, admin_only: true }
ports:
  - { name: game, protocol: udp, default: 7777 }
limits: { memory_mb: 512 }
install:
  script: |
    echo "installing $MODE"

    echo done
start: ./demo -port {{PORT}} -level {{ LEVEL }}
stop: { command: quit }
`

func TestExpand(t *testing.T) {
	vars := map[string]string{"A": "1", "B": "{{A}}", "E": ""}
	for in, want := range map[string]string{
		"{{A}} {{ A }} {{\tA}}": "1 1 1",
		"{{B}}":                 "{{A}}",
		"[{{E}}] {{NOPE}} {A}":  "[] {{NOPE}} {A}",
		"{{{A}}}":               "{1}",
		"{{A B}} {{}} ${A}":     "{{A B}} {{}} ${A}",
	} {
		if got := Expand(in, vars); got != want {
			t.Errorf("Expand(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzExpand(f *testing.F) {
	f.Add("x {{A}} {{ B }}", "{{A}}")
	f.Fuzz(func(t *testing.T, s, value string) {
		if got := Expand(s, nil); got != s {
			t.Fatalf("no variables, but %q became %q", s, got)
		}
		marker := "\x00"
		if strings.Contains(s, marker) {
			return
		}
		got := Expand(s, map[string]string{"A": marker})
		if want := strings.ReplaceAll(got, marker, value); Expand(s, map[string]string{"A": value}) != want {
			t.Fatalf("value %q was not inserted literally into %q", value, s)
		}
	})
}

func TestParseAndMarshal(t *testing.T) {
	tpl, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Marshal(tpl)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "script: |\n") {
		t.Errorf("the script is not a block scalar:\n%s", out)
	}
	again, err := Parse(out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if again.Install.Script != tpl.Install.Script || again.Start != tpl.Start || len(again.Variables) != 5 {
		t.Errorf("template changed after a round trip:\n%s", out)
	}
}

// The web client iterates over these lists without checking for null.
func TestListsAreNeverNull(t *testing.T) {
	const bare = `{id: x, name: X, game: X, category: generic, description: X, version: 1,
  ports: [{name: game, protocol: tcp, default: 1}], limits: {memory_mb: 1}, install: {script: ""}, start: x, stop: {signal: SIGINT}}`
	parsed, err := Parse([]byte(bare))
	if err != nil {
		t.Fatal(err)
	}
	imported, warnings, err := ImportEgg([]byte(`{"name": "X", "startup": "./x", "config": {"stop": "^C"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if warnings == nil {
		t.Error("warnings is nil")
	}
	for name, tpl := range map[string]Template{"Parse": parsed, "ImportEgg": imported} {
		b, err := json.Marshal(tpl)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(b, &fields); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"variables", "ports", "files"} {
			if !strings.HasPrefix(string(fields[key]), "[") {
				t.Errorf("%s: %s is %s, want a list", name, key, fields[key])
			}
		}
	}
}

func TestParseReportsLines(t *testing.T) {
	tests := []struct{ name, old, new, want string }{
		{"unknown field", "version: 1", "verison: 1", "line 6: unknown field"},
		{"syntax", "limits: { memory_mb: 512 }", "limits: { memory_mb: 512", "line 1"},
		{"wrong type", "version: 1", "version: one", "line 6:"},
		{"bad default", `default: "3"`, `default: "30"`, "line 8: variables[0].default: This must be between 1 and 9."},
		{"bad regex", `"[a-z ]+"`, `"[a-z"`, "line 11: variables[3].pattern: is not a valid regular expression"},
		{"typo in start", "{{PORT}}", "{{PROT}}", "line 21: start: {{PROT}} is neither"},
		{"missing field", "name: Demo\n", "", "name: is required"},
		{"placeholder in script", "$MODE", "{{MODE}}", "install.script: use \"$KEY\""},
		{"reserved key", "key: CORE", "key: PATH", "line 12: variables[4].key: PATH is a reserved name"},
		{"no stop", "{ command: quit }", "{}", "stop: needs a command or a signal"},
		{"alias", "stop: { command: quit }", "stop: *x", "line 22: YAML aliases"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := strings.Replace(sample, tt.old, tt.new, 1)
			if src == sample {
				t.Fatal("the test changed nothing")
			}
			_, err := Parse([]byte(src))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got  %v\nwant %s", err, tt.want)
			}
		})
	}
}

func TestParseSurvivesHostileInput(t *testing.T) {
	for name, src := range map[string]string{
		"deep flow":     strings.Repeat("[", 200_000),
		"deep sequence": strings.Repeat("- ", 100_000) + "a",
		"deep mapping":  strings.Repeat("? ", 100_000) + "a",
		"empty":         "",
		"two documents": sample + "---\n" + sample,
		"huge":          strings.Repeat("#", maxTemplateBytes+1),
	} {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestValidatePorts(t *testing.T) {
	tpl, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	port := func(name string, def, offset int) Port {
		return Port{Name: name, Protocol: "udp", Default: def, Offset: offset}
	}
	tpl.Ports = []Port{port("game", 2456, 0), port("query", 2457, 1), port("low", 2455, -1), port("rcon", 25575, 0)}
	if err := tpl.Validate(); err != nil {
		t.Error(err)
	}
	for want, ports := range map[string][]Port{
		"ports[0].offset":  {port("game", 2456, 1)},
		"must be 2457":     {port("game", 2456, 0), port("query", 2458, 1)},
		"already used":     {port("game", 2456, 0), port("a", 2457, 1), port("b", 2457, 1)},
		"ports[1].default": {port("game", 65535, 0), port("query", 65536, 1)},
		"used twice":       {port("game", 2456, 0), port("game", 2457, 0)},
	} {
		tpl.Ports = ports
		if err := tpl.Validate(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: got %v, want %q", ports, err, want)
		}
	}
}

func TestValidateEvidence(t *testing.T) {
	tpl, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		verified       bool
		evidence, want string
	}{
		{false, "", ""},
		{true, "", ""}, // as templates said it before there were levels
		{true, "joined", ""},
		{true, "works", "evidence: must be one of"},
		{false, "starts", "evidence: needs verified"},
	} {
		tpl.Verified, tpl.Evidence = c.verified, c.evidence
		if err := tpl.Validate(); (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func TestValidateWhatIsKnownAboutPorts(t *testing.T) {
	tpl, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	tpl.Ready.Regex = "Done"
	for _, c := range []struct {
		protocol, listens string
		free              bool
		want              string
	}{
		{"both", "tcp", true, ""},
		{"both", "both", false, ""},
		{"udp", "udp", false, ""},
		{"tcp", "", true, ""},
		{"tcp", "udp", false, "ports[0].listens: must be tcp"},
		{"tcp", "both", false, "ports[0].listens: must be tcp"},
		{"both", "yes", false, "ports[0].listens: must be one of"},
		{"udp", "", true, "ports[0].must_be_free: is only for tcp"},
	} {
		tpl.Ports = []Port{{Name: "game", Protocol: c.protocol, Default: 1, Listens: c.listens, MustBeFree: c.free}}
		if err := tpl.Validate(); (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	tpl.Ready.Regex = ""
	tpl.Ports = []Port{{Name: "game", Protocol: "tcp", Default: 1, Listens: "tcp"}}
	if err := tpl.Validate(); err == nil || !strings.Contains(err.Error(), "ports[0].listens: needs ready.regex") {
		t.Error(err)
	}
}

func TestWithPortsOf(t *testing.T) {
	old := Template{Ports: []Port{{Name: "game", Protocol: "both", Default: 5}, {Name: "query", Protocol: "udp"}}}
	got := old.WithPortsOf(Template{Ports: []Port{{Name: "query", Protocol: "tcp", Listens: "tcp"}, {Name: "game", Protocol: "both", Default: 9, Listens: "tcp", MustBeFree: true}}})
	want := []Port{{Name: "game", Protocol: "both", Default: 5, Listens: "tcp", MustBeFree: true}, {Name: "query", Protocol: "udp"}}
	if !slices.Equal(got.Ports, want) || old.Ports[0].MustBeFree {
		t.Errorf("%+v, %+v", got.Ports, old.Ports)
	}
}

func TestValidateLabels(t *testing.T) {
	for labels, ok := range map[string]bool{
		"type: select, options: [easy, hard], labels: {hard: Very hard}": true,
		"type: select, options: [easy, hard], labels: {medium: Medium}":  false,
		"type: string, labels: {easy: Easy}":                             false,
	} {
		src := strings.Replace(sample, "type: select, options: [easy, hard]", labels, 1)
		if _, err := Parse([]byte(src)); (err == nil) != ok {
			t.Errorf("%s: %v", labels, err)
		} else if !ok && !strings.Contains(err.Error(), "line 9: variables[1].labels") {
			t.Errorf("%s: unexpected message %v", labels, err)
		}
	}
}

func TestValidateAddons(t *testing.T) {
	const good = "addons: { kind: plugin, dir: plugins, loaders: [paper, spigot], hangar: PAPER, version_file: .game-version }\n"
	if _, err := Parse([]byte(sample + good)); err != nil {
		t.Error(err)
	}
	for old, bad := range map[string]string{
		"kind: plugin": "kind: shader", "dir: plugins": "dir: ../plugins", "[paper, spigot]": "[]",
		"spigot": "Spigot!", "hangar: PAPER": "hangar: paper", ".game-version": "/etc/passwd",
	} {
		if _, err := Parse([]byte(sample + strings.Replace(good, old, bad, 1))); err == nil || !strings.Contains(err.Error(), "line 23: addons.") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestValidateFiles(t *testing.T) {
	tpl, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []ConfigFile{
		{Path: "/etc/passwd", Format: "ini", Set: map[string]string{"a": "b"}},
		{Path: "a/../../b", Format: "ini", Set: map[string]string{"a": "b"}},
		{Path: "..", Format: "ini", Set: map[string]string{"a": "b"}},
		{Path: "a", Format: "xml", Set: map[string]string{"a": "b"}},
		{Path: "a", Format: "ini"},
		{Path: "a", Format: "text", Set: map[string]string{"# port": "port 1"}},
		{Path: "a", Format: "ini", Set: map[string]string{"a": "{{NOPE}}"}},
		{Path: "a", Format: "ini", Set: map[string]string{"a": "b"}, Keep: []string{"b"}},
	} {
		tpl.Files = []ConfigFile{f}
		if tpl.Validate() == nil {
			t.Errorf("%+v should not validate", f)
		}
	}
}

func TestCheckVariables(t *testing.T) {
	tpl, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		admin  bool
		values map[string]string
		bad    []string
	}{
		{"defaults leave the EULA to the user", false, nil, []string{"EULA"}},
		{"fine", false, map[string]string{"EULA": "true", "LEVEL": " 07 ", "TITLE": "my world"}, nil},
		{"every rule", false, map[string]string{"EULA": "maybe", "LEVEL": "10", "MODE": "x", "TITLE": "NO", "CORE": "y", "WHAT": "1"},
			[]string{"EULA", "LEVEL", "MODE", "TITLE", "CORE", "WHAT"}},
		{"not a number, too long, two lines", true, map[string]string{"EULA": "true", "LEVEL": "1.5", "TITLE": "abcdefghijkl", "CORE": "a\nb"},
			[]string{"LEVEL", "TITLE", "CORE"}},
		{"unchanged admin value", false, map[string]string{"EULA": "true", "CORE": "x"}, nil},
		{"admin", true, map[string]string{"EULA": "true", "CORE": "y"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clean, fields := tpl.CheckVariables(tt.values, tt.admin)
			for _, key := range tt.bad {
				if fields[key] == "" {
					t.Errorf("%s has no message", key)
				}
			}
			if len(fields) != len(tt.bad) {
				t.Errorf("fields = %v, want %v", fields, tt.bad)
			}
			if len(tt.bad) == 0 && len(clean) != len(tpl.Variables) {
				t.Errorf("clean is incomplete: %v", clean)
			}
		})
	}
	clean, _ := tpl.CheckVariables(tests[1].values, false)
	want := map[string]string{"EULA": "true", "LEVEL": "7", "TITLE": "my world", "MODE": "easy", "CORE": "x"}
	if !maps.Equal(clean, want) {
		t.Errorf("clean = %v, want %v", clean, want)
	}

	// Editing a server where an admin already changed the admin-only setting.
	cur := map[string]string{"EULA": "true", "CORE": "special"}
	if _, fields := tpl.WithDefaults(cur).CheckVariables(map[string]string{"CORE": "special", "LEVEL": "2"}, false); len(fields) > 0 {
		t.Errorf("an unchanged admin-only value was refused: %v", fields)
	}
	if _, fields := tpl.WithDefaults(cur).CheckVariables(map[string]string{"CORE": "x"}, false); fields["CORE"] == "" {
		t.Error("a member could reset an admin-only value")
	}
}

func TestPortsForPlayers(t *testing.T) {
	list, err := Catalog()
	if err != nil {
		t.Fatal(err)
	}
	// What a stranger must not be able to knock on, in the whole catalog.
	internal := map[string]bool{"ark-survival-evolved rcon": true, "palworld rest": true, "rust rcon": true, "seven-days-to-die telnet": true, "teamspeak query": true}
	for _, tpl := range list {
		for _, p := range tpl.Ports {
			if got := tpl.ForPlayers(p.Name, p.Protocol); got == internal[tpl.ID+" "+p.Name] {
				t.Errorf("%s %s: for players = %v", tpl.ID, p.Name, got)
			}
		}
	}
	old := Template{Ports: []Port{{Name: "game"}, {Name: "rcon"}, {Name: "web_admin"}, {Name: "query"}, {Name: "steam"}}} // made before ports could be internal
	for name, want := range map[string]bool{"game": true, "rcon": false, "web_admin": false, "steam": true} {
		if old.ForPlayers(name, "both") != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
	if old.ForPlayers("query", "tcp") || !old.ForPlayers("query", "udp") {
		t.Error("query is for server lists over UDP and an admin console over TCP")
	}
	// Names that eggs of others bring along: the console of FiveM, of Killing Floor 2, and so on.
	for _, name := range []string{"txadmin", "webadmin", "webrcon", "adminconsole", "rconx"} {
		if old.ForPlayers(name, "both") {
			t.Errorf("%s would be open to the internet", name)
		}
	}
	// Imported ports have both protocols, and over TCP this one runs a TeamSpeak server.
	for protocol, want := range map[string]string{"both": "udp", "udp": "udp", "tcp": ""} {
		if got := old.PlayerProtocol("query", protocol); got != want {
			t.Errorf("query over %s: players get %q", protocol, got)
		}
	}
	if got := old.PlayerProtocol("game", "both"); got != "both" {
		t.Errorf("the game itself: %q", got)
	}
}
