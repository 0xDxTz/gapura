package template

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func checkShell(t *testing.T, shell, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return // the scripts are the same everywhere
	}
	cmd := exec.Command(shell, "-n")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%s -n: %v\n%s", shell, err, out)
	}
}

func TestDocumentedExample(t *testing.T) {
	doc, err := os.ReadFile("../../docs/templates.md")
	if err != nil {
		t.Fatal(err)
	}
	_, example, _ := strings.Cut(string(doc), "```yaml\n")
	example, _, _ = strings.Cut(example, "```\n")
	tpl, err := Parse([]byte(example))
	if err != nil {
		t.Fatalf("the example in docs/templates.md is not valid: %v", err)
	}
	checkShell(t, "bash", tpl.Install.Script)
	checkShell(t, "sh", tpl.Start)
}

// The site shows Evidence, and docs/status.md explains it: they must not disagree.
func TestEvidenceIsWhatTheStatusPageSays(t *testing.T) {
	doc, err := os.ReadFile("../../docs/status.md")
	if err != nil {
		t.Fatal(err)
	}
	_, games, _ := strings.Cut(strings.ReplaceAll(string(doc), "\r\n", "\n"), "\n## Games\n")
	games, _, _ = strings.Cut(games, "\n## ")
	begins := map[string]string{"": "Nothing", "starts": "Started", "answers": "Answered", "joined": "**Joined", "played": "**Played"}
	list, err := Catalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, tpl := range list {
		if tpl.Verified != (tpl.Evidence != "") {
			t.Errorf("%s: a built-in template that is verified says how far that went, others do not", tpl.ID)
		}
		found := false
		for line := range strings.Lines(games) {
			cells := strings.Split(line, "|")
			if len(cells) < 4 || !strings.Contains(cells[1], tpl.Name) {
				continue
			}
			found = true
			if said := strings.TrimSpace(cells[2]); !strings.HasPrefix(said, begins[tpl.Evidence]) {
				t.Errorf("%s has evidence %q, but docs/status.md says %q", tpl.ID, tpl.Evidence, said)
			}
		}
		if !found {
			t.Errorf("docs/status.md has no row that names %q", tpl.Name)
		}
	}
}

// validValue answers a setting that a template leaves to the user on purpose,
// such as a password. A pattern that refuses "aaaaaaaa" needs a case here.
func validValue(v Variable) string {
	length := 8
	switch v.Type {
	case "bool":
		return "true"
	case "select":
		return v.Options[0]
	case "int":
		if v.Min != nil {
			return strconv.Itoa(*v.Min)
		}
		return "1"
	}
	if v.Min != nil {
		length = max(length, *v.Min)
	}
	if v.Max != nil {
		length = min(length, *v.Max)
	}
	return strings.Repeat("a", length)
}

func TestCatalog(t *testing.T) {
	list, err := Catalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, tpl := range list {
		t.Run(tpl.ID, func(t *testing.T) {
			accepted := map[string]string{}
			for _, v := range tpl.Variables {
				if v.Required && (v.Default == "" || v.Type == "bool") {
					accepted[v.Key] = validValue(v)
				}
				if v.Description == "" {
					t.Errorf("%s has no description", v.Key)
				}
				if strings.Contains(v.Name, "EULA") && (!v.Required || v.Default == "true") {
					t.Errorf("%s must be left to the user", v.Key)
				}
			}
			vars, fields := tpl.CheckVariables(accepted, false)
			for key, msg := range fields {
				t.Errorf("a server cannot be created with the defaults: %s: %s", key, msg)
			}
			for _, k := range Builtins {
				vars[k] = "1"
			}
			for _, p := range tpl.Ports {
				vars["PORT_"+strings.ToUpper(p.Name)] = "1"
			}
			checkShell(t, "bash", tpl.Install.Script)
			start := Expand(tpl.Start, vars)
			checkShell(t, "sh", start)
			for _, s := range []string{start, Expand(tpl.Runtime.Java, vars)} {
				if strings.Contains(s, "{{") {
					t.Errorf("placeholders are left in %q", s)
				}
			}
			if len(tpl.Description) > 160 {
				t.Errorf("the description has %d characters; keep it under 160", len(tpl.Description))
			}
			if tpl.Color == "" || tpl.Stop.TimeoutSeconds == 0 {
				t.Error("set color and stop.timeout_seconds")
			}

			root, _ := openRoot(t)
			for _, f := range tpl.Files {
				f.Create = true
				if _, err := ApplyFile(root, f, vars, nil); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

// GitHub answers only 60 questions an hour from one address, which people who
// share theirs with others run into. Its website still answers then.
func TestTShockWithoutTheAPI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs on Linux only")
	}
	list, err := Catalog()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(c Template) bool { return c.ID == "terraria-tshock" })
	const (
		zip = "/Pryaxis/TShock/releases/download/v9.8.7/TShock-9.8.7-for-Terraria-1.4.5.8-linux-%[1]s-Release.zip"
		sum = "%s000000000000000000000000000000000000000000000000000000000000000"
	)
	page := ""
	for n, arch := range []string{"arm", "arm64", "x64"} {
		page += fmt.Sprintf("<a href=\""+zip+"\">\n<span>TShock-9.8.7-for-Terraria-1.4.5.8-linux-%[1]s-Release.zip</span></a>\n<span>sha256:%[2]s000000000000000000000000000000000000000000000000000000000000000</span>\n", arch, strconv.Itoa(n))
	}
	run := func(website string) string {
		t.Helper()
		dir := t.TempDir()
		for name, script := range map[string]string{
			"uname": "echo x86_64",
			"curl": `for a; do url=$a; done
case $url in
*api.github.com*) exit 22 ;;
*/releases/latest) printf https://github.com/Pryaxis/TShock/releases/tag/v9.8.7 ;;
*/expanded_assets/v9.8.7) ` + website + ` ;;
*/download/*) echo "GOT $url"; : > tshock.zip ;;
*) exit 22 ;;
esac`,
			"sha256sum": "sed 's/^/CHECKED /'; exit 1", // that is far enough
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "page"), []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", "-euo", "pipefail", "-c", list[i].Install.Script)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "VERSION=latest")
		out, _ := cmd.CombinedOutput()
		return string(out)
	}
	out := run("cat page")
	for _, want := range []string{"GOT https://github.com" + fmt.Sprintf(zip, "x64"), "CHECKED " + fmt.Sprintf(sum, "2") + "  tshock.zip"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if out := run("exit 22"); !strings.Contains(out, "try again in an hour") {
		t.Errorf("no reason in\n%s", out)
	}
}
