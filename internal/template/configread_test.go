package template

import (
	"maps"
	"os"
	"testing"
)

func TestReadSettings(t *testing.T) {
	for _, c := range []struct {
		name    string
		file    ConfigFile
		content string
		want    map[string]string
	}{
		{"properties", ConfigFile{Format: "properties", Set: map[string]string{"motd": "{{MOTD}}", "server-port": "{{PORT}}", "max-players": "{{SLOTS}}", "gone": "{{GONE}}", "white-list": "{{WL}}", "fixed": "1"}},
			"#motd=no\nmotd = \\u00A7aHi\\: \\ud83d\\ude00 \\\n   there\nserver-port=1\nmax-players:20\nwhite-list=\nmax-players=30\n",
			map[string]string{"MOTD": "§aHi: 😀 there", "SLOTS": "30", "WL": ""}},
		{"ini", ConfigFile{Format: "ini", Set: map[string]string{"Server.Settings.Name": "{{NAME}}", "world": "../worlds/{{WORLD}}.wld", "other": "x/{{OTHER}}"}},
			"world=../worlds/My World.wld\nother=y/1\nname=no\n[server.settings]\n;Name=no\nname= A name \n",
			map[string]string{"NAME": "A name", "WORLD": "My World"}},
		{"text", ConfigFile{Format: "text", Set: map[string]string{"motd =": `motd = "{{MOTD}}"`, "bind =": `bind = "{{BIND_IP}}:{{PORT}}"`, "slots =": "slots = {{SLOTS}}"}},
			"bind = \"0.0.0.0:1\"\n  motd = \"<green>Hi\"\nslots = 5\r\n", map[string]string{"MOTD": "<green>Hi", "SLOTS": "5"}},
		{"json", ConfigFile{Format: "json", Set: map[string]string{"a.b": "{{NUMBER}}", "a.list.1": `"{{TEXT}}"`, "a.list": "{{LIST}}"}},
			"\ufeff{\"a\":{\"b\":12345678901,\"list\":[1,\"two\"]}}", map[string]string{"NUMBER": "12345678901", "TEXT": "two"}},
		{"yaml", ConfigFile{Format: "yaml", Set: map[string]string{"a.b": "{{FLAG}}", "a.c": "{{NONE}}"}}, "a:\n  b: true\n  c:\n", map[string]string{"FLAG": "true"}},
		{"broken", ConfigFile{Format: "json", Set: map[string]string{"a": "{{A}}"}}, "{", nil},
	} {
		if got := ReadSettings(c.file, []byte(c.content)); !maps.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// What ApplyFile writes must be read back as it was.
func TestReadSettingsReverses(t *testing.T) {
	for format, set := range map[string]map[string]string{"properties": {"k": "{{A}}"}, "ini": {"s.k": "{{A}}"}, "json": {"s.k": "\"{{A}}\""}, "yaml": {"s.k": "\"{{A}}\""}} {
		for _, value := range []string{"", "plain", "with = and: # \\ things", "ünïcödé 😀", "42", "true"} {
			root, dir := openRoot(t)
			f := ConfigFile{Path: "f", Format: format, Create: true, Set: set}
			if _, err := ApplyFile(root, f, map[string]string{"A": value}, nil); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(dir + "/f")
			if err != nil {
				t.Fatal(err)
			}
			if got, ok := ReadSettings(f, b)["A"]; !ok || got != value {
				t.Errorf("%s: %q became %q in %q", format, value, got, b)
			}
		}
	}
}

func TestImportServerEggNames(t *testing.T) {
	_, names, _, err := ImportServerEgg([]byte(`{"name":"X","startup":"./x {{SERVER_PORT}} {{QUERY_PORT}} {{game_mode}} {{DISK_MB}}","variables":[
		{"name":"a","env_variable":"QUERY_PORT","default_value":"27016"},{"name":"b","env_variable":"game_mode"},{"name":"c","env_variable":"PLAIN"},
		{"name":"d","env_variable":"SERVER_PORT"},{"name":"e","env_variable":"PATH"},{"name":"f","env_variable":"DISK_MB"}]}`))
	if want := map[string]string{"QUERY_PORT": "PORT_QUERY", "game_mode": "GAME_MODE", "PLAIN": "PLAIN", "SERVER_PORT": "PORT", "DISK_MB": "GAME_DISK_MB"}; err != nil || !maps.Equal(names, want) {
		t.Errorf("%v %v", names, err)
	}
}
