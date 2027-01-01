package imports

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/0xDxTz/gapura/internal/template"
)

// match says that an egg is the same software as a template of the catalog,
// and that the files of one work with the other.
type match struct {
	template string
	eggs     []string          // names, letters and digits only
	rename   map[string]string // setting there -> variable here
	jar      string            // JAR the template starts; the egg must use the same name
	program  string            // the same for a template whose installation makes more than that
	// pinned: only when a version is chosen there. With "latest" the template
	// would install a newer game than the one whose files come along.
	pinned string
	moves  [][2]string // where files belong here, from -> to
}

// catalog is short on purpose: every other server keeps its own egg, converted,
// and therefore the layout of its files.
var catalog = []match{
	{template: "minecraft-paper", eggs: []string{"paper", "papermc"}, jar: "server.jar", rename: map[string]string{"MINECRAFT_VERSION": "VERSION"}},
	{template: "minecraft-purpur", eggs: []string{"purpur"}, jar: "server.jar", rename: map[string]string{"MINECRAFT_VERSION": "VERSION"}},
	{template: "minecraft-vanilla", eggs: []string{"vanillaminecraft"}, jar: "server.jar", rename: map[string]string{"VANILLA_VERSION": "VERSION"}},
	{template: "minecraft-velocity", eggs: []string{"velocity"}, jar: "velocity.jar", rename: map[string]string{"VELOCITY_VERSION": "VERSION"}},
	{template: "minecraft-fabric", eggs: []string{"fabric"}, pinned: "MC_VERSION", rename: map[string]string{"MC_VERSION": "VERSION"}},
	{template: "minecraft-bedrock", eggs: []string{"vanillabedrock"}, program: "bedrock_server", rename: map[string]string{
		"BEDROCK_VERSION": "VERSION", "WORLDNAME": "LEVEL_NAME", "CHEATS": "ALLOW_CHEATS"}},
	{template: "terraria", eggs: []string{"terrariavanilla"}, pinned: "TERRARIA_VERSION", moves: [][2]string{{"/saves/Worlds", "/worlds"}},
		rename: map[string]string{"TERRARIA_VERSION": "VERSION", "SERVER_MOTD": "MOTD", "PASSWORD": "SERVER_PASSWORD"}},
}

// worldVersion returns the variable of a Minecraft server that decides which
// version is installed, or "" when there is none or no world: a newer version
// converts a world as soon as it opens it. names is nil for templates that are
// not the converted egg.
func worldVersion(t template.Template, names map[string]string) string {
	if t.Category != "minecraft" || t.ID == "minecraft-velocity" && names == nil {
		return ""
	}
	keys := []string{"VERSION"}
	if names != nil {
		keys = nil
		for _, old := range []string{"MINECRAFT_VERSION", "VANILLA_VERSION", "MC_VERSION", "BEDROCK_VERSION"} {
			keys = append(keys, names[old])
		}
	}
	for _, key := range keys {
		if _, ok := variable(t, key); ok {
			return key
		}
	}
	return ""
}

// fixed tells a version from "latest" and its like, which are another one every
// few weeks.
func fixed(version string) bool { return fixedVersion.MatchString(version) }

var fixedVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+)+`)

const maxValue = 4096 // bytes, as for every variable, see docs/templates.md

var notWord = regexp.MustCompile(`[^a-z0-9]+`)

func matchFor(templateID string) match {
	i := slices.IndexFunc(catalog, func(m match) bool { return m.template == templateID })
	if i < 0 {
		return match{template: templateID}
	}
	return catalog[i]
}

// propose returns the template of the catalog that can take over a server, or "".
func propose(egg remoteEgg, src *source) string {
	name := notWord.ReplaceAllString(strings.ToLower(egg.Name), "")
	for _, m := range catalog {
		if !slices.Contains(m.eggs, name) {
			continue
		}
		version := strings.TrimSpace(src.Env[m.pinned])
		switch {
		case src.Startup != "" && src.Startup != egg.Startup: // its own flags or another program
		case m.jar != "" && src.Env["SERVER_JARFILE"] != m.jar:
		case strings.TrimSpace(src.Env["DL_PATH"]) != "": // somebody's own build
		case m.pinned != "" && (version == "" || strings.EqualFold(version, "latest")):
		default:
			return m.template
		}
		return ""
	}
	return ""
}

var javaImage = regexp.MustCompile(`(?:java|jdk|jre)[_:-]?j?([0-9]{1,2})(?:[^0-9]|$)`)

// settled is what a server gets here: values for every variable of the template,
// the ports it asks for, and what a person should know.
type settled struct {
	variables map[string]string
	ports     map[string]int
	warnings  []string
}

func variable(t template.Template, key string) (template.Variable, bool) {
	i := slices.IndexFunc(t.Variables, func(v template.Variable) bool { return v.Key == key })
	if i < 0 {
		return template.Variable{}, false
	}
	return t.Variables[i], true
}

// settle maps the settings of a server. names is nil for templates that are not
// its converted egg. Values never appear in the warnings: some are passwords.
func settle(t template.Template, names map[string]string, src *source) settled {
	out := settled{ports: map[string]int{}}
	warn := func(format string, a ...any) {
		if w := fmt.Sprintf(format, a...); !slices.Contains(out.warnings, w) {
			out.warnings = append(out.warnings, w)
		}
	}
	converted := names != nil
	if !converted {
		names = maps.Clone(matchFor(t.ID).rename)
		if names == nil {
			names = map[string]string{}
		}
		for _, v := range t.Variables {
			if _, taken := names[v.Key]; !taken {
				names[v.Key] = v.Key
			}
		}
	}

	values := map[string]string{}
	for _, old := range slices.Sorted(maps.Keys(names)) {
		value, given := src.Env[old]
		v, ok := variable(t, names[old])
		if !given || !ok || isConsent(v) {
			continue
		}
		if _, bad := t.CheckVariables(map[string]string{v.Key: value}, true); bad[v.Key] == "" || (converted && len(value) <= maxValue && !strings.ContainsAny(value, "\r\n\x00")) {
			values[v.Key] = value // the old panel accepted it, so the game knows it
		} else {
			warn("The setting %q does not fit the template and was set to its default.", v.Name)
		}
	}
	if v, ok := variable(t, "JAVA_VERSION"); ok {
		if m := javaImage.FindStringSubmatch(src.Image); m != nil && slices.Contains(v.Options, m[1]) {
			values[v.Key] = m[1]
		} else if m != nil {
			warn("The server uses Java %s there, which this template does not offer. Check the Java version before you start it.", m[1])
		}
	}
	for _, v := range t.Variables {
		if !isConsent(v) {
			continue
		}
		values[v.Key] = "false"
		switch {
		case v.Key == "EULA" && src.Consent:
			values[v.Key] = "true"
		case v.Key == "EULA":
			warn("Nobody accepted the Minecraft EULA on the old server as far as can be seen. The server does not start here until its owner accepts it in the settings.")
		default:
			warn("The server does not start here until its owner agrees to %q in the settings.", v.Name)
		}
	}
	clean, bad := t.CheckVariables(values, true)
	for key := range bad {
		v, _ := variable(t, key)
		clean[key] = values[key]
		if !isConsent(v) && clean[key] == "" {
			warn("The setting %q is empty and needs a value before the server can start.", v.Name)
		}
	}
	out.variables = clean

	// Ports: the primary one by position, others by the name of their setting.
	used := map[int]bool{}
	if len(t.Ports) > 0 && src.Port != 0 {
		out.ports[t.Ports[0].Name] = src.Port
		used[src.Port] = true
		for _, p := range t.Ports[1:] {
			if p.Offset != 0 {
				used[src.Port+p.Offset] = true
				continue
			}
			key := "PORT_" + strings.ToUpper(p.Name)
			for old, value := range src.Env {
				if names[old] != key && (converted || !slices.Contains([]string{p.Name + "_port", "server_" + p.Name + "_port"}, strings.ToLower(old))) {
					continue
				}
				if n, err := strconv.Atoi(value); err == nil && slices.Contains(src.Extra, n) && !used[n] {
					out.ports[p.Name] = n
					used[n] = true
				}
			}
		}
	}
	var lost []string
	for _, p := range src.Extra {
		if !used[p] {
			lost = append(lost, strconv.Itoa(p))
		}
	}
	if len(lost) > 0 {
		warn("The template knows no use for these additional ports: %s. Plugins that need them must be set up with other ones.", strings.Join(lost, ", "))
	}
	return out
}

// isConsent finds variables that stand for agreeing to somebody's terms: a yes
// that is required and not the default.
func isConsent(v template.Variable) bool {
	return v.Type == "bool" && v.Required && v.Default != "true"
}

// adopt reads what the copied config files say about the variables of a
// template. Its defaults would replace all that at the first start.
func adopt(t template.Template, f template.ConfigFile, content []byte) (values map[string]string, warnings []string) {
	values = map[string]string{}
	found := template.ReadSettings(f, content)
	for _, key := range slices.Sorted(maps.Keys(found)) {
		v, ok := variable(t, key)
		if !ok {
			continue
		}
		value := strings.Join(strings.Fields(strings.ReplaceAll(found[key], "\n", " ")), " ")
		if !strings.Contains(found[key], "\n") {
			value = found[key]
		}
		if clean, bad := t.CheckVariables(map[string]string{key: value}, true); bad[key] == "" {
			values[key] = clean[key]
		} else if !isConsent(v) {
			warnings = append(warnings, fmt.Sprintf("%s has a value for %q that the template does not take, so that setting starts with its default.", f.Path, v.Name))
		}
	}
	return values, warnings
}
