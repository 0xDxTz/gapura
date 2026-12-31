package template

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"

	"github.com/0xDxTz/gapura/internal/platform"
)

const maxTemplateBytes = 256 << 10

// Problem is one thing wrong with a template.
type Problem struct {
	Path    string // "variables[2].pattern"
	Line    int    // 1-based; 0 when the template did not come from YAML
	Message string
}

// Problems is the error Validate and Parse return, so authors see everything
// that is wrong at once.
type Problems []Problem

func (ps Problems) Error() string {
	lines := make([]string, len(ps))
	for i, p := range ps {
		if p.Line > 0 {
			lines[i] = fmt.Sprintf("line %d: ", p.Line)
		}
		if p.Path != "" {
			lines[i] += p.Path + ": "
		}
		lines[i] += p.Message
	}
	return strings.Join(lines, "\n")
}

// Parse reads one template from YAML. Unknown fields are errors: a misspelled
// field would otherwise be ignored and surprise the author much later.
func Parse(b []byte) (Template, error) {
	var t Template
	if len(b) > maxTemplateBytes {
		return t, Problems{{Message: fmt.Sprintf("a template may be at most %d KiB", maxTemplateBytes>>10)}}
	}
	file, err := parseYAML(b)
	if err != nil {
		return t, yamlProblem(err)
	}
	if len(file.Docs) != 1 || file.Docs[0].Body == nil {
		return t, Problems{{Message: "expected exactly one YAML document"}}
	}
	if err := yaml.UnmarshalWithOptions(b, &t, yaml.Strict()); err != nil {
		return Template{}, yamlProblem(err)
	}
	if err := t.Validate(); err != nil {
		var ps Problems
		if errors.As(err, &ps) {
			for i := range ps {
				ps[i].Line = lineOf(file, ps[i].Path)
			}
		}
		return Template{}, err
	}
	return t.withLists(), nil
}

// withLists makes missing lists empty instead of nil, because API clients
// expect [] and not null.
func (t Template) withLists() Template {
	t.Systems = slices.Clone(t.On())
	t.Variables = append([]Variable{}, t.Variables...)
	t.Ports = append([]Port{}, t.Ports...)
	t.Files = append([]ConfigFile{}, t.Files...)
	return t
}

// Marshal writes a template as YAML that a person would enjoy editing.
func Marshal(t Template) ([]byte, error) {
	if slices.Equal(t.Systems, []string{platform.Linux}) {
		t.Systems = nil // goes without saying
	}
	b, err := yaml.MarshalWithOptions(t,
		yaml.Indent(2),
		yaml.IndentSequence(true),
		yaml.UseLiteralStyleIfMultiline(true),
	)
	if err != nil {
		return nil, fmt.Errorf("write template: %w", err)
	}
	return blankLine.ReplaceAll(b, nil), nil // the encoder indents empty lines
}

var blankLine = regexp.MustCompile(`(?m)^[ \t]+$`)

// maxYAMLDepth is far beyond any real config, and far below what would exhaust
// the stack of the recursive parser.
const maxYAMLDepth = 200

// parseYAML parses text we do not trust. Aliases are refused: nothing here
// needs them and they are how a small file becomes a huge one.
func parseYAML(b []byte) (*ast.File, error) {
	if tooDeep(b) {
		return nil, errors.New("the YAML is nested too deeply")
	}
	file, err := parser.ParseBytes(b, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var v aliasFinder
	for _, doc := range file.Docs {
		if doc.Body != nil {
			ast.Walk(&v, doc.Body)
		}
	}
	if v.found != nil {
		return nil, Problems{{Line: v.found.Position.Line, Message: "YAML aliases (*name) are not supported"}}
	}
	return file, nil
}

type aliasFinder struct{ found *token.Token }

func (f *aliasFinder) Visit(n ast.Node) ast.Visitor {
	if n.Type() == ast.AliasType && f.found == nil {
		f.found = n.GetToken()
	}
	return f
}

// tooDeep overestimates nesting without parsing: brackets that are never
// closed, plus "- - - -" runs and indentation on one line.
func tooDeep(b []byte) bool {
	flow := 0
	for line := range bytes.Lines(b) {
		block := bytes.Count(line, []byte("- ")) + bytes.Count(line, []byte("? ")) + bytes.Count(line, []byte(": "))
		trimmed := bytes.TrimLeft(line, " -?")
		if indent := len(line) - len(trimmed); indent > 4*maxYAMLDepth || (block > maxYAMLDepth && indent > maxYAMLDepth) {
			return true
		}
		for _, c := range line {
			switch c {
			case '[', '{':
				flow++
			case ']', '}':
				flow = max(0, flow-1)
			}
			if flow > maxYAMLDepth {
				return true
			}
		}
	}
	return false
}

func yamlProblem(err error) error {
	var ps Problems
	if errors.As(err, &ps) {
		return ps
	}
	var ye interface {
		GetToken() *token.Token
		GetMessage() string
	}
	if errors.As(err, &ye) {
		p := Problem{Message: ye.GetMessage()}
		if tk := ye.GetToken(); tk != nil && tk.Position != nil {
			p.Line = tk.Position.Line
		}
		return Problems{p}
	}
	return Problems{{Message: err.Error()}}
}

// lineOf finds the line of a path such as "variables[2].pattern", falling back
// to the closest parent that exists in the file (for missing fields).
func lineOf(file *ast.File, path string) int {
	for path != "" {
		if p, err := yaml.PathString("$." + path); err == nil {
			if n, err := p.FilterFile(file); err == nil && n != nil {
				return firstLine(n)
			}
		}
		path = path[:max(0, strings.LastIndexAny(path, ".["))]
	}
	return 1
}

func firstLine(n ast.Node) int {
	switch n := n.(type) {
	case *ast.MappingNode:
		if len(n.Values) > 0 {
			return n.Values[0].Key.GetToken().Position.Line
		}
	case *ast.MappingValueNode:
		return n.Key.GetToken().Position.Line
	}
	return n.GetToken().Position.Line
}
