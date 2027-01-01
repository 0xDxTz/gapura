package template

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/goccy/go-yaml"
)

const maxEggBytes = 1 << 20

// egg covers PTDL_v1, PTDL_v2 and PLCN_v1 to v3. Later versions renamed
// fields rather than changing their meaning.
type egg struct {
	Meta struct {
		Version string `json:"version"`
	} `json:"meta"`
	Name            looseString   `json:"name"`
	Author          looseString   `json:"author"`
	Description     looseString   `json:"description"`
	Features        looseList     `json:"features"`
	Tags            looseList     `json:"tags"`
	Image           looseString   `json:"image"`  // PTDL_v1
	Images          looseList     `json:"images"` // PTDL_v1
	DockerImages    orderedMap    `json:"docker_images"`
	Startup         looseString   `json:"startup"`
	StartupCommands orderedMap    `json:"startup_commands"` // PLCN_v3
	Config          eggConfig     `json:"config"`
	Scripts         eggScripts    `json:"scripts"`
	Variables       []eggVariable `json:"variables"`
}

type eggConfig struct {
	Files   embedded    `json:"files"`
	Startup embedded    `json:"startup"`
	Stop    looseString `json:"stop"`
}

type eggScripts struct {
	Installation struct {
		Script looseString `json:"script"`
	} `json:"installation"`
}

type eggVariable struct {
	Name         looseString `json:"name"`
	Description  looseString `json:"description"`
	Env          looseString `json:"env_variable"`
	Default      looseString `json:"default_value"`
	UserEditable looseBool   `json:"user_editable"`
	Rules        eggRules    `json:"rules"`
}

// looseString accepts any scalar: exports disagree on whether 1 is "1".
type looseString string

func (s *looseString) UnmarshalJSON(b []byte) error {
	var v string
	switch {
	case string(b) == "null":
		*s = ""
	case json.Unmarshal(b, &v) == nil:
		*s = looseString(v)
	case b[0] == '{' || b[0] == '[':
		return errors.New("expected text, found a list or object")
	default:
		*s = looseString(b)
	}
	*s = looseString(strings.Map(printable, string(*s)))
	return nil
}

// printable drops carriage returns and other control characters: they break
// shell scripts, and YAML text has no way to show them.
func printable(r rune) rune {
	if r == '\n' || r == '\t' || unicode.IsPrint(r) {
		return r
	}
	if unicode.IsSpace(r) && r != '\r' {
		return ' '
	}
	return -1
}

func (s looseString) clean() string { return strings.TrimSpace(string(s)) }

type looseBool bool

func (v *looseBool) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	*v = s == "true" || s == "1"
	return nil
}

// looseList ignores anything that is not a list of text.
type looseList []string

func (l *looseList) UnmarshalJSON(b []byte) error {
	var v []string
	if json.Unmarshal(b, &v) == nil {
		*l = v
	}
	return nil
}

type eggRules []string

// Rules are "a|b:1|regex:/x|y/", where a regex may itself contain pipes.
func (r *eggRules) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) != nil {
		_ = json.Unmarshal(b, (*[]string)(r)) // anything else means no rules
		return nil
	}
	for s != "" {
		var rule string
		if body, ok := strings.CutPrefix(s, "regex:"); ok && body != "" {
			if end := strings.LastIndexByte(body[1:], body[0]); end >= 0 {
				end += len("regex:") + 2
				for end < len(s) && s[end] != '|' {
					end++ // flags
				}
				*r = append(*r, s[:end])
				s = strings.TrimPrefix(s[end:], "|")
				continue
			}
		}
		rule, s, _ = strings.Cut(s, "|")
		if rule = strings.TrimSpace(rule); rule != "" {
			*r = append(*r, rule)
		}
	}
	return nil
}

type entry struct{ key, value string }

// orderedMap keeps the order of an object: the first image is the default one.
type orderedMap []entry

func (m *orderedMap) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || b[0] != '{' {
		return nil // PHP exports an empty object as []
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	_, _ = dec.Token()
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return err
		}
		var s looseString
		if s.UnmarshalJSON(value) != nil {
			s = looseString(value)
		}
		*m = append(*m, entry{key.(string), string(s)})
	}
	return nil
}

// embedded is JSON that Pterodactyl stores as text inside JSON and Pelican as
// a plain object.
type embedded struct{ raw json.RawMessage }

func (e *embedded) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		b = []byte(s)
	}
	e.raw = bytes.Clone(b)
	return nil
}

// ImportEgg converts a Pterodactyl or Pelican egg (JSON or YAML). Eggs are
// written for a root shell in a Docker container, so the result is a starting
// point: warnings say, in plain words, what a person should check.
func ImportEgg(b []byte) (Template, []string, error) {
	t, _, warnings, err := ImportServerEgg(b)
	return t, warnings, err
}

// ImportServerEgg is ImportEgg for moving a server: names also tells where each
// setting of the egg went, by its old name. That is a variable of the template,
// or PORT or PORT_<NAME>. Settings without an equivalent are missing.
func ImportServerEgg(b []byte) (t Template, names map[string]string, warnings []string, err error) {
	if len(b) > maxEggBytes {
		return Template{}, nil, nil, errors.New("this egg is too large")
	}
	b = bytes.TrimSpace(bytes.TrimPrefix(b, utf8BOM))
	if len(b) == 0 || b[0] != '{' {
		if _, err := parseYAML(b); err != nil {
			return Template{}, nil, nil, fmt.Errorf("this is neither JSON nor YAML: %w", yamlProblem(err))
		}
		var doc yaml.MapSlice
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return Template{}, nil, nil, fmt.Errorf("this is not an egg: %w", yamlProblem(err))
		}
		if b, err = json.Marshal(jsonTree(doc)); err != nil {
			return Template{}, nil, nil, fmt.Errorf("this is not an egg: %w", err)
		}
	}
	var e egg
	if err := json.Unmarshal(b, &e); err != nil {
		return Template{}, nil, nil, fmt.Errorf("this is not a valid egg: %w", err)
	}
	if e.Startup == "" && len(e.StartupCommands) > 0 {
		e.Startup = looseString(e.StartupCommands[0].value)
	}
	if e.Name.clean() == "" || e.Startup.clean() == "" {
		return Template{}, nil, nil, errors.New("this is not an egg: it has no name or no startup command")
	}
	im := importer{egg: e, warnings: []string{}, rename: map[string]string{
		"SERVER_PORT": "PORT", "SERVER_IP": "BIND_IP", "SERVER_MEMORY": "MEMORY_MB", "P_SERVER_UUID": "SERVER_ID",
	}}
	t = im.run()
	if err := t.Validate(); err != nil {
		return Template{}, nil, nil, fmt.Errorf("this egg could not be converted: %w", err)
	}
	return t.withLists(), im.names(), im.warnings, nil
}

func (im *importer) names() map[string]string {
	names := map[string]string{}
	for _, ev := range im.egg.Variables {
		old := strings.TrimSpace(string(ev.Env))
		to := im.rename[old]
		if to == "" {
			to = old
		}
		if to == "PORT" || strings.HasPrefix(to, "PORT_") ||
			slices.ContainsFunc(im.t.Variables, func(v Variable) bool { return v.Key == to }) {
			names[old] = to
		}
	}
	return names
}

// orderedObject marshals a YAML mapping as JSON in its original order.
type orderedObject yaml.MapSlice

func (o orderedObject) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, item := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(quoteJSON(fmt.Sprint(item.Key)))
		b.WriteByte(':')
		v, err := json.Marshal(jsonTree(item.Value))
		if err != nil {
			return nil, err
		}
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func jsonTree(v any) any {
	switch v := v.(type) {
	case yaml.MapSlice:
		return orderedObject(v)
	case map[string]any: // the decoder uses this for nested mappings
		o := make(orderedObject, 0, len(v))
		for _, k := range slices.Sorted(maps.Keys(v)) {
			o = append(o, yaml.MapItem{Key: k, Value: v[k]})
		}
		return o
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = jsonTree(v[i])
		}
		return out
	}
	return v
}

type importer struct {
	egg      egg
	t        Template
	rename   map[string]string // egg variable -> ours
	warnings []string
}

func (im *importer) warn(format string, args ...any) {
	if w := fmt.Sprintf(format, args...); !slices.Contains(im.warnings, w) {
		im.warnings = append(im.warnings, w)
	}
}

func (im *importer) run() Template {
	e := im.egg
	name := oneLine(e.Name.clean())
	im.t = Template{
		ID:          slug(name),
		Name:        name,
		Game:        name,
		Category:    im.category(),
		Description: e.Description.clean(),
		Author:      e.Author.clean(),
		Version:     1,
		Limits:      Limits{MemoryMB: 1024},
	}
	if im.t.Description == "" {
		im.t.Description = "Imported from the " + name + " egg."
	}
	im.runtime()
	// The API of Pterodactyl does not tell the features of an egg, and that for
	// Paper does not name the game. Nobody would be counted on such a server.
	if im.t.Category == "generic" && im.t.Runtime.Java != "" && im.configures("server.properties") {
		im.t.Category = "minecraft"
	}
	// Pterodactyl gives every game a terminal. Without one, C programs hold their
	// output back and never look ready; Java writes line by line anyway.
	im.t.TTY = im.t.Runtime.Java == ""
	// Variables come first: they decide which names the rest has to use.
	im.variables()
	im.start()
	im.install()
	im.stop()
	im.ready()
	im.files()
	im.eula()
	im.unknownReferences()
	im.wrapStart()
	if im.t.Category == "minecraft" && im.t.Runtime.Java != "" {
		im.t.Query = &Query{Type: "minecraft", Port: "game"}
	}
	im.warn("Eggs do not say how much memory the game needs or which port it normally uses. Check the recommended memory (%d MB) and the default port (%d).", im.t.Limits.MemoryMB, im.t.Ports[0].Default)
	return im.t
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(name string) string {
	s := notSlug.ReplaceAllString(strings.ToLower(name), "-")
	if len(s) > 60 {
		s = s[:60]
	}
	if s = strings.Trim(s, "-"); s == "" {
		return "imported-egg"
	}
	return s
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func (im *importer) images() []string {
	list := slices.Concat([]string{string(im.egg.Image)}, im.egg.Images)
	for _, d := range im.egg.DockerImages {
		list = append(list, d.value)
	}
	return slices.DeleteFunc(list, func(s string) bool {
		return strings.TrimSpace(s) == "" || strings.HasPrefix(s, "data:") // Pelican's "image" is an icon
	})
}

func (im *importer) category() string {
	hay := strings.ToLower(string(im.egg.Name) + " " + strings.Join(im.egg.Tags, " ") + " " + string(im.egg.Description))
	switch {
	case strings.Contains(hay, "minecraft"), slices.Contains(im.egg.Features, "eula"):
		return "minecraft"
	case strings.Contains(hay, "teamspeak"), strings.Contains(hay, "mumble"), strings.Contains(hay, "voice"):
		return "voice"
	}
	return "generic"
}

var javaImage = regexp.MustCompile(`(?:java|jdk|jre)[_:-]?j?([0-9]{1,2})(?:[^0-9]|$)`)

func (im *importer) runtime() {
	port := 27015
	var javas, others []string
	for _, image := range im.images() {
		if m := javaImage.FindStringSubmatch(image); m != nil {
			if !slices.Contains(javas, m[1]) {
				javas = append(javas, m[1])
			}
			continue
		}
		switch low := strings.ToLower(image); {
		case strings.Contains(low, "wine"), strings.Contains(low, "proton"):
			im.t.Runtime.Wine = true
			im.warn("This is a Windows server running under Wine or Proton. Wine must already be installed on the machine.")
		case strings.Contains(low, "steamcmd"), strings.Contains(low, "source"):
		case strings.HasSuffix(low, "yolks:debian"), strings.HasSuffix(low, "yolks:ubuntu"), strings.HasSuffix(low, "yolks:alpine"):
		default:
			others = append(others, image)
		}
	}
	if len(others) > 0 {
		im.warn("The egg expects a special Docker image (%s). Whatever that image contains besides a basic Linux system must already be installed on the machine.", strings.Join(others, ", "))
	}
	switch {
	case len(javas) == 1:
		im.t.Runtime.Java = javas[0]
	case len(javas) > 1:
		im.t.Runtime.Java = "{{JAVA_VERSION}}"
		im.t.Variables = append(im.t.Variables, Variable{
			Key: "JAVA_VERSION", Name: "Java version", Type: "select", Options: javas, Default: javas[0], Required: true,
		})
	}
	if len(javas) > 0 {
		im.t.Limits.MemoryMB, port = 2048, 25565
	}
	if strings.Contains(strings.ToLower(string(im.egg.Scripts.Installation.Script)), "steamcmd") {
		im.t.Runtime.SteamCMD = true
		im.t.Limits.MemoryMB = 4096
		im.warn("The install script brings its own SteamCMD, which needs 32-bit libraries on the machine (lib32gcc-s1 on Debian and Ubuntu).")
	}
	im.t.Ports = []Port{{Name: "game", Protocol: "both", Default: port}}
}

var extraPort = regexp.MustCompile(`^(?:SERVER_|GAME_)?([A-Z][A-Z0-9_]*)_PORT$`)

func (im *importer) variables() {
	var ports []string
	for _, ev := range im.egg.Variables {
		old := strings.TrimSpace(string(ev.Env))
		if old == "" {
			continue
		}
		def := ev.Default.clean()
		if strings.Contains(def, "\n") || len(def) > maxValueBytes {
			im.warn("The default of %s was several lines long and was left empty; settings are single lines.", old)
			def = ""
		}
		key := strings.ToUpper(notKey.ReplaceAllString(old, "_"))
		if key[0] < 'A' || key[0] > 'Z' {
			key = "V_" + key
		}
		if key == "PORT" || im.rename[key] != "" {
			im.rename[old] = "PORT"
			if r := im.rename[key]; r != "" {
				im.rename[old] = r
			}
			continue // the panel already provides this
		}
		if slices.Contains(reserved, key) || strings.HasPrefix(key, "LD_") {
			im.setEnv(old, def)
			continue
		}
		if m := extraPort.FindStringSubmatch(key); m != nil {
			if n, err := strconv.Atoi(def); err == nil && n > 0 && n < 65536 {
				if name := strings.ToLower(m[1]); !slices.ContainsFunc(im.t.Ports, func(p Port) bool { return p.Name == name }) {
					im.t.Ports = append(im.t.Ports, Port{Name: name, Protocol: "both", Default: n})
					im.rename[old] = "PORT_" + m[1]
					ports = append(ports, name)
					continue
				}
			}
		}
		if reservedKey(key) {
			key = "GAME_" + key
		}
		for slices.ContainsFunc(im.t.Variables, func(v Variable) bool { return v.Key == key }) {
			key += "_2"
		}
		if key != old {
			im.rename[old] = key
			if strings.ToUpper(old) != old { // the game itself may read this one
				im.setEnv(old, "{{"+key+"}}")
			}
		}
		im.t.Variables = append(im.t.Variables, im.variable(ev, key, def))
	}
	if len(ports) > 0 {
		im.warn("These settings became real ports that the panel reserves: %s. Check that the game does not insist on a fixed distance to the main port.", strings.Join(ports, ", "))
	}
	if slices.ContainsFunc(im.t.Variables, func(v Variable) bool { return v.Key == "AUTO_UPDATE" }) {
		im.warn("Updating at every start (AUTO_UPDATE) is done by the Docker image, so it has no effect here. Use Reinstall to update.")
	}
}

var notKey = regexp.MustCompile(`[^A-Za-z0-9_]`)

func (im *importer) setEnv(key, value string) {
	if !envRe.MatchString(key) {
		return
	}
	if im.t.Env == nil {
		im.t.Env = map[string]string{}
	}
	im.t.Env[key] = strings.ReplaceAll(value, "/home/container", ".")
}

func (im *importer) variable(ev eggVariable, key, def string) Variable {
	v := Variable{
		Key: key, Name: oneLine(ev.Name.clean()), Description: ev.Description.clean(),
		Type: "string", Default: def, AdminOnly: !bool(ev.UserEditable),
	}
	if v.Name == "" {
		v.Name = key
	}
	if words := strings.Split(key, "_"); slices.ContainsFunc(words, func(w string) bool {
		return w == "PASSWORD" || w == "PASS" || w == "TOKEN" || w == "SECRET" || w == "ADMINPASSWORD"
	}) {
		v.Type = "secret"
	}
	has := func(names ...string) bool {
		return slices.ContainsFunc(ev.Rules, func(r string) bool { return slices.Contains(names, r) })
	}
	v.Required = has("required") && !has("nullable")
	_, defErr := strconv.Atoi(def)
	switch {
	case has("boolean", "bool"):
		v.Required = false // a required yes/no means "must be yes" here
		if def == "true" || def == "false" {
			v.Type = "bool"
			break
		}
		// The egg's scripts compare with 1 and 0, so keep exactly those.
		v.Type, v.Options = "select", []string{"1", "0"}
		v.Description = strings.TrimSpace(v.Description + "\n1 = yes, 0 = no")
	case has("integer", "int"), has("numeric") && (def == "" || defErr == nil):
		v.Type = "int"
	case has("numeric"):
		v.Pattern = `-?[0-9]+(\.[0-9]+)?`
	}
	for _, rule := range ev.Rules {
		if v.Type == "select" || v.Type == "bool" {
			break
		}
		im.rule(&v, rule, has("numeric"))
	}
	if v.Default != "" {
		if _, msg := v.check(v.Default); msg != "" {
			im.warn("The default %q of %s does not follow the egg's own rules, so those rules were dropped.", v.Default, key)
			v.Pattern, v.Min, v.Max, v.Options = "", nil, nil, nil
			if v.Type != "secret" {
				v.Type = "string"
			}
		}
	}
	return v
}

// rule translates one Laravel validation rule.
func (im *importer) rule(v *Variable, rule string, numeric bool) {
	name, arg, _ := strings.Cut(rule, ":")
	setPattern := func(p string) {
		switch {
		case v.Pattern != "":
			im.warn("%s has more than one format rule; only the first was kept.", v.Key)
		default:
			v.Pattern = p
		}
	}
	number := func(s string) *int {
		if numeric && v.Type != "int" {
			return nil // a decimal: min and max would mean its length here
		}
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return nil
		}
		return &n
	}
	lo, hi, _ := strings.Cut(arg, ",")
	switch name {
	case "required", "nullable", "string", "integer", "int", "numeric", "present", "sometimes", "null", "":
	case "min":
		v.Min = number(arg)
	case "max":
		v.Max = number(arg)
	case "size":
		v.Min, v.Max = number(arg), number(arg)
	case "between":
		v.Min, v.Max = number(lo), number(hi)
		if v.Min != nil && v.Max != nil && *v.Min > *v.Max {
			v.Min, v.Max = v.Max, v.Min
		}
	case "gt", "gte":
		if v.Min = number(arg); v.Min != nil && name == "gt" {
			*v.Min++
		}
	case "lt", "lte":
		if v.Max = number(arg); v.Max != nil && name == "lt" {
			*v.Max--
		}
	case "in":
		for _, o := range strings.Split(arg, ",") {
			if o = strings.Trim(strings.TrimSpace(o), `"`); o != "" && !slices.Contains(v.Options, o) {
				v.Options = append(v.Options, o)
			}
		}
		if len(v.Options) > 0 {
			v.Type, v.Pattern, v.Min, v.Max = "select", "", nil, nil
		}
	case "digits", "digits_between":
		a, b := number(lo), number(hi)
		if b == nil {
			b = a
		}
		if a == nil || *a < 0 || *b < *a || *b > 1000 {
			return
		}
		setPattern(fmt.Sprintf("[0-9]{%d,%d}", *a, *b))
	case "alpha":
		setPattern(`[A-Za-z]+`)
	case "alpha_num":
		setPattern(`[A-Za-z0-9]+`)
	case "alpha_dash":
		setPattern(`[A-Za-z0-9_-]+`)
	case "url":
		setPattern(`https?://\S+`)
	case "regex":
		if p, err := convertRegex(arg); err != nil {
			im.warn("The format rule of %s uses a regular expression that is not supported here and was dropped.", v.Key)
		} else {
			setPattern(p)
		}
	default:
		im.warn("The rule %q of %s has no equivalent here and was dropped.", name, v.Key)
	}
}

// convertRegex turns /pattern/flags, which matches anywhere, into a
// whole-string RE2 pattern.
func convertRegex(s string) (string, error) {
	if len(s) < 2 {
		return "", errors.New("empty")
	}
	end := strings.LastIndexByte(s, s[0])
	if end < 1 {
		return "", errors.New("no closing delimiter")
	}
	p, flags := s[1:end], s[end+1:]
	if !strings.HasPrefix(p, "^") || !strings.HasSuffix(p, "$") {
		p = ".*(?:" + p + ").*"
	}
	if strings.Contains(flags, "i") {
		p = "(?i)" + p
	}
	_, err := regexp.Compile(p)
	return p, err
}

var (
	anyPlaceholder = regexp.MustCompile(`\{\{\s*([^{}\s]+)\s*\}\}`)
	envPlaceholder = regexp.MustCompile(`^(?:server\.build\.env|server\.build\.environment|server\.environment|server\.env|env)\.`)
)

// placeholders rewrites {{server.build.default.port}} and friends to our keys.
func (im *importer) placeholders(s string) string {
	return anyPlaceholder.ReplaceAllStringFunc(s, func(m string) string {
		key := anyPlaceholder.FindStringSubmatch(m)[1]
		switch key {
		case "server.build.default.port", "server.allocations.default.port":
			return "{{PORT}}"
		case "server.build.default.ip", "server.allocations.default.ip":
			return "{{BIND_IP}}"
		case "server.build.memory", "server.build.memory_limit", "server.limits.memory":
			return "{{MEMORY_MB}}"
		case "server.uuid", "server.build.uuid":
			return "{{SERVER_ID}}"
		case "config.docker.interface", "config.docker.network.interface":
			im.warn("The egg refers to Docker's network interface; 127.0.0.1 was used instead.")
			return "127.0.0.1"
		}
		key = envPlaceholder.ReplaceAllString(key, "")
		if to := im.rename[key]; to != "" {
			key = to
		}
		if !envRe.MatchString(key) {
			im.warn("The placeholder %s is unknown and was left as it is.", m)
			return m
		}
		return "{{" + key + "}}"
	})
}

var shellRef = regexp.MustCompile(`(\$\{?|(?m:^[ \t]*)(?:export[ \t]+)?)([A-Za-z_][A-Za-z0-9_]*)`)

// shellNames renames $OLD, ${OLD} and OLD= in shell code.
func (im *importer) shellNames(s string) string {
	var out strings.Builder
	last := 0
	for _, m := range shellRef.FindAllStringSubmatchIndex(s, -1) {
		prefix, name := s[m[2]:m[3]], s[m[4]:m[5]]
		to := im.rename[name]
		if to == "" || (!strings.HasPrefix(prefix, "$") && !strings.HasPrefix(s[m[5]:], "=")) {
			continue
		}
		out.WriteString(s[last:m[4]])
		out.WriteString(to)
		last = m[5]
	}
	out.WriteString(s[last:])
	return out.String()
}

var (
	heapFlag   = regexp.MustCompile(`-Xmx(?:\{\{MEMORY_MB\}\}|\$\{?MEMORY_MB\}?)[Mm]|-XX:MaxRAMPercentage=[0-9.]+`)
	bashOnly   = regexp.MustCompile(`\[\[|\s==\s|<\(|<<<|&>|\$\{[A-Za-z_]+[,^/:][^-=?+}]|\$\{!|\{[0-9]+\.\.|\bfunction\b|\bcoproc\b|\bsource\b|\$'`)
	simpleWord = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
)

// heap leaves room for what Java uses besides its heap; an egg that hands it
// all of the server's memory gets killed for exceeding the limit.
const heap = "-Xmx$((MEMORY_MB * 9 / 10 - 256))M"

func (im *importer) start() {
	s := im.shellNames(im.placeholders(im.egg.Startup.clean()))
	s = strings.ReplaceAll(s, "/home/container", "$PWD")
	im.t.Start = heapFlag.ReplaceAllLiteralString(s, heap)
}

// wrapStart runs after unknownReferences, because it hides the placeholders.
func (im *importer) wrapStart() {
	s := im.t.Start
	if bashOnly.MatchString(s) {
		// Environment variables instead of placeholders, so that no value can
		// break out of the quotes.
		s = placeholder.ReplaceAllString(s, "$${$1}")
		im.t.Start = "exec bash -c '" + strings.ReplaceAll(s, "'", `'\''`) + "'"
		return
	}
	if first := strings.Fields(s)[0]; simpleWord.MatchString(first) && !strings.ContainsAny(s, ";&|\n") &&
		!slices.Contains([]string{".", "cd", "export", "eval", "exec", "if", "while", "for", "test", "set", "env"}, first) {
		s = "exec " + s // signals then reach the game, not a shell
	}
	im.t.Start = s
}

const scriptHeader = `# Imported from an egg, which expects a forgiving shell and its own directory.
set +euo pipefail
SERVER_DIR="$PWD"

`

func (im *importer) install() {
	s := im.egg.Scripts.Installation.Script.clean()
	if s == "" {
		return
	}
	if strings.HasPrefix(s, "#!") {
		_, s, _ = strings.Cut(s, "\n")
	}
	s = placeholder.ReplaceAllStringFunc(im.placeholders(s), func(m string) string {
		return "${" + placeholder.FindStringSubmatch(m)[1] + "}"
	})
	s = im.shellNames(s)
	s = im.removePackages(s)
	if strings.Contains(s, "'/mnt/server") || strings.Contains(s, "'/home/container") {
		im.warn("The install script has /mnt/server inside single quotes, where it cannot be replaced by the real directory.")
	}
	s = serverDirRe.ReplaceAllString(s, `$${SERVER_DIR}$1`)
	if strings.Contains(s, "/mnt/install") {
		s = strings.ReplaceAll(s, "/mnt/install", "/tmp/install")
	}
	im.checkTools(s)
	im.t.Install.Script = scriptHeader + strings.TrimSpace(s) + "\n"
}

var (
	serverDirRe = regexp.MustCompile(`(?:/mnt/server|/home/container)([^A-Za-z0-9_-]|$)`)
	packageCmd  = regexp.MustCompile(`^(?:sudo\s+)?(?:DEBIAN_FRONTEND=\w+\s+)?(?:apt|apt-get|apk|yum|dnf|dpkg|add-apt-repository|apt-key)\s`)
	rootCmd     = regexp.MustCompile(`^(?:sudo\s+)?(?:chown|useradd|adduser|groupadd|addgroup|usermod|ldconfig|update-ca-certificates)\s`)
)

// removePackages drops the commands that need root. What they would have
// installed is reported instead.
func (im *importer) removePackages(script string) string {
	var out, packages []string
	lines := strings.Split(script, "\n")
	for i := 0; i < len(lines); i++ {
		first, line := i, lines[i]
		for continues(line) && i+1 < len(lines) {
			i++
			line = strings.TrimSuffix(line, `\`) + " " + strings.TrimSpace(lines[i])
		}
		if cmd := strings.TrimSpace(line); !packageCmd.MatchString(cmd) && !rootCmd.MatchString(cmd) {
			out = append(out, lines[first:i+1]...)
			continue
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		var keep []string
		for _, part := range strings.Split(line, "&&") {
			part = strings.TrimSpace(part)
			switch {
			case packageCmd.MatchString(part + " "):
				packages = append(packages, packageNames(part)...)
			case rootCmd.MatchString(part + " "):
			default:
				keep = append(keep, part)
			}
		}
		if len(keep) == 0 {
			keep = []string{": # needs root: " + strings.TrimSpace(line)}
		}
		out = append(out, indent+strings.Join(keep, " && "))
	}
	slices.Sort(packages)
	packages = slices.Compact(packages)
	packages = slices.DeleteFunc(packages, func(p string) bool {
		return slices.Contains([]string{"curl", "tar", "unzip", "bash", "coreutils", "ca-certificates", "gzip", "grep", "sed"}, p)
	})
	if len(packages) > 0 {
		im.warn("The install script wanted to install packages, which needs root and was removed. Make sure the machine has: %s.", strings.Join(packages, ", "))
	}
	return strings.Join(out, "\n")
}

var packageName = regexp.MustCompile(`^[a-z0-9][a-z0-9+.:-]*$`)

func packageNames(cmd string) []string {
	var names []string
	seenVerb := false
	for _, w := range strings.Fields(cmd) {
		if w == "install" || w == "add" {
			seenVerb = true
			continue
		}
		if seenVerb && packageName.MatchString(w) {
			names = append(names, w)
		}
	}
	return names
}

var toolRe = regexp.MustCompile(`(?m)(?:^|[|;&(]|\bthen\b|\bdo\b|\bif\b)[ \t]*(jq|python3?|node|npm|git|wget|7z|7za|unrar|bsdtar|file|xmlstarlet|openssl|dotnet|cargo|go|make|gcc|cmake|yarn|pip3?|rsync|bunzip2|pv)[ \t]`)

func (im *importer) checkTools(script string) {
	var tools []string
	for _, m := range toolRe.FindAllStringSubmatch(script, -1) {
		if !slices.Contains(tools, m[1]) {
			tools = append(tools, m[1])
		}
	}
	if len(tools) > 0 {
		im.warn("The install script uses %s, which the panel does not provide. Install them on the machine or change the script.", strings.Join(tools, ", "))
	}
	for _, dir := range []string{"/usr/", "/etc/", "/opt/", "/root", "/var/"} {
		if strings.Contains(script, "> "+dir) || strings.Contains(script, "-o "+dir) || strings.Contains(script, "-O "+dir) || strings.Contains(script, "cd "+dir) {
			im.warn("The install script writes to %s, which does not work without root. Change it to use the server directory.", strings.TrimSuffix(dir, "/"))
		}
	}
	if im.t.Runtime.Java == "" && regexp.MustCompile(`(?m)\bjava\s+-`).MatchString(script) {
		im.warn("The install script runs Java, but the egg names no Java version. Set runtime.java.")
	}
}

func (im *importer) stop() {
	im.t.Stop.TimeoutSeconds = 30
	stop := im.egg.Config.Stop.clean()
	if !strings.HasPrefix(stop, "^") {
		if im.t.Stop.Command = oneLine(im.placeholders(stop)); stop == "" {
			im.t.Stop.Signal = "SIGTERM"
			im.warn("The egg does not say how to stop the server; it will be asked to end with SIGTERM.")
		} else if strings.Contains(im.t.Stop.Command, "{{") {
			im.warn("The stop command contains a placeholder, which is typed as it is.")
		}
		return
	}
	switch sig := strings.TrimPrefix(strings.ToUpper(strings.Trim(stop, "^")), "SIG"); sig {
	case "C", "INT":
		im.t.Stop.Signal = "SIGINT"
	case "TERM", "QUIT":
		im.t.Stop.Signal = "SIG" + sig
	default:
		im.t.Stop.Signal = "SIGINT"
		im.warn("The egg stops the server with %q, which is not supported; SIGINT is used instead.", stop)
	}
}

func (im *importer) ready() {
	var cfg struct {
		Done json.RawMessage `json:"done"`
	}
	_ = json.Unmarshal(im.egg.Config.Startup.raw, &cfg)
	var list []string
	var one string
	if json.Unmarshal(cfg.Done, &one) == nil {
		list = []string{one}
	} else {
		_ = json.Unmarshal(cfg.Done, &list)
	}
	var parts []string
	for _, s := range list {
		if strings.TrimSpace(s) == "" || strings.HasPrefix(strings.ToLower(s), "change ") {
			continue // the untouched example of the egg editor
		}
		if re, ok := strings.CutPrefix(s, "regex:"); ok {
			if _, err := regexp.Compile(re); err != nil {
				im.warn("The text that marks the server as started uses an unsupported regular expression and was dropped.")
				continue
			}
			parts = append(parts, re)
			continue
		}
		parts = append(parts, regexp.QuoteMeta(s))
	}
	if im.t.Ready.Regex = strings.Join(parts, "|"); im.t.Ready.Regex == "" {
		im.warn("The egg does not say which console line means the server has started, so it counts as running at once.")
	}
}

var listIndex = regexp.MustCompile(`\[([0-9]+)\]`)

var inList = regexp.MustCompile(`(^|\.)[0-9]+(\.|$)`)

// configures tells whether the egg writes settings into that file.
func (im *importer) configures(name string) bool {
	var files orderedMap
	_ = json.Unmarshal(im.egg.Config.Files.raw, &files)
	for _, file := range files {
		if strings.TrimLeft(file.key, "/") == name {
			return true
		}
	}
	return false
}

func (im *importer) files() {
	var files orderedMap
	_ = json.Unmarshal(im.egg.Config.Files.raw, &files)
	for _, file := range files {
		var spec struct {
			Parser string                     `json:"parser"`
			Find   map[string]json.RawMessage `json:"find"`
		}
		if err := json.Unmarshal([]byte(file.value), &spec); err != nil {
			im.warn("The settings for the file %s could not be read and were left out.", file.key)
			continue
		}
		cf := ConfigFile{Path: path.Clean(strings.TrimLeft(im.placeholders(file.key), "/")), Set: map[string]string{}}
		if strings.Contains(cf.Path, "{{") || strings.HasPrefix(cf.Path, "..") || cf.Path == "." {
			im.warn("The file %s has a changing name, which is not supported. Its settings were left out.", file.key)
			continue
		}
		switch spec.Parser {
		case "properties", "ini", "json", "yaml":
			cf.Format = spec.Parser
		case "yml":
			cf.Format = "yaml"
		case "file":
			cf.Format = "text"
		default:
			im.warn("The file %s uses the %q format, which is not supported. The game will use whatever the file says.", cf.Path, spec.Parser)
			continue
		}
		skipped := map[string][]string{} // reason -> keys
		for _, key := range slices.Sorted(maps.Keys(spec.Find)) {
			var value looseString
			why := "conditional replacements are not supported"
			if value.UnmarshalJSON(spec.Find[key]) == nil {
				why = im.addSet(&cf, key, strings.ReplaceAll(im.placeholders(string(value)), "/home/container", "."))
			}
			if why != "" {
				skipped[why] = append(skipped[why], strconv.Quote(key))
			}
		}
		for _, why := range slices.Sorted(maps.Keys(skipped)) {
			im.warn("In %s, these settings were left out because %s: %s.", cf.Path, why, strings.Join(skipped[why], ", "))
		}
		// Java escapes would confuse other programs that use this simple format.
		if cf.Format == "properties" && im.t.Runtime.Java == "" &&
			!slices.ContainsFunc(slices.Collect(maps.Keys(cf.Set)), func(k string) bool { return strings.Contains(k, ".") }) {
			cf.Format = "ini"
		}
		// As Pterodactyl does, or the first start would not know its port. Not for
		// plain text, which has only lines to replace, nor for entries of a list that
		// is not there yet.
		cf.Create = cf.Format != "text" &&
			!slices.ContainsFunc(slices.Collect(maps.Keys(cf.Set)), inList.MatchString)
		if len(cf.Set) > 0 {
			im.t.Files = append(im.t.Files, cf)
		}
	}
}

// addSet returns why a setting cannot be converted, or "".
func (im *importer) addSet(cf *ConfigFile, key, value string) string {
	switch cf.Format {
	case "text":
		if key, value = strings.TrimLeft(key, " \t"), strings.TrimLeft(value, " \t"); !strings.HasPrefix(value, key) {
			return "the new line does not start with the same text, so it could not be found again at the next start"
		}
	case "ini":
		// Pterodactyl splits at the first dot unless the section is in brackets.
		if rest, ok := strings.CutPrefix(key, "["); ok {
			section, name, _ := strings.Cut(rest, "].")
			key = section + "." + name
		} else if strings.Count(key, ".") > 1 {
			return "its name contains dots"
		}
	case "json", "yaml":
		key = listIndex.ReplaceAllString(key, ".$1")
		if strings.Contains(key, "*") {
			return "wildcards are not supported"
		}
	}
	probe := ConfigFile{Path: "x", Format: cf.Format, Set: map[string]string{key: value}}
	var c checker
	if probe.check(&c, "", func(string, string) {}); len(c.problems) > 0 {
		return "it cannot be written in this format"
	}
	cf.Set[key] = value
	return ""
}

// eula replaces the pop-up that Pterodactyl shows for eggs with this feature.
func (im *importer) eula() {
	if !slices.Contains(im.egg.Features, "eula") || slices.ContainsFunc(im.t.Variables, func(v Variable) bool { return v.Key == "EULA" }) {
		return
	}
	if slices.ContainsFunc(im.t.Files, func(f ConfigFile) bool { return f.Path == "eula.txt" }) {
		return
	}
	im.t.Variables = append(im.t.Variables, Variable{
		Key: "EULA", Name: "I accept the Minecraft EULA", Type: "bool", Default: "false", Required: true,
		Description: "Read it at https://aka.ms/MinecraftEULA",
	})
	im.t.Files = append(im.t.Files, ConfigFile{
		Path: "eula.txt", Format: "properties", Create: true, Set: map[string]string{"eula": "{{EULA}}"},
	})
	im.t.Notices = append(im.t.Notices, "You need to accept the Minecraft EULA: https://aka.ms/MinecraftEULA")
}

// unknownReferences adds a variable for every key that is used but not
// defined; eggs get away with that because the shell treats it as empty.
func (im *importer) unknownReferences() {
	known := map[string]bool{}
	for _, k := range Builtins {
		known[k] = true
	}
	for _, p := range im.t.Ports {
		known["PORT_"+strings.ToUpper(p.Name)] = true
	}
	for _, v := range im.t.Variables {
		known[v.Key] = true
	}
	fix := func(s string) string {
		for _, key := range references(s) {
			if known[key] {
				continue
			}
			im.warn("%s is used but not defined by the egg. It was added as an empty setting; fill it in or remove it.", key)
			if to := strings.ToUpper(key); !keyRe.MatchString(key) || reservedKey(key) {
				if to = "GAME_" + strings.Trim(to, "_"); known[to] {
					to += "_2"
				}
				s = regexp.MustCompile(`\{\{\s*`+key+`\s*\}\}`).ReplaceAllString(s, "{{"+to+"}}")
				key = to
			}
			known[key] = true
			im.t.Variables = append(im.t.Variables, Variable{Key: key, Name: key, Type: "string"})
		}
		return s
	}
	im.t.Start = fix(im.t.Start)
	for _, k := range slices.Sorted(maps.Keys(im.t.Env)) {
		im.t.Env[k] = fix(im.t.Env[k])
	}
	for _, f := range im.t.Files {
		for _, k := range slices.Sorted(maps.Keys(f.Set)) {
			f.Set[k] = fix(f.Set[k])
		}
	}
}
