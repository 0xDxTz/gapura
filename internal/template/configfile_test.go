package template

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"

	"github.com/0xDxTz/gapura/internal/platform/platformtest"
)

func openRoot(t testing.TB) (*os.Root, string) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root, dir
}

func TestApplyFile(t *testing.T) {
	vars := map[string]string{
		"PORT": "25570", "BIND_IP": "0.0.0.0", "NAME": `Bob's "best" #1`, "PASS": "0123", "NUM": "1234", "ON": "true", "EMPTY": "",
	}
	tests := []struct {
		name, format, old, want string
		set                     map[string]string
	}{
		{
			name: "properties keep comments, order and unknown keys", format: "properties",
			set: map[string]string{"server-port": "{{PORT}}", "motd": `{{NAME}} é\`, "new.key": "{{EMPTY}}", "query.port": "{{PORT}}"},
			old: "#Minecraft server properties\nserver-port = 25565\nlevel-name=world\n\n! note\nmotd=long \\\n   continued\nquery.port:1\nquery.port=2\n",
			want: "#Minecraft server properties\nserver-port=25570\nlevel-name=world\n\n! note\nmotd=Bob's \"best\" #1 \\u00e9\\\\\nquery.port=25570\n" +
				"new.key=\n",
		},
		{
			name: "windows line endings and BOM", format: "properties",
			set:  map[string]string{"a": "2"},
			old:  "\xef\xbb\xbfa=1\r\nb=1\r\n",
			want: "\xef\xbb\xbfa=2\r\nb=1\r\n",
		},
		{
			name: "ini", format: "ini",
			set: map[string]string{
				"port": "{{PORT}}", "Server.Name": "{{NAME}}", "Server.New": "1",
				"/Script/Engine.GameSession.MaxPlayers": "8", "Other.x": "y",
			},
			old:  "; top\nport = 1\n\n[server]\n; the name\nname= old\nKeep=1\n\n[Empty]\n",
			want: "; top\nport = 25570\n\n[server]\n; the name\nname= Bob's \"best\" #1\nKeep=1\nNew=1\n\n[Empty]\n\n[/Script/Engine.GameSession]\nMaxPlayers=8\n\n[Other]\nx=y\n",
		},
		{
			name: "text replaces whole lines", format: "text",
			set:  map[string]string{"port ": "port {{PORT}}", "name ": "name {{NAME}}", "gone": "gone"},
			old:  "# port 1\nport 1 // comment\n\t name x\nportal 3",
			want: "# port 1\nport 25570\n\t name Bob's \"best\" #1\nportal 3\n",
		},
		{
			name: "json keeps layout and types", format: "json",
			set: map[string]string{
				"port": "{{PORT}}", "name": "{{NAME}}", "nested.pass": "{{NUM}}", "nested.list.1.on": "{{ON}}",
				"added": "{{NUM}}", "secret": `"{{NUM}}"`, "empty.a.b": "x",
			},
			old: "{\n  \"port\": 1,\n  \"big\": 12345678901234567890, \"name\":\"x\",\n  \"nested\": { \"pass\": \"a\", \"list\": [1, {\"on\": null}] },\n  \"empty\": {}\n}\n",
			want: "{\n  \"secret\": \"1234\",\n  \"added\": 1234,\n  \"port\": 25570,\n  \"big\": 12345678901234567890, \"name\":\"Bob's \\\"best\\\" #1\",\n  \"nested\": { \"pass\": \"1234\", \"list\": [1, {\"on\": true}] },\n" +
				"  \"empty\": {\"a\": {\"b\": \"x\"}}\n}\n",
		},
		{
			name: "yaml keeps comments and types", format: "yaml",
			set: map[string]string{
				"settings.port": "{{PORT}}", "settings.motd": "{{NAME}}", "settings.pass": "{{PASS}}", "settings.block": "{{ON}}",
				"settings.new.deep": "1", "listeners.0.host": "{{BIND_IP}}:{{PORT}}", "flow.a": "2", "flow.c": "3",
				"nothing.x": "{{ON}}", "tilde.x": "1", "top": "t", "quoted": "b",
			},
			old: `# head
settings:
  # the port
  port: 25565 # inline
  motd: 'it''s # old'
  pass: "x"   # keep
  block: |
    one

    two
  last: 1

listeners:
- query_port: 1
  host: 0.0.0.0:1
  # after
flow: {a: 1, b: "x, y"}
nothing:
tilde: ~
quoted: "a \" b" # c
`,
			want: `# head
settings:
  new:
    deep: 1
  # the port
  port: 25570 # inline
  motd: "Bob's \"best\" #1"
  pass: "0123"   # keep
  block: "true"
  last: 1

listeners:
- query_port: 1
  host: "0.0.0.0:25570"
  # after
flow: {c: 3, a: 2, b: "x, y"}
nothing:
  x: true
tilde:
  x: 1
quoted: "b" # c
top: "t"
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, dir := openRoot(t)
			file := filepath.Join(dir, "f")
			if err := os.WriteFile(file, []byte(tt.old), 0o640); err != nil {
				t.Fatal(err)
			}
			f := ConfigFile{Path: "f", Format: tt.format, Set: tt.set}
			for range 2 { // a second start must not change anything
				if _, err := ApplyFile(root, f, vars, nil); err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != tt.want {
					t.Fatalf("got\n%s\nwant\n%s", got, tt.want)
				}
			}
			if info, _ := os.Stat(file); info.Mode().Perm() != platformtest.Mode(0o640) {
				t.Errorf("mode became %v", info.Mode())
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Errorf("left files behind: %v", entries)
			}
		})
	}
}

func TestApplyFileCreates(t *testing.T) {
	root, dir := openRoot(t)
	set := map[string]string{"a.b": "1", "c": "x"}
	want := map[string]string{
		"properties": "a.b=1\nc=x\n",
		"ini":        "c=x\n[a]\nb=1\n",
		"json":       "{\n  \"c\": \"x\",\n  \"a\": {\n    \"b\": 1\n  }\n}\n",
		"yaml":       "a:\n  b: 1\nc: \"x\"\n",
	}
	for format, content := range want {
		f := ConfigFile{Path: "deep/er/" + format, Format: format, Set: set}
		if _, err := ApplyFile(root, f, nil, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, f.Path)); err == nil {
			t.Errorf("%s was created without create: true", format)
		}
		f.Create = true
		if _, err := ApplyFile(root, f, nil, nil); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(filepath.Join(dir, f.Path)); string(got) != content {
			t.Errorf("%s: got\n%s\nwant\n%s", format, got, content)
		}
	}
}

func TestApplyFileStaysInside(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("a=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, dir := openRoot(t)
	for link, target := range map[string]string{"file": outside, "dir": filepath.Dir(outside)} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	if err := platformtest.Mkfifo(filepath.Join(dir, "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"file", "dir/secret", "dir/new", "../x", "fifo"} {
		if p == "fifo" && !platformtest.Fifos {
			continue
		}
		f := ConfigFile{Path: p, Format: "properties", Create: true, Set: map[string]string{"a": "2"}}
		if _, err := ApplyFile(root, f, nil, nil); err == nil {
			t.Errorf("%s: expected an error", p)
		}
	}
	if b, _ := os.ReadFile(outside); string(b) != "a=1\n" {
		t.Errorf("file outside the root changed to %q", b)
	}
	if entries, _ := os.ReadDir(filepath.Dir(outside)); len(entries) != 1 {
		t.Errorf("something was created outside: %v", entries)
	}
}

func TestApplyFileRefusesBrokenFiles(t *testing.T) {
	root, dir := openRoot(t)
	tests := []struct{ format, content, key string }{
		{"json", "{\n // comment\n}", "a"},
		{"json", `{"a": [1]}`, "a"},
		{"json", `{"a": 1}`, "a.b"},
		{"json", `{"a": [1]}`, "a.4"},
		{"yaml", "a: [1\n", "a"},
		{"yaml", "a:\n  b: 1\n", "a"},
		{"yaml", "a: &x 1\nb: *x\n", "a"},
	}
	for _, tt := range tests {
		if err := os.WriteFile(filepath.Join(dir, "f"), []byte(tt.content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ApplyFile(root, ConfigFile{Path: "f", Format: tt.format, Set: map[string]string{tt.key: "1"}}, nil, nil); err == nil {
			t.Errorf("%s %q: expected an error", tt.format, tt.content)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "f")); string(b) != tt.content {
			t.Errorf("%s: a file that could not be edited was changed to %q", tt.format, b)
		}
	}
}

// Whatever the file holds, a successful edit must be readable back, stable on
// the next start, and leave the other values alone.
func FuzzApplyFile(f *testing.F) {
	for _, s := range []string{"", "{}", "a: 1\nb: {c: 2}\n", "k = v\n[s]\nk=v\n", `{"k":{"x":[1]}}`, "k:\n- 1\nz: >\n  a\n\n  b\n", "k: 'a\n  b'\nx: 1", "\\\n"} {
		f.Add(s, "k", "value")
	}
	f.Add("a:\n  b: 1", "a.c", "12")
	f.Fuzz(func(t *testing.T, content, key, value string) {
		if strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n") || strings.ContainsAny(value, "\x00\r\n") {
			return
		}
		root, dir := openRoot(t)
		for _, format := range []string{"properties", "ini", "json", "yaml", "text"} {
			set := map[string]string{key: value}
			if format == "text" {
				set[key] = key + value
			}
			cf := ConfigFile{Path: format, Format: format, Set: set}
			var c checker
			if cf.check(&c, "file", func(string, string) {}); len(c.problems) > 0 {
				continue
			}
			file := filepath.Join(dir, format)
			if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := ApplyFile(root, cf, nil, nil); err != nil {
				if b, _ := os.ReadFile(file); string(b) != content {
					t.Fatalf("%s: failed (%v) but changed the file", format, err)
				}
				continue
			}
			once, _ := os.ReadFile(file)
			if format == "json" && !json.Valid(once) && !strings.HasPrefix(content, string(utf8BOM)) {
				t.Fatalf("invalid JSON %q from %q", once, content)
			}
			if format == "yaml" {
				var v any
				if err := yaml.Unmarshal(once, &v); err != nil {
					t.Fatalf("invalid YAML %q from %q", once, content)
				}
			}
			if _, err := ApplyFile(root, cf, nil, nil); err != nil {
				t.Fatalf("%s: second run: %v\n%q", format, err, once)
			}
			if twice, _ := os.ReadFile(file); !reflect.DeepEqual(once, twice) {
				t.Fatalf("%s: not stable: %q then %q (from %q)", format, once, twice, content)
			}
		}
	})
}

func TestApplyFileKeeps(t *testing.T) {
	for _, tt := range []struct {
		name, format, old, setting string
		last                       map[string]string
		want                       string
	}{
		{"nothing changed in the panel", "properties", "k=game\n", "panel", map[string]string{"k": "panel"}, "k=game\n"},
		{"changed in the panel", "properties", "k=game\n", "new", map[string]string{"k": "panel"}, "k=new\n"},
		{"never written", "properties", "k=default\n", "panel", map[string]string{}, "k=panel\n"},
		{"nobody knows", "properties", "k=game\n", "panel", nil, "k=game\n"},
		{"the key is gone", "properties", "x=1\n", "panel", map[string]string{"k": "panel"}, "x=1\nk=panel\n"},
		{"the file is gone", "properties", "", "panel", map[string]string{"k": "panel"}, "k=panel\n"},
		{"nobody knows, the key is gone", "ini", "x=1\n", "panel", nil, "x=1\nk=panel\n"},
		{"ini", "ini", "k = game\n", "panel", map[string]string{"k": "panel"}, "k = game\n"},
		{"json", "json", `{"k": 1}`, "2", map[string]string{"k": "2"}, `{"k": 1}`},
		{"yaml", "yaml", "k: false\n", "true", map[string]string{"k": "true"}, "k: false\n"},
	} {
		root, dir := openRoot(t)
		file := filepath.Join(dir, "f")
		if tt.old != "" {
			if err := os.WriteFile(file, []byte(tt.old), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		f := ConfigFile{Path: "f", Format: tt.format, Create: true, Set: map[string]string{"k": "{{V}}"}, Keep: []string{"k"}}
		written, err := ApplyFile(root, f, map[string]string{"V": tt.setting}, tt.last)
		if got, _ := os.ReadFile(file); err != nil || string(got) != tt.want || !maps.Equal(written, map[string]string{"k": tt.setting}) {
			t.Errorf("%s: %q, remembers %v, %v", tt.name, got, written, err)
		}
	}

	// Servers whose template knows nothing of this.
	set, fill := ConfigFile{Path: "./server.properties", Set: map[string]string{"white-list": "a", "allow-list": "b", "enforce-whitelist": "c", "motd": "d"}}.Pending(nil, nil)
	if len(set) != 1 || set["motd"] != "d" || len(fill) != 3 {
		t.Errorf("sets %v, fills %v", set, fill)
	}
}
