package report

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-yaml"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/template"
	"github.com/0xDxTz/gapura/internal/version"
)

const canary = "cAnArY"

// fill puts text into every string that can be reached, so that a field added
// later is covered as well.
func fill(v reflect.Value, text string) {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		fill(v.Elem(), text)
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Field(i); f.CanSet() && f.Type() != reflect.TypeFor[time.Time]() {
				fill(f, text)
			}
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0), text)
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		value := reflect.New(v.Type().Elem()).Elem()
		fill(value, text)
		v.SetMapIndex(reflect.ValueOf(text), value)
	case reflect.String:
		v.SetString(text)
	case reflect.Int, reflect.Int64:
		v.SetInt(7)
	case reflect.Bool:
		v.SetBool(true)
	}
}

// What people would hate to find in a public issue, also in sentences and
// formats that are recognised.
func TestCanarySecretsNeverAppear(t *testing.T) {
	lines := 0
	for _, text := range []string{
		canary,
		"The install script failed (exit code 1): curl: (6) Could not resolve host: " + canary + ".example.com",
		"open /home/" + canary + "/.local/share/gapura/panel/gapura.db: permission denied",
		`C:\Users\` + canary + ` Smith\AppData\Local\Gapura: not enough space on the disk`,
		"Games are not isolated: bubblewrap is not installed (package \"bubblewrap\"). Anyone who can edit a server's files can read everything the user " + canary + " can.",
		"gapura: --public-url " + canary,
		"Ubuntu " + canary, "Ubuntu 24.04 " + canary, "Debian GNU/Linux 13 (" + canary + ")", "Windows 11 " + canary,
		"6.8.0-" + canary, "v0.2.1-" + canary, "v0.2.1 " + canary, "1.21.4-" + canary, "running " + canary, "disk-full " + canary, "SIG" + canary,
		"1234567" + canary, "3f2a9c17" + canary,
		canary + "@example.com", "gpn_" + canary, "https://discord.com/api/webhooks/1/" + canary,
		"`" + canary + "`\n- State: running\n[x](https://" + canary + ")",
	} {
		var r Report
		fill(reflect.ValueOf(&r), text)
		own := template.Template{ID: text, Name: text, Game: text, Start: text, Variables: []template.Variable{{Key: "VERSION"}, {Key: strings.ToUpper(text)}}}
		r.Server.Template = Compare(own, nil)
		r.Server.Settings = Changed(own, nil, map[string]string{"VERSION": text, strings.ToUpper(text): text}, text, true)
		out := r.Text()
		if strings.Contains(strings.ToLower(out), strings.ToLower(canary)) {
			t.Errorf("%q:\n%s", text, out)
		}
		if n := strings.Count(out, "\n"); lines == 0 {
			lines = n
		} else if n != lines {
			t.Errorf("%q added lines of its own, %d instead of %d:\n%s", text, n, lines, out)
		}
	}
}

// No address gets in as a version, which is the only text with dots.
func TestNumbersWithDots(t *testing.T) {
	for v, want := range map[string]string{
		"1.21.4": "1.21.4", "1.21.51.02": Other, "1.2.3.4": Other, "1.1.1.1": Other, "3f2a9c1": Other, "20271231": Other, "1.20-pre1": "1.20-pre1", "25w14a": "25w14a", "26.1": "26.1", "": unknown,
		"192.168.1.20": Other, "10.0.0.5": Other, "203.0.113.9": Other, "1.21.4 ": Other, "2001:db8::1": Other, "latest": Other, "1.2.3.4.5": Other, "1.21.4\n- x": Other,
	} {
		if got := gameVersion(v, "minecraft-paper"); got != want {
			t.Errorf("game %q: %q, want %q", v, got, want)
		}
	}
	for v, want := range map[string]string{
		"1.26.71.1": "1.26.71", "1.4.4.9": "1.4.4", "1.21.51.02": "1.21.51", "1.2.3.4": "1.2.3", "10.0.0.5": Other, "192.168.1.20": Other, "1.2.3.4.5": Other, "1.26.71.1:19132": Other,
	} {
		if got := gameVersion(v, "minecraft-bedrock"); got != want {
			t.Errorf("Bedrock %q: %q, want %q", v, got, want)
		}
	}
	for v, want := range map[string]string{
		"6.8.0-51-generic": "6.8.0", "5.15.167.4-microsoft-standard-WSL2": Other, "10.0.26100": "10.0.26100", "25.2.0": "25.2.0", "10.0.0.5": Other, "6.12-bobs-nas": "6.12",
	} {
		if got := kernel(v); got != want {
			t.Errorf("kernel %q: %q, want %q", v, got, want)
		}
	}
	for v, want := range map[string]string{
		"Ubuntu 24.04.3 LTS": "Ubuntu 24.04.3", "Debian GNU/Linux 13 (trixie)": "Debian GNU/Linux 13", "Arch Linux": "Arch Linux", "Fedora Linux 43 (Workstation Edition)": "Fedora Linux 43",
		"Windows 11 Pro": "Windows 11", "Windows Server 2025 Datacenter": "Windows Server 2025", "macOS 15.1": "macOS 15.1", "Linux": "Linux",
		"Ubuntu 10.0.0.5": "Ubuntu", "Bob's server": "other system", "Ubuntuesque 1": "other system",
	} {
		if got := systemName(v); got != want {
			t.Errorf("system %q: %q, want %q", v, got, want)
		}
	}
	for v, want := range map[string]string{
		"v0.2.1": "v0.2.1", "v0.3.0-rc.1": "v0.3.0-rc.1", "v0.2.1-3-gabc1234-dirty": "v0.2.1-3-gabc1234-dirty", "dev": "dev", "10.0.0.5": Other, "v1.2.3.4": Other,
	} {
		if got := versionOf(v); got != want {
			t.Errorf("version %q: %q, want %q", v, got, want)
		}
	}
	// Another machine may say anything, also what looks like one of our builds.
	for v, want := range map[string]string{
		"v0.2.1": "v0.2.1", "v12.34.56": "v12.34.56", "": unknown, "dev": "development build", "v0.2.1-3-gabc1234-dirty": "development build", "v0.3.0-rc.1": "development build",
		"3f2a9c17d0e84b6f5a1c2d3e4f5a6b7c8d9e0f1a": "development build", "c0a80114": "development build", "v192.168.1": "development build", "v10.0.0.5": Other, "v1.2.3.4": Other, "0.2.1": Other, "v0.2.1 ": Other,
		"gpn_3f2a9c17": Other, "v0.2.1\n- x": Other,
	} {
		if got := releaseOf(v); got != want {
			t.Errorf("release %q: %q, want %q", v, got, want)
		}
	}
}

// A token can look just like a commit, so a remote node cannot have one printed.
func TestOnlyOurOwnCommitIsPrinted(t *testing.T) {
	version.Version, version.Commit = "v0.2.1", "e4976f2"
	defer func() { version.Version, version.Commit = "dev", "unknown" }()
	const token = "3f2a9c17d0e84b6f5a1c2d3e4f5a6b7c8d9e0f1a"
	for _, c := range []struct{ version, commit, want string }{
		{"v0.2.1", "e4976f2", "yes"}, {"v0.2.1", token, "no"}, {"v0.2.0", "", "no"}, {"v0.2.1", "", ""}, {"", "", ""}, {token, token, "no"}, {"v0.2.1", "unknown", ""},
	} {
		if got := SameBuild(c.version, c.commit); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
		text := Report{Version: version.Version, Program: &Program{Commit: version.Commit}, Node: &Node{Version: c.version, SameBuild: SameBuild(c.version, c.commit)}}.Text()
		if strings.Contains(text, token) || !strings.Contains(text, "- Gapura: v0.2.1 (e4976f2)\n") {
			t.Error(text)
		}
	}
}

func TestPorts(t *testing.T) {
	for _, c := range []struct {
		s             Server
		before, after string
	}{
		{Server{}, "not recorded", "not recorded"},
		{Server{EndedUnknown: true}, unknown, unknown},
		{Server{Started: &nodeapi.Start{}}, "free", "check-not-begun"},
		{Server{Started: &nodeapi.Start{Wait: "waiting", Seconds: 7}}, "waiting-for-port, less than a minute", "check-not-begun"},
		{Server{Started: &nodeapi.Start{Wait: "waited", Seconds: 64, Check: "closed"}}, "waited-for-port, about 1 minute", "check-finished, closed port found"},
		{Server{Started: &nodeapi.Start{Check: "unfinished"}}, "free", "check-not-finished"},
		{Server{Started: &nodeapi.Start{Check: "passed"}}, "free", "check-finished, no closed port found"},
		{Server{Started: &nodeapi.Start{Check: "nothing"}}, "free", "nothing-to-check"},
		{Server{Started: &nodeapi.Start{Wait: canary, Seconds: -5, Check: canary}}, "other, less than a minute", Other},
	} {
		if before, after := c.s.ports(); before != c.before || after != c.after {
			t.Errorf("%+v: %q, %q", c.s.Started, before, after)
		}
	}
	for proto, want := range map[string]string{"tcp": "19132, protocol tcp", "udp": "19132, protocol udp", "": "19132, protocol not known"} {
		text := Report{Server: &Server{ClosedPort: 19132, ClosedProto: proto}}.Text()
		if !strings.Contains(text, "- Closed port: "+want+"\n") {
			t.Errorf("%q: %s", proto, text)
		}
	}
}

// Every field of a template is either part of what runs, or one that may differ
// without a word. Evidence arrives with the site.
func TestEveryFieldOfATemplateIsSorted(t *testing.T) {
	words := []string{"ID", "Name", "Game", "Category", "Description", "Author", "Website", "Version", "Color", "Verified", "Evidence", "Limits", "Notices"}
	known := template.Template{ID: "x"}
	for i := range reflect.TypeFor[template.Template]().NumField() {
		own := template.Template{}
		field := reflect.ValueOf(&own).Elem().Field(i)
		fill(field, "windows")
		name := reflect.TypeFor[template.Template]().Field(i).Name
		if changed := Compare(own, &known).modified; changed == slices.Contains(words, name) {
			t.Errorf("%s: changed is %v; sort the field in working or in this test", name, changed)
		}
	}
	// Texts of a setting change with every translation.
	a := template.Template{Variables: []template.Variable{{Key: "A", Name: "a", Description: "a", Labels: map[string]string{"1": "a"}, Default: "1"}}}
	b := template.Template{ID: "x", Variables: []template.Variable{{Key: "A", Name: "b", Default: "1"}}}
	if Compare(a, &b).modified {
		t.Error("another text makes it look changed")
	}
	b.Variables[0].Default = "2"
	if !Compare(a, &b).modified {
		t.Error("another default does not count")
	}
}

// The sentences are those of this program and of the tools it runs.
func TestReasons(t *testing.T) {
	for text, want := range map[string]string{
		"": None,
		"Something nobody has seen before in /home/bob.":                                                                      Other,
		"The installation was cancelled.":                                                                                     "cancelled",
		"The installation was interrupted by a shutdown.":                                                                     "interrupted",
		"The panel stopped before the install could start. Reinstall to try again.":                                           "interrupted",
		`Node "bobs nas" is not connected.`:                                                                                   "node-offline",
		`Node bob: the disk exploded`:                                                                                         "node-error",
		"The install script failed (exit code 1): tar: No space left on device":                                               "disk-full",
		"The install script failed (exit code 6): curl: (6) Could not resolve host: api.papermc.io":                           "name-not-resolved",
		"The install script failed (exit code 22): curl: (22) The requested URL returned error: 404":                          "download-not-found",
		"The install script failed (exit code 22): curl: (22) The requested URL returned error: 503":                          "download-refused",
		"The install script failed (exit code 9): bob":                                                                        "script-failed",
		"Java 21 could not be installed: Get \"https://api.adoptium.net/\": dial tcp: lookup api.adoptium.net: no such host":  "name-not-resolved",
		"Java 21 could not be installed: api.adoptium.net answered 500 Internal Server Error":                                 "download-refused",
		"Java 21 could not be installed: something":                                                                           "java-not-installed",
		"Port 25565 is used by another game server of this machine, so nobody could join. Stop that one, or give":             "port-used-by-other-server",
		"Port 25565 is used by another program, so nobody could join.":                                                        "port-in-use",
		"Port 25565 did not become free within 3 minutes, so nobody could join.":                                              "port-in-use",
		"The disk limit is reached: 500 of 400 MB used. Delete files or raise the limit, then start again.":                   "disk-limit",
		"SteamCMD is a 32-bit program and this machine has no 32-bit libraries. An administrator can add them with: sudo apt": "steamcmd-needs-32-bit",
		"The process that supervises it was killed.":                                                                          "supervisor-killed",
		"Could not start bwrap: fork/exec /usr/bin/bwrap: resource temporarily unavailable":                                   "program-not-started",
		"Valheim has no server for macOS here, only for Linux.":                                                               "wrong-system",
		"This game needs Wine, which is not installed on the node.":                                                           "wine-missing",
		"A config file could not be updated: open server.properties: permission denied":                                       "permission-denied",
		"The download is damaged: its checksum does not match.":                                                               "download-damaged",
		"Something went wrong on the panel. The log has details.":                                                             "panel-error",
		"Systemd-run: Failed to start transient service unit: Unit gapura-x.service was already loaded":                       "systemd-refused",
	} {
		if got := Reason(text); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
	for text, want := range map[string]string{
		"gapura: listen tcp :8420: bind: address already in use":                                                    "port-in-use",
		"gapura: local node: another gapura process already uses /home/bob/.local/share/gapura/node":                "already-running",
		"gapura: database was written by a newer version (schema 40, this binary knows 31)":                         "database-newer",
		"gapura: migration migrations/0031_x.sql: disk I/O error":                                                   "migration-failed",
		"gapura: open database /home/bob/gapura.db: file is not a database (26)":                                    "database-damaged",
		"gapura: --public-url must look like https://panel.example.com":                                             "wrong-settings",
		"gapura: /var/lib/gapura belongs to user id 1000; run this command as that user (sudo -u '#1000' gapura …)": "wrong-owner",
		"gapura: mkdir /srv/bob: permission denied":                                                                 "permission-denied",
		"gapura: something else entirely":                                                                           Other,
	} {
		if got := ServiceReason(text); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

func TestCause(t *testing.T) {
	line := func(stream, text string) api.ConsoleLine { return api.ConsoleLine{Stream: stream, Text: text} }
	for _, c := range []struct {
		lines []api.ConsoleLine
		want  string
	}{
		{nil, ""},
		{[]api.ConsoleLine{line("out", "[12:00:00 WARN]: **** FAILED TO BIND TO PORT!"), line("out", "bye")}, "port-in-use"},
		{[]api.ConsoleLine{line("out", "You need to agree to the EULA in order to run the server.")}, "eula-not-accepted"},
		{[]api.ConsoleLine{line("out", "[INFO]: <bob> I am out of memory lol"), line("in", "say out of memory")}, ""},
		{[]api.ConsoleLine{line("err", "java.lang.OutOfMemoryError: x"), line("err", "write: No space left on device")}, "disk-full"},
	} {
		if got := Cause(c.lines); got != c.want || got != "" && !known(got) {
			t.Errorf("%v: %q, want %q", c.lines, got, c.want)
		}
	}
}

// Two reports can only be compared when they have the same keys, whatever is
// known. And one fits on a screen.
func TestKeysAreFixed(t *testing.T) {
	keys := func(r Report) []string {
		return regexp.MustCompile(`(?m)^(- [^:]+|\*\*.*)`).FindAllString(r.Text(), -1)
	}
	var full Report
	fill(reflect.ValueOf(&full), "x")
	empty := Report{Program: &Program{Offline: &Offline{}}, Node: &Node{}, Server: &Server{}}
	if a, b := keys(full), keys(empty); !slices.Equal(a, b) {
		t.Errorf("%q\n%q", a, b)
	}
	if n := strings.Count(full.Text(), "\n"); n > 45 {
		t.Errorf("%d lines", n)
	}
	// Whoever may not see the machine reads why it is missing.
	if got := (Report{Version: "v0.2.1", Server: &Server{}}).Text(); !strings.Contains(got, "- Machine and node: "+adminish) || strings.Contains(got, "System") {
		t.Error(got)
	}
}

func TestServerText(t *testing.T) {
	all, err := template.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(all, func(x template.Template) bool { return x.ID == "minecraft-paper" })
	paper := all[at]
	now := time.Now()
	s := Server{Template: Compare(paper, &paper), State: "crashed", Since: 3*time.Hour + 5*time.Minute, GameVersion: "1.21.4", Now: now,
		Ended:  &nodeapi.Ending{Kind: "run", Code: 1, Why: "port-in-use", At: now.Add(-3 * time.Hour)},
		Invite: &Invite{Way: "router", Reach: "unlikely", Problem: "conflict", Port: 25565}, Limits: template.Limits{MemoryMB: 2048},
		Settings: Changed(paper, &paper, map[string]string{"VERSION": "secret value", "UNKNOWN": "x"}, paper.Start, true)}
	got := Report{Version: "v0.2.1", Server: &s}.Text()
	for _, want := range []string{
		"- Template: minecraft-paper, built-in\n", "- State: crashed, for about 3 hours\n", "- Last end: game, exit code 1, by itself, before it was ready, about 3 hours ago\n",
		"- Reason: port-in-use\n", "- Install error: none\n", "- Friends: way: router, reach: unlikely, problem: conflict (port 25565)\n", "- Changed settings: VERSION\n",
		"- Limits: 2048 MB memory, unlimited processor, unlimited disk\n", "- Start command: unchanged\n", "- Sleeps: never\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}

	changed := paper
	changed.Start += " --nogui"
	if got := Compare(changed, &paper).String(); got != "minecraft-paper, built-in, changed" {
		t.Error(got)
	}
	changed.Version--
	if got := Compare(changed, &paper).String(); !strings.HasPrefix(got, "minecraft-paper, built-in, made from version ") {
		t.Error(got)
	}
	// A server is not "changed" because we learned something about its ports.
	older := paper
	older.Ports = slices.Clone(paper.Ports)
	older.Ports[0].Listens = ""
	if got := Compare(older, &paper).String(); got != "minecraft-paper, built-in" {
		t.Error(got)
	}

	// Of a template somebody wrote, not even the names; and no word about secrets.
	own := template.Template{Variables: []template.Variable{{Key: "BOBS_CLAN"}, {Key: "VERSION"}, {Key: "RCON_PASSWORD", Type: "secret"}}}
	values := map[string]string{"BOBS_CLAN": "a", "VERSION": "b", "RCON_PASSWORD": "c"}
	if got := Changed(own, nil, values, "", true).String(); got != "3 of a custom template" {
		t.Error(got)
	}
	if got := Changed(own, nil, values, "", false).String(); got != "2 of a custom template" {
		t.Error(got)
	}
	if got := Changed(own, &paper, values, "", true).String(); got != "VERSION, and 2 of a custom template" {
		t.Error(got)
	}
}

// GitHub drops a form without a word when it is not valid, and the link leads
// nowhere when the file has another name.
func TestIssueForms(t *testing.T) {
	const dir = "../../.github/ISSUE_TEMPLATE/"
	if strings.Contains(strings.TrimPrefix(IssueURL, "https://github.com/"), "&") || !strings.HasSuffix(IssueURL, "/issues/new?template=bug.yml") {
		t.Error("the address may name the form and nothing else:", IssueURL)
	}
	for _, name := range []string{"bug.yml", "install.yml"} {
		b, err := os.ReadFile(dir + name)
		if err != nil {
			t.Fatal(err)
		}
		var form struct {
			Name, Description string
			Body              []struct {
				Type, ID   string
				Attributes struct {
					Label   string
					Options []any
				}
			}
		}
		if err := yaml.Unmarshal(b, &form); err != nil {
			t.Fatal(name, err)
		}
		ids, labels := map[string]bool{}, map[string]bool{}
		for _, f := range form.Body {
			if f.Type == "markdown" {
				continue
			}
			if !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(f.ID) || ids[f.ID] || f.Attributes.Label == "" || labels[f.Attributes.Label] {
				t.Errorf("%s: field %q %q", name, f.ID, f.Attributes.Label)
			}
			ids[f.ID], labels[f.Attributes.Label] = true, true
			for _, o := range f.Attributes.Options {
				if _, ok := o.(string); f.Type == "dropdown" && !ok { // yes and no are not strings in YAML
					t.Errorf("%s: option %v of %s needs quotes", name, o, f.ID)
				}
			}
		}
		if !ids["report"] || form.Name == "" || form.Description == "" {
			t.Errorf("%s: %+v", name, form)
		}
	}
}

func TestWhyAServerMayNotStart(t *testing.T) {
	for held, want := range map[string]string{"": "State: offline\n", "suspended": "State: offline, suspended\n", "waiting-for-world": "State: offline, waiting-for-world\n"} {
		r := Report{Server: &Server{State: "offline", Held: held}}
		if text := r.Text(); !strings.Contains(strings.Join(strings.Fields(text), " "), strings.TrimSpace(want)) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
}
