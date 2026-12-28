package template

import (
	"regexp"
	"slices"
)

var placeholder = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// Expand replaces {{KEY}} with vars[KEY]. Unknown keys stay as they are, so a
// typo is visible instead of silently empty. Values are inserted literally: a
// value that itself contains {{KEY}} is not expanded again.
func Expand(s string, vars map[string]string) string {
	return placeholder.ReplaceAllStringFunc(s, func(m string) string {
		if v, ok := vars[placeholder.FindStringSubmatch(m)[1]]; ok {
			return v
		}
		return m
	})
}

// references returns every distinct KEY used as {{KEY}} in s, in order.
func references(s string) []string {
	var keys []string
	for _, m := range placeholder.FindAllStringSubmatch(s, -1) {
		if !slices.Contains(keys, m[1]) {
			keys = append(keys, m[1])
		}
	}
	return keys
}
