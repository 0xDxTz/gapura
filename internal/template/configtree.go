package template

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
)

// JSON and YAML are edited in the text itself, at the exact position of a
// value, instead of decoding and writing the file again: that is the only way
// to keep comments, order, number spelling and layout.

var numberRe = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

// literal is the JSON (and so also YAML) spelling of a value. Text stays text
// where the file already holds text; elsewhere numbers and booleans are recognised.
func (e edit) literal(isString bool) string {
	if !isString && !e.forceString && (e.value == "true" || e.value == "false" || numberRe.MatchString(e.value)) {
		return e.value
	}
	return quoteJSON(e.value)
}

func quoteJSON(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return strings.TrimSuffix(b.String(), "\n")
}

// ---------- JSON ----------

func patchJSON(old []byte, edits []edit) ([]byte, error) {
	b, bom := bytes.CutPrefix(old, utf8BOM)
	fresh := len(bytes.TrimSpace(b)) == 0
	if fresh {
		b = []byte("{}")
	}
	if !json.Valid(b) {
		var v any
		return nil, fmt.Errorf("is not valid JSON: %w", json.Unmarshal(b, &v))
	}
	var err error
	for _, e := range edits {
		if b, err = setJSON(b, strings.Split(e.key, "."), e); err != nil {
			return nil, fmt.Errorf("%s: %w", e.key, err)
		}
	}
	if fresh {
		var out bytes.Buffer
		if err := json.Indent(&out, b, "", "  "); err != nil {
			return nil, err
		}
		out.WriteByte('\n')
		b = out.Bytes()
	}
	if bom {
		b = append(bytes.Clone(utf8BOM), b...)
	}
	return b, nil
}

func setJSON(b []byte, keys []string, e edit) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	for depth, key := range keys {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		inside := int(dec.InputOffset())
		var found bool
		switch tok {
		case json.Delim('{'):
			for dec.More() && !found {
				name, err := dec.Token()
				if err != nil {
					return nil, err
				}
				if found = name == key; !found {
					if err := skipJSON(dec); err != nil {
						return nil, err
					}
				}
			}
			if !found {
				return insertJSON(b, inside, keys[depth:], e), nil
			}
		case json.Delim('['):
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 {
				return nil, fmt.Errorf("%q is not a list index", key)
			}
			for i := 0; dec.More() && !found; i++ {
				if found = i == index; !found {
					if err := skipJSON(dec); err != nil {
						return nil, err
					}
				}
			}
			if !found {
				return nil, fmt.Errorf("the list has no item %d", index)
			}
		default:
			return nil, fmt.Errorf("%q is a plain value and cannot contain %q", strings.Join(keys[:depth], "."), key)
		}
	}
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	end := int(dec.InputOffset())
	if raw[0] == '{' || raw[0] == '[' {
		return nil, errors.New("holds several values and cannot be replaced by one")
	}
	return splice(b, end-len(raw), end, e.literal(raw[0] == '"')), nil
}

func skipJSON(dec *json.Decoder) error {
	var raw json.RawMessage
	return dec.Decode(&raw)
}

// insertJSON adds keys (nesting as needed) as the first member of the object
// whose content starts at pos, copying the layout of the member that was first.
func insertJSON(b []byte, pos int, keys []string, e edit) []byte {
	value := e.literal(false)
	for i := len(keys) - 1; i > 0; i-- {
		value = "{" + quoteJSON(keys[i]) + ": " + value + "}"
	}
	member := quoteJSON(keys[0]) + ": " + value
	next := pos
	for next < len(b) && strings.IndexByte(" \t\r\n", b[next]) >= 0 {
		next++
	}
	if b[next] == '}' {
		return splice(b, pos, next, member)
	}
	space := string(b[pos:next])
	if space == "" {
		return splice(b, pos, pos, member+", ")
	}
	return splice(b, pos, next, space+member+","+space)
}

func splice(b []byte, from, to int, s string) []byte {
	out := make([]byte, 0, len(b)-(to-from)+len(s))
	out = append(out, b[:from]...)
	out = append(out, s...)
	return append(out, b[to:]...)
}

// ---------- YAML ----------

func patchYAML(old []byte, edits []edit) ([]byte, error) {
	t := splitText(old)
	for _, e := range edits {
		keys := strings.Split(e.key, ".")
		before, err := decodeYAML(t.lines)
		if err != nil {
			return nil, err
		}
		value, err := t.setYAML(keys, e)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.key, err)
		}
		// Editing YAML as text is only acceptable because the result is proven:
		// it must decode to the old document with exactly this value changed.
		after, err := decodeYAML(t.lines)
		if err != nil || !reflect.DeepEqual(setValue(before, keys, value), after) {
			return nil, fmt.Errorf("%s: the YAML around this key is written in a way that cannot be changed safely", e.key)
		}
	}
	return t.bytes(), nil
}

func decodeYAML(lines []string) (any, error) {
	src := []byte(strings.Join(lines, "\n") + "\n")
	if _, err := parseYAML(src); err != nil {
		return nil, fmt.Errorf("is not valid YAML: %w", yamlProblem(err))
	}
	var v any
	if err := yaml.Unmarshal(src, &v); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("is not valid YAML: %w", yamlProblem(err))
	}
	return v, nil
}

// setValue mirrors setYAML on the decoded document.
func setValue(doc any, keys []string, value any) any {
	if len(keys) == 0 {
		return value
	}
	switch d := doc.(type) {
	case nil:
		return map[string]any{keys[0]: setValue(nil, keys[1:], value)}
	case map[string]any:
		d[keys[0]] = setValue(d[keys[0]], keys[1:], value)
		return d
	case []any:
		if i, err := strconv.Atoi(keys[0]); err == nil && i >= 0 && i < len(d) {
			d[i] = setValue(d[i], keys[1:], value)
		}
		return d
	}
	return doc
}

// setYAML changes t.lines and returns the value as YAML decodes it.
func (t *textFile) setYAML(keys []string, e edit) (any, error) {
	file, err := parseYAML([]byte(strings.Join(t.lines, "\n") + "\n"))
	if err != nil {
		return nil, err
	}
	var node ast.Node
	if len(file.Docs) > 0 {
		node = file.Docs[0].Body
	}
	var parent *ast.MappingValueNode
	depth := 0
walk:
	for ; depth < len(keys); depth++ {
		switch n := node.(type) {
		case *ast.MappingNode:
			child := findKey(n, keys[depth])
			if child == nil {
				break walk
			}
			parent, node = child, child.Value
		case *ast.SequenceNode:
			i, err := strconv.Atoi(keys[depth])
			if err != nil || i < 0 || i >= len(n.Values) {
				return nil, fmt.Errorf("the list has no item %s", keys[depth])
			}
			parent, node = nil, n.Values[i]
		case nil, *ast.NullNode, *ast.CommentGroupNode:
			break walk
		default:
			return nil, fmt.Errorf("%q is a plain value and cannot contain %q", strings.Join(keys[:depth], "."), keys[depth])
		}
	}

	if depth == len(keys) {
		return t.replaceYAML(parent, node, e)
	}

	text := e.literal(false)
	block := nestYAML(keys[depth:], text)
	switch n := node.(type) {
	case *ast.MappingNode:
		if n.IsFlowStyle {
			pos := n.Start.Position
			for i := len(keys) - 1; i > depth; i-- {
				text = "{" + quoteJSON(keys[i]) + ": " + text + "}"
			}
			text = yamlKey(keys[depth]) + ": " + text
			if len(n.Values) > 0 {
				text += ", "
			}
			t.insertAt(pos.Line-1, pos.Column, text)
			break
		}
		indent := n.Values[0].Key.GetToken().Position.Column - 1
		if parent == nil && depth == 0 {
			t.lines = append(t.lines, indentAll(block, indent)...)
			break
		}
		// Right under the parent key; the end of a block is much harder to find.
		first := n.Values[0].Key.GetToken().Position.Line - 1
		if parent != nil {
			first = parent.Key.GetToken().Position.Line
		} else {
			return nil, errors.New("adding a key inside a list item is not supported")
		}
		t.insertLines(first, indentAll(block, indent))
	default: // nothing there yet
		if parent == nil {
			t.lines = append(t.lines, block...)
			break
		}
		at := parent.Key.GetToken().Position
		if n, ok := node.(*ast.NullNode); ok && n.GetToken().Origin != "" && strings.TrimSpace(n.GetToken().Value) != "" {
			// "key: null" or "key: ~": drop the null, then nest below.
			t.cutScalar(parent)
		}
		t.insertLines(at.Line, indentAll(block, at.Column-1+2))
	}
	return literalValue(e.literal(false)), nil
}

func (t *textFile) replaceYAML(parent *ast.MappingValueNode, node ast.Node, e edit) (any, error) {
	_, isString := node.(*ast.StringNode)
	_, isBlock := node.(*ast.LiteralNode)
	switch node.(type) {
	case *ast.MappingNode, *ast.SequenceNode:
		return nil, errors.New("holds several values and cannot be replaced by one")
	}
	text := e.literal(isString || isBlock)
	if parent == nil {
		return nil, errors.New("replacing an item of a list is not supported")
	}
	t.cutScalar(parent)
	colon := parent.Start.Position
	t.insertAt(colon.Line-1, colon.Column, " "+text)
	return literalValue(text), nil
}

// cutScalar removes the value after a key's colon, keeping a comment behind it.
func (t *textFile) cutScalar(mv *ast.MappingValueNode) {
	row, col := mv.Start.Position.Line-1, mv.Start.Position.Column
	line := []rune(t.lines[row])
	col = min(col, len(line))
	head, tail := string(line[:col]), string(line[col:])
	flow := mv.IsFlowStyle || mv.CollectEntry != nil || inFlow(head)
	rest, closed := afterScalar(tail, flow)
	t.lines[row] = head + rest
	if flow {
		return
	}
	// A value over several lines: everything indented deeper than its key.
	if _, block := mv.Value.(*ast.LiteralNode); block || !closed || strings.TrimSpace(tail) == "" || nextIsDeeper(t.lines, row, mv.Key.GetToken().Position.Column-1) {
		keyIndent := mv.Key.GetToken().Position.Column - 1
		end := row + 1
		for end < len(t.lines) {
			l := t.lines[end]
			if strings.TrimSpace(l) != "" && len(l)-len(strings.TrimLeft(l, " ")) <= keyIndent {
				break
			}
			end++
		}
		for end > row+1 && strings.TrimSpace(t.lines[end-1]) == "" {
			end--
		}
		t.lines = append(t.lines[:row+1], t.lines[end:]...)
	}
}

func nextIsDeeper(lines []string, row, indent int) bool {
	for _, l := range lines[row+1:] {
		s := strings.TrimLeft(l, " ")
		if s == "" || s[0] == '#' {
			continue
		}
		return len(l)-len(s) > indent
	}
	return false
}

func inFlow(head string) bool { return strings.Count(head, "{") > strings.Count(head, "}") }

// afterScalar returns what follows the scalar at the start of s (a comment or,
// in flow style, the closing bracket), and whether a quoted scalar was closed.
func afterScalar(s string, flow bool) (rest string, closed bool) {
	i := len(s) - len(strings.TrimLeft(s, " \t"))
	if i == len(s) {
		return "", true
	}
	if q := s[i]; q == '"' || q == '\'' {
		for i++; i < len(s); i++ {
			if s[i] == '\\' && q == '"' {
				i++
			} else if s[i] == q {
				if q == '\'' && i+1 < len(s) && s[i+1] == q {
					i++
					continue
				}
				return s[i+1:], true
			}
		}
		return "", false
	}
	for ; i < len(s); i++ {
		if s[i] == '#' && i > 0 && (s[i-1] == ' ' || s[i-1] == '\t') {
			return " " + s[i:], true
		}
		if flow && strings.IndexByte(",}]", s[i]) >= 0 {
			return s[i:], true
		}
	}
	return "", true
}

func findKey(n *ast.MappingNode, key string) *ast.MappingValueNode {
	for _, v := range n.Values {
		if tk := v.Key.GetToken(); tk != nil && tk.Value == key {
			return v
		}
	}
	return nil
}

func nestYAML(keys []string, value string) []string {
	lines := make([]string, len(keys))
	for i, k := range keys {
		lines[i] = strings.Repeat("  ", i) + yamlKey(k) + ":"
	}
	lines[len(lines)-1] += " " + value
	return lines
}

var plainKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

func yamlKey(k string) string {
	switch strings.ToLower(k) {
	case "true", "false", "null", "yes", "no", "on", "off", "y", "n":
		return quoteJSON(k)
	}
	if plainKeyRe.MatchString(k) {
		return k
	}
	return quoteJSON(k)
}

func literalValue(text string) any {
	var v any
	_ = yaml.Unmarshal([]byte(text), &v) // text is our own JSON literal
	return v
}

func indentAll(lines []string, n int) []string {
	for i := range lines {
		lines[i] = strings.Repeat(" ", n) + lines[i]
	}
	return lines
}

func (t *textFile) insertLines(at int, lines []string) {
	at = min(at, len(t.lines))
	t.lines = append(t.lines[:at:at], append(lines, t.lines[at:]...)...)
}

func (t *textFile) insertAt(row, col int, s string) {
	line := []rune(t.lines[row])
	col = min(col, len(line))
	t.lines[row] = string(line[:col]) + s + string(line[col:])
}
