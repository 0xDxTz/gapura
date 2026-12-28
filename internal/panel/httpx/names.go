package httpx

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// CleanName trims a display name and reports what is wrong with it, if anything.
func CleanName(s string) (name, problem string) {
	name = strings.TrimSpace(s)
	switch {
	case name == "":
		return name, "Enter a name."
	case utf8.RuneCountInString(name) > 64:
		return name, "Use at most 64 characters."
	case !utf8.ValidString(name) || strings.ContainsFunc(name, breaks):
		return name, "Use one line of plain text."
	case strings.ContainsFunc(name, turnsText):
		return name, "Leave out the invisible characters that change the direction of text."
	}
	return name, ""
}

// breaks finds control characters and the two that only exist to end a line.
func breaks(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }

// turnsText finds what makes a name read as another one, or reorders the text
// around it. Right-to-left scripts do without, and the joiners inside emoji are fine.
func turnsText(r rune) bool { return unicode.Is(unicode.Bidi_Control, r) }
