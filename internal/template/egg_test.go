package template

import (
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// Real eggs of every format version, compared with a reviewed conversion.
func TestImportEggGolden(t *testing.T) {
	files, err := filepath.Glob("testdata/eggs/*-*")
	if err != nil || len(files) == 0 {
		t.Fatal("no eggs", err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, ".golden") {
			continue
		}
		t.Run(filepath.Base(file), func(t *testing.T) {
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			tpl, warnings, err := ImportEgg(src)
			if err != nil {
				t.Fatal(err)
			}
			out, err := Marshal(tpl)
			if err != nil {
				t.Fatal(err)
			}
			again, err := Parse(out)
			if err != nil {
				t.Fatalf("the result cannot be read back: %v", err)
			}
			if !reflect.DeepEqual(again.Variables, tpl.Variables) || again.Start != tpl.Start {
				t.Error("the result changed after being written and read")
			}
			checkShell(t, "bash", tpl.Install.Script)
			checkShell(t, "sh", tpl.Start)

			got := string(out) + "# Warnings:\n"
			for _, w := range warnings {
				got += "# - " + w + "\n"
			}
			golden := file + ".golden"
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("result differs from %s (go test -run Golden -update rewrites it):\n%s", golden, got)
			}
		})
	}
}

func TestImportEggDetails(t *testing.T) {
	src := `{
  "meta": {"version": "PTDL_v2"}, "name": "Odd one", "description": null, "features": null,
  "docker_images": [],
  "startup": "./srv -p {{SERVER_PORT}} -q {{QUERY_PORT}} -n \"{{SERVER_NAME}}\" -m {{MISSING}} $( [[ \"$VAC\" == \"1\" ]] && echo -vac )",
  "config": {
    "files": "{\"a.yml\":{\"parser\":\"yml\",\"find\":{\"list[0].host\":\"0.0.0.0:{{server.build.default.port}}\",\"x.*.y\":\"1\",\"when\":{\"a\":\"b\"}}},\"b.xml\":{\"parser\":\"xml\",\"find\":{\"a\":\"b\"}},\"c.ini\":{\"parser\":\"ini\",\"find\":{\"[a.b].c\":\"{{server.build.env.lower}}\",\"d.e\":5}}}",
    "startup": {"done": ["ready (1)", "regex:^up [0-9]+$"]}, "stop": "^^C"
  },
  "scripts": {"installation": {"script": "#!/bin/ash\r\napt update && apt -y install \\\r\n  jq mono && echo hi\r\ncd /mnt/server\r\nexport SERVER_NAME=x\r\necho $SERVER_NAME ${SERVER_MEMORY} {{SERVER_PORT}} /mnt/server2\r\n"}},
  "variables": [
    {"name": "Q", "env_variable": "QUERY_PORT", "default_value": 27016, "user_editable": 1, "rules": "required|numeric"},
    {"name": "N", "env_variable": "SERVER_NAME", "default_value": "a", "user_editable": true, "rules": ["required", "string", "max:9"]},
    {"name": "Vac", "env_variable": "VAC", "default_value": "1", "user_editable": "true", "rules": "required|boolean"},
    {"name": "On", "env_variable": "ON", "default_value": "false", "user_editable": true, "rules": "required|boolean"},
    {"name": "R", "env_variable": "RE", "default_value": "a|b", "user_editable": true, "rules": "required|regex:/^(a\\|b|c)$/i|max:5"},
    {"name": "L", "env_variable": "LOOK", "default_value": "", "user_editable": true, "rules": "nullable|regex:/^(?!x).*$/"},
    {"name": "Low", "env_variable": "lower", "default_value": "3", "user_editable": false, "rules": "required|integer|between:1,5"},
    {"name": "Lib", "env_variable": "LD_LIBRARY_PATH", "default_value": "/home/container/lib", "user_editable": false, "rules": "string"}
  ]}`
	tpl, warnings, err := ImportEgg([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	vars := map[string]Variable{}
	for _, v := range tpl.Variables {
		vars[v.Key] = v
	}
	check := func(what string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\ngot  %#v\nwant %#v", what, got, want)
		}
	}
	check("start", tpl.Start, `exec bash -c './srv -p ${PORT} -q ${PORT_QUERY} -n "${GAME_SERVER_NAME}" -m ${MISSING} $( [[ "$VAC" == "1" ]] && echo -vac )'`)
	check("ports", tpl.Ports, []Port{
		{Name: "game", Protocol: "both", Default: 27015}, {Name: "query", Protocol: "both", Default: 27016},
	})
	check("stop", tpl.Stop.Signal, "SIGINT")
	check("ready", tpl.Ready.Regex, `ready \(1\)|^up [0-9]+$`)
	check("env", tpl.Env, map[string]string{"LD_LIBRARY_PATH": "./lib", "lower": "{{LOWER}}"})
	check("files", tpl.Files, []ConfigFile{
		{Path: "a.yml", Format: "yaml", Set: map[string]string{"list.0.host": "0.0.0.0:{{PORT}}"}},
		{Path: "c.ini", Format: "ini", Create: true, Set: map[string]string{"a.b.c": "{{LOWER}}", "d.e": "5"}},
	})
	check("numbers and booleans", []any{vars["VAC"].Options, vars["ON"].Type, *vars["LOWER"].Max, vars["LOWER"].AdminOnly, vars["RE"].Pattern},
		[]any{[]string{"1", "0"}, "bool", 5, true, `(?i)^(a\|b|c)$`})
	if _, ok := vars["MISSING"]; !ok {
		t.Error("a variable that is used but not defined was not added")
	}
	for _, want := range []string{"echo hi\n", `cd ${SERVER_DIR}` + "\n", "export GAME_SERVER_NAME=x\n", "echo $GAME_SERVER_NAME ${MEMORY_MB} ${PORT} /mnt/server2\n"} {
		if !strings.Contains(tpl.Install.Script, want) {
			t.Errorf("the script lacks %q:\n%s", want, tpl.Install.Script)
		}
	}
	all := strings.Join(warnings, "\n")
	for _, want := range []string{"mono", "MISSING is used", `"xml"`, "LOOK", "wildcards", "conditional", "query"} {
		if !strings.Contains(all, want) {
			t.Errorf("no warning mentions %s:\n%s", want, all)
		}
	}
}

// Pterodactyl runs start commands with bash, where [ accepts ==. In sh it is an error.
// The stock egg for Paper as the API of Pterodactyl tells it: without features,
// and without a word about Minecraft.
func TestImportEggKnowsMinecraft(t *testing.T) {
	egg := func(image, file string) Template {
		t.Helper()
		out, _, err := ImportEgg([]byte(`{"name":"Paper","description":"High performance Spigot fork.","startup":"java -jar server.jar",
			"docker_images":{"x":"` + image + `"},"config":{"files":{"` + file + `":{"parser":"properties","find":{"server-port":"{{server.build.default.port}}"}}},"stop":"stop"}}`))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if p := egg("ghcr.io/pterodactyl/yolks:java_25", "server.properties"); p.Category != "minecraft" || p.Query == nil || p.Query.Type != "minecraft" {
		t.Errorf("category %q, query %+v", p.Category, p.Query)
	}
	if p := egg("ghcr.io/pterodactyl/yolks:java_25", "bot.properties"); p.Category != "generic" || p.Query != nil {
		t.Errorf("a bot in Java became %q, query %+v", p.Category, p.Query)
	}
	if p := egg("ghcr.io/pterodactyl/yolks:debian", "server.properties"); p.Category != "generic" || p.Query != nil {
		t.Errorf("a program without Java became %q, query %+v", p.Category, p.Query)
	}
}

func TestImportEggKeepsBash(t *testing.T) {
	tpl, _, err := ImportEgg([]byte(`{"name": "x", "startup": "./srv $( [ \"$ADMIN\" == \"1\" ] || printf %s +exec )",
		"variables": [{"name": "Admin", "env_variable": "ADMIN", "default_value": "0", "rules": "required|boolean"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := `exec bash -c './srv $( [ "$ADMIN" == "1" ] || printf %s +exec )'`; tpl.Start != want {
		t.Errorf("got  %s\nwant %s", tpl.Start, want)
	}
}

func TestImportEggRefusesOtherFiles(t *testing.T) {
	for _, src := range []string{"", "{", "[]", "hello", `{"name": "x"}`, `{"name": {}, "startup": "x"}`, "a: [", strings.Repeat("{\"a\":", 20_000), strings.Repeat("[", 100_000), sample} {
		if _, _, err := ImportEgg([]byte(src)); err == nil {
			t.Errorf("%.40q was accepted", src)
		}
	}
}

func FuzzImportEgg(f *testing.F) {
	files, _ := filepath.Glob("testdata/eggs/*-*")
	for _, file := range files {
		if b, err := os.ReadFile(file); err == nil {
			f.Add(b)
		}
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		tpl, _, err := ImportEgg(b)
		if err != nil {
			return
		}
		out, err := Marshal(tpl)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(out); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	})
}
