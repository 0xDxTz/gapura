package template

import (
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
// share theirs with others run into. They have to read more than "403".
func TestTShockSaysWhyItDoesNotInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs on Linux only")
	}
	list, err := Catalog()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(c Template) bool { return c.ID == "terraria-tshock" })
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "curl"), []byte("#!/bin/sh\nexit 22\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "uname"), []byte("#!/bin/sh\necho x86_64\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-euo", "pipefail", "-c", list[i].Install.Script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "VERSION=latest")
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "asked too often") {
		t.Errorf("%v: %s", err, out)
	}
}
