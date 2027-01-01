package template

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/0xDxTz/gapura/internal/platform"
)

// Categories lists the allowed values of Template.Category.
var Categories = []string{"minecraft", "survival", "shooter", "sandbox", "racing", "voice", "generic"}

// EvidenceLevels lists the allowed values of Template.Evidence, from least to
// most: it was installed, started and stopped; the game itself answered a
// question from outside the panel; test clients were in the world together;
// people outside the project have played on it. In doubt the lower one counts.
// docs/status.md says the same in words, and a test compares the two.
var EvidenceLevels = []string{"starts", "answers", "joined", "played"}

// Builtins are the keys every template can use besides its own variables and
// PORT_<NAME>. The node fills them in.
var Builtins = []string{"SERVER_ID", "SERVER_NAME", "MEMORY_MB", "CPU_PERCENT", "DISK_MB", "BIND_IP", "PORT"}

var (
	slugRe     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	keyRe      = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	portNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	colorRe    = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	javaRe     = regexp.MustCompile(`^[0-9]{1,3}$`)
)

// reserved names would change how programs start rather than configure a game.
var reserved = []string{"PATH", "HOME", "USER", "LOGNAME", "SHELL", "PWD", "TMPDIR", "TERM", "LANG", "ENV", "BASH_ENV", "IFS", "JAVA_HOME", "STEAMCMD", "WINEPREFIX"}

func reservedKey(key string) bool {
	return slices.Contains(Builtins, key) || slices.Contains(reserved, key) ||
		strings.HasPrefix(key, "PORT_") || strings.HasPrefix(key, "LD_")
}

type checker struct{ problems Problems }

func (c *checker) add(path, format string, args ...any) {
	c.problems = append(c.problems, Problem{Path: path, Message: fmt.Sprintf(format, args...)})
}

func (c *checker) required(path, value string) {
	if strings.TrimSpace(value) == "" {
		c.add(path, "is required")
	}
}

func (c *checker) oneOf(path, value string, allowed ...string) {
	if !slices.Contains(allowed, value) {
		c.add(path, "must be one of %s, not %q", strings.Join(allowed, ", "), value)
	}
}

// checkSystems finds what a system named in the template cannot do.
func (t Template) checkSystems(c *checker) {
	for i, system := range t.Systems {
		path := fmt.Sprintf("systems[%d]", i)
		c.oneOf(path, system, platform.Linux, platform.MacOS, platform.Windows)
		if system != platform.Linux && (t.Runtime.SteamCMD || t.Runtime.Wine) {
			c.add(path, "SteamCMD and Wine are only provided on linux")
		}
		if system == platform.Windows && t.TTY {
			c.add(path, "tty does not work on windows")
		}
		if system == platform.Windows && t.Stop.Command == "" && t.Stop.Signal != "SIGINT" {
			c.add(path, "on windows a server is stopped with a command or with SIGINT")
		}
	}
}

// Validate checks everything that can be known without running the template.
// The error is of type Problems.
func (t Template) Validate() error {
	var c checker
	if !slugRe.MatchString(t.ID) || len(t.ID) > 64 {
		c.add("id", "must be lower-case words joined by dashes, like minecraft-paper")
	}
	c.required("name", t.Name)
	c.required("game", t.Game)
	c.required("description", t.Description)
	c.oneOf("category", t.Category, Categories...)
	if t.Version < 1 {
		c.add("version", "must be 1 or higher; raise it with every change")
	}
	if t.Color != "" && !colorRe.MatchString(t.Color) {
		c.add("color", "must look like #3c8f5a")
	}

	if t.Evidence != "" {
		c.oneOf("evidence", t.Evidence, EvidenceLevels...)
		if !t.Verified {
			c.add("evidence", "needs verified: true")
		}
	}

	t.checkSystems(&c)

	known := map[string]bool{}
	for _, k := range Builtins {
		known[k] = true
	}
	t.checkPorts(&c, known)
	t.checkVariables(&c, known)

	if t.Limits.MemoryMB < 1 {
		c.add("limits.memory_mb", "is required: the memory you recommend, in MB")
	}
	if t.Limits.CPUPercent < 0 {
		c.add("limits.cpu_percent", "cannot be negative")
	}
	if t.Limits.DiskMB < 0 {
		c.add("limits.disk_mb", "cannot be negative")
	}

	refs := func(path, s string) {
		for _, key := range references(s) {
			if !known[key] {
				c.add(path, "{{%s}} is neither a variable of this template nor a built-in", key)
			}
		}
	}
	refs("runtime.java", t.Runtime.Java)
	if j := t.Runtime.Java; j != "" && len(references(j)) == 0 && !javaRe.MatchString(j) {
		c.add("runtime.java", "must be a major version like 21, or {{JAVA_VERSION}}")
	}
	// Placeholders in a script would let a value rewrite the script itself.
	if len(references(t.Install.Script)) > 0 {
		c.add("install.script", `use "$KEY" instead of {{KEY}} in scripts; variables are in the environment`)
	}
	c.required("start", t.Start)
	refs("start", t.Start)
	for _, key := range slices.Sorted(maps.Keys(t.Env)) {
		if !envRe.MatchString(key) {
			c.add("env."+key, "is not a valid environment variable name")
		}
		refs("env."+key, t.Env[key])
	}

	if t.Stop.Command == "" && t.Stop.Signal == "" {
		c.add("stop", "needs a command or a signal")
	}
	if t.Stop.Signal != "" {
		c.oneOf("stop.signal", t.Stop.Signal, "SIGINT", "SIGTERM", "SIGQUIT")
	}
	if strings.ContainsAny(t.Stop.Command, "\r\n") {
		c.add("stop.command", "must be a single line")
	}
	if t.Stop.TimeoutSeconds < 0 || t.Stop.TimeoutSeconds > 3600 {
		c.add("stop.timeout_seconds", "must be between 0 and 3600")
	}
	if _, err := regexp.Compile(t.Ready.Regex); err != nil {
		c.add("ready.regex", "%s", regexMessage(err))
	}
	for i, f := range t.Files {
		f.check(&c, fmt.Sprintf("files[%d]", i), refs)
	}
	if q := t.Query; q != nil {
		c.oneOf("query.type", q.Type, "minecraft", "bedrock", "source")
		if !slices.ContainsFunc(t.Ports, func(p Port) bool { return p.Name == q.Port }) {
			c.add("query.port", "there is no port named %q", q.Port)
		}
	}
	if t.Addons != nil {
		t.Addons.check(&c)
	}
	if len(c.problems) > 0 {
		return c.problems
	}
	return nil
}

var loaderRe = regexp.MustCompile(`^[a-z0-9-]+$`)

func (a Addons) check(c *checker) {
	c.oneOf("addons.kind", a.Kind, "plugin", "mod")
	if !plainPath(a.Dir) {
		c.add("addons.dir", "must be a folder inside the server directory, like plugins")
	}
	if len(a.Loaders) == 0 {
		c.add("addons.loaders", "needs at least one loader as Modrinth names them, like paper")
	}
	for i, l := range a.Loaders {
		if !loaderRe.MatchString(l) {
			c.add(fmt.Sprintf("addons.loaders[%d]", i), "must be a loader as Modrinth names them, like paper")
		}
	}
	if a.Hangar != "" {
		c.oneOf("addons.hangar", a.Hangar, "PAPER", "VELOCITY", "WATERFALL")
	}
	if a.VersionFile != "" && !plainPath(a.VersionFile) {
		c.add("addons.version_file", "must be a plain path inside the server directory, like .game-version")
	}
}

// plainPath accepts only the shortest spelling of a path below the server directory.
func plainPath(p string) bool {
	return p != "" && !path.IsAbs(p) && path.Clean(p) == p && p != "." && p != ".." && !strings.HasPrefix(p, "../")
}

var envRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (t Template) checkPorts(c *checker, known map[string]bool) {
	if len(t.Ports) == 0 {
		c.add("ports", "at least one port is required; the first is the one players connect to")
	}
	for i, p := range t.Ports {
		at := fmt.Sprintf("ports[%d]", i)
		if !portNameRe.MatchString(p.Name) {
			c.add(at+".name", "must be lower-case letters, digits and _, starting with a letter")
		}
		key := "PORT_" + strings.ToUpper(p.Name)
		if known[key] {
			c.add(at+".name", "%q is used twice", p.Name)
		}
		known[key] = true
		c.oneOf(at+".protocol", p.Protocol, "tcp", "udp", "both")
		if p.Default < 1 || p.Default > 65535 {
			c.add(at+".default", "must be between 1 and 65535")
		}
		if i == 0 && p.Internal {
			c.add(at+".internal", "is not allowed on the first port, which players connect to")
		}
		if p.Listens != "" {
			c.oneOf(at+".listens", p.Listens, "tcp", "udp", "both")
			if p.Protocol != "both" && p.Listens != p.Protocol {
				c.add(at+".listens", "must be %s like the protocol of the port, or be left out", p.Protocol)
			}
			if t.Ready.Regex == "" {
				c.add(at+".listens", "needs ready.regex, which tells when to look")
			}
		}
		if p.MustBeFree && p.Protocol == "udp" {
			c.add(at+".must_be_free", "is only for tcp: udp has no connections that could be left over")
		}
		switch {
		case p.Offset == 0:
		case i == 0:
			c.add(at+".offset", "is not allowed on the first port, which the others are counted from")
		case p.Default != t.Ports[0].Default+p.Offset:
			c.add(at+".default", "must be %d: the first port's default plus the offset", t.Ports[0].Default+p.Offset)
		case slices.ContainsFunc(t.Ports[:i], func(o Port) bool { return o.Offset == p.Offset }):
			c.add(at+".offset", "is already used by another port")
		}
	}
}

func (t Template) checkVariables(c *checker, known map[string]bool) {
	for i, v := range t.Variables {
		at := fmt.Sprintf("variables[%d]", i)
		switch {
		case !keyRe.MatchString(v.Key):
			c.add(at+".key", "must be upper-case letters, digits and _, starting with a letter")
		case reservedKey(v.Key):
			c.add(at+".key", "%s is a reserved name", v.Key)
		case known[v.Key]:
			c.add(at+".key", "%s is used twice", v.Key)
		}
		known[v.Key] = true
		c.required(at+".name", v.Name)
		c.oneOf(at+".type", v.Type, "string", "int", "bool", "select", "secret")
		if v.Type == "select" && len(v.Options) == 0 {
			c.add(at+".options", "a select needs options")
		}
		if v.Type != "select" && len(v.Options) > 0 {
			c.add(at+".options", "only a select can have options")
		}
		for _, option := range slices.Sorted(maps.Keys(v.Labels)) {
			if !slices.Contains(v.Options, option) {
				c.add(at+".labels", "%q is not one of the options", option)
			}
		}
		if v.Min != nil && v.Max != nil && *v.Min > *v.Max {
			c.add(at+".min", "is larger than max")
		}
		if _, err := regexp.Compile(v.Pattern); err != nil {
			c.add(at+".pattern", "%s", regexMessage(err))
			continue
		}
		// An empty or unticked default is fine even when required: it makes the user decide.
		if v.Default != "" && !(v.Type == "bool" && v.Default == "false") {
			if _, msg := v.check(v.Default); msg != "" {
				c.add(at+".default", "%s", msg)
			}
		}
	}
}

func (f ConfigFile) check(c *checker, at string, refs func(path, s string)) {
	if !plainPath(f.Path) {
		c.add(at+".path", "must be a plain path inside the server directory, like config/server.ini")
	}
	c.oneOf(at+".format", f.Format, "properties", "ini", "json", "yaml", "text")
	if len(f.Set) == 0 {
		c.add(at+".set", "is empty, so there is nothing to change")
	}
	for _, key := range slices.Sorted(maps.Keys(f.Set)) {
		if strings.TrimSpace(key) == "" || strings.ContainsFunc(key, unicode.IsControl) || !utf8.ValidString(key) {
			c.add(at+".set", "%q is not a usable key", key)
		}
		if name := strings.TrimSpace(key[strings.LastIndexByte(key, '.')+1:]); f.Format == "ini" && (name == "" || strings.ContainsAny(name[:1], "#;[") || strings.ContainsAny(key, "=]")) {
			c.add(at+".set", "%q cannot be a key in an ini file", key)
		}
		if f.Format == "properties" && strings.IndexFunc(key, func(r rune) bool { return r < ' ' || r > '~' }) >= 0 {
			c.add(at+".set", "%q cannot be a key in a properties file", key)
		}
		if f.Format == "text" && strings.TrimSpace(key) != strings.TrimRight(key, " ") {
			c.add(at+".set", "%q must not start with a space; indentation is ignored and kept", key)
		}
		if f.Format == "text" && !strings.HasPrefix(f.Set[key], key) {
			c.add(at+".set", "the new line for %q must start with the same text, or it could not be found again at the next start", key)
		}
		refs(at+".set", f.Set[key])
	}
	for _, key := range f.Keep {
		if _, ok := f.Set[key]; !ok {
			c.add(at+".keep", "%q is not one of the keys in set", key)
		}
	}
}

func regexMessage(err error) string {
	return "is not a valid regular expression: " + strings.TrimPrefix(err.Error(), "error parsing regexp: ")
}

const maxValueBytes = 4096

// WithDefaults returns a copy whose variable defaults are the given values.
// Use it when changing an existing server: CheckVariables then leaves untouched
// settings as they are and tells whether an admin-only one is being changed.
func (t Template) WithDefaults(current map[string]string) Template {
	t.Variables = slices.Clone(t.Variables)
	for i, v := range t.Variables {
		if cur, ok := current[v.Key]; ok {
			t.Variables[i].Default = cur
		}
	}
	return t
}

// CheckVariables fills in defaults and validates what the user typed. clean
// holds a value for every variable; fields holds one message per bad field and
// is empty when everything is fine.
func (t Template) CheckVariables(values map[string]string, admin bool) (clean, fields map[string]string) {
	clean, fields = map[string]string{}, map[string]string{}
	for _, v := range t.Variables {
		value, given := values[v.Key]
		if !given {
			value = v.Default
		}
		normal, msg := v.check(value)
		if msg == "" && v.AdminOnly && !admin && normal != v.normalDefault() {
			msg = "Only an administrator can change this."
		}
		if msg != "" {
			fields[v.Key] = msg
			continue
		}
		clean[v.Key] = normal
	}
	for key := range values {
		if !slices.ContainsFunc(t.Variables, func(v Variable) bool { return v.Key == key }) {
			fields[key] = "This template has no such setting."
		}
	}
	return clean, fields
}

func (v Variable) normalDefault() string {
	if normal, msg := v.check(v.Default); msg == "" {
		return normal
	}
	return v.Default
}

// check returns the canonical form of a value, or a message for the user.
func (v Variable) check(value string) (normal, msg string) {
	if len(value) > maxValueBytes {
		return "", "This is too long."
	}
	// Values become environment variables and lines in config files.
	if strings.ContainsAny(value, "\x00\r\n") {
		return "", "This must be a single line."
	}
	if v.Type == "bool" {
		switch strings.ToLower(value) {
		case "true", "1", "on", "yes":
			return "true", ""
		case "false", "0", "off", "no", "":
			if v.Required {
				return "", "You need to accept this to continue."
			}
			return "false", ""
		}
		return "", "This must be true or false."
	}
	if v.Type != "string" && v.Type != "secret" {
		value = strings.TrimSpace(value)
	}
	if value == "" {
		if v.Required {
			return "", "This is required."
		}
		return "", ""
	}
	size, unit := len([]rune(value)), " characters"
	switch v.Type {
	case "int":
		n, err := strconv.Atoi(value)
		if err != nil {
			return "", "This must be a whole number."
		}
		value, size, unit = strconv.Itoa(n), n, ""
	case "select":
		if !slices.Contains(v.Options, value) {
			return "", "Choose one of: " + strings.Join(v.Options, ", ") + "."
		}
		size = 0
	}
	if v.Type != "select" {
		switch {
		case v.Min != nil && v.Max != nil && (size < *v.Min || size > *v.Max):
			return "", fmt.Sprintf("This must be between %d and %d%s.", *v.Min, *v.Max, unit)
		case v.Min != nil && size < *v.Min:
			return "", fmt.Sprintf("This must be at least %d%s.", *v.Min, unit)
		case v.Max != nil && size > *v.Max:
			return "", fmt.Sprintf("This must be at most %d%s.", *v.Max, unit)
		}
	}
	if v.Pattern != "" {
		re, err := regexp.Compile(`^(?:` + v.Pattern + `)$`)
		if err != nil {
			return "", "The template's pattern for this setting is broken."
		}
		if !re.MatchString(value) {
			return "", "This does not have the expected format."
		}
	}
	return value, ""
}
