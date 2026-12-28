package template

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/goccy/go-yaml"
)

// ReadSettings is the reverse of ApplyFile: it finds out what the variables of
// a template are set to in an existing config file, by variable key. A server
// that moves in keeps its settings that way, instead of having them replaced by
// the defaults at the first start. Whatever is not there is missing.
func ReadSettings(f ConfigFile, content []byte) map[string]string {
	if len(content) > maxConfigBytes {
		return nil
	}
	lookup := finder(f.Format, content)
	if lookup == nil {
		return nil
	}
	out := map[string]string{}
	for key, set := range f.Set {
		if f.Format == "json" || f.Format == "yaml" {
			if n := len(set); n >= 2 && set[0] == '"' && set[n-1] == '"' {
				set = set[1 : n-1]
			}
		}
		at := placeholder.FindStringSubmatchIndex(set)
		if at == nil || placeholder.MatchString(set[at[1]:]) || slices.Contains(Builtins, set[at[2]:at[3]]) {
			continue // no variable, or not clear which one
		}
		value, ok := lookup(key)
		if ok {
			value, ok = strings.CutPrefix(value, set[:at[0]])
		}
		if ok {
			value, ok = strings.CutSuffix(value, set[at[1]:])
		}
		if ok {
			out[set[at[2]:at[3]]] = value
		}
	}
	return out
}

func finder(format string, content []byte) func(key string) (string, bool) {
	t := splitText(content)
	switch format {
	case "properties":
		values := map[string]string{}
		for i := 0; i < len(t.lines); i++ {
			line := strings.TrimLeft(t.lines[i], " \t\f")
			if line == "" || line[0] == '#' || line[0] == '!' {
				continue
			}
			for continues(line) && i+1 < len(t.lines) {
				i++
				line = line[:len(line)-1] + strings.TrimLeft(t.lines[i], " \t\f")
			}
			values[propertyKey(line)] = propertyValue(line)
		}
		return func(key string) (string, bool) { v, ok := values[key]; return v, ok }
	case "ini":
		return t.findINI
	case "text":
		return func(key string) (string, bool) {
			for _, l := range t.lines {
				if l = strings.TrimSpace(l); strings.HasPrefix(l, strings.TrimSpace(key)) {
					return l, true
				}
			}
			return "", false
		}
	case "json", "yaml":
		var doc any
		var err error
		if format == "json" {
			dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(content, utf8BOM)))
			dec.UseNumber()
			err = dec.Decode(&doc)
		} else if _, err = parseYAML(content); err == nil {
			err = yaml.Unmarshal(content, &doc)
		}
		if err != nil {
			return nil
		}
		return func(key string) (string, bool) { return findPath(doc, strings.Split(key, ".")) }
	}
	return nil
}

func (t textFile) findINI(key string) (value string, ok bool) {
	section := ""
	if i := strings.LastIndexByte(key, '.'); i >= 0 {
		section, key = key[:i], key[i+1:]
	}
	in := section == ""
	for _, l := range t.lines {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			in = section != "" && strings.EqualFold(strings.TrimSpace(l[1:len(l)-1]), section)
			continue
		}
		name, v, found := strings.Cut(l, "=")
		if in && found && l[0] != ';' && l[0] != '#' && strings.EqualFold(strings.TrimSpace(name), key) {
			value, ok = strings.TrimSpace(v), true
		}
	}
	return value, ok
}

func findPath(doc any, keys []string) (string, bool) {
	for _, k := range keys {
		switch d := doc.(type) {
		case map[string]any:
			doc = d[k]
		case []any:
			i, err := strconv.Atoi(k)
			if err != nil || i < 0 || i >= len(d) {
				return "", false
			}
			doc = d[i]
		default:
			return "", false
		}
	}
	switch doc.(type) {
	case nil, map[string]any, []any:
		return "", false
	}
	return fmt.Sprint(doc), true
}

// propertyValue is what follows the key of a (joined) line of a .properties
// file, without its escapes.
func propertyValue(line string) string {
	i := 0
	for i < len(line) && !strings.ContainsRune("=: \t\f", rune(line[i])) {
		if line[i] == '\\' {
			i++
		}
		i++
	}
	rest := strings.TrimLeft(line[min(i, len(line)):], " \t\f")
	if rest != "" && (rest[0] == '=' || rest[0] == ':') {
		rest = strings.TrimLeft(rest[1:], " \t\f")
	}
	var b strings.Builder
	var units []uint16 // \uXXXX in a row may be one character
	flush := func() {
		b.WriteString(string(utf16.Decode(units)))
		units = units[:0]
	}
	for i := 0; i < len(rest); i++ {
		if rest[i] != '\\' || i+1 == len(rest) {
			flush()
			b.WriteByte(rest[i])
			continue
		}
		i++
		if rest[i] == 'u' && i+4 < len(rest) {
			if n, err := strconv.ParseUint(rest[i+1:i+5], 16, 16); err == nil {
				units = append(units, uint16(n))
				i += 4
				continue
			}
		}
		flush()
		switch rest[i] {
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 'f':
			b.WriteByte('\f')
		default:
			b.WriteByte(rest[i])
		}
	}
	flush()
	return b.String()
}
