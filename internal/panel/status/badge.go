package status

import (
	"fmt"
	"html"
	"strings"
	"unicode"

	"github.com/0xDxTz/game-panel/internal/api"
)

// The badge brings its own background, so it reads the same on light and dark
// pages. Colours are those of the dark theme, see docs/design.md.
var stateColor = map[string]string{"online": "#5fc58c", "starting": "#ee9a55", "sleeping": "#a3b2a9", "offline": "#84958b"}

// badge draws "name | online 5/20". Only attributes, no <style>: a style would
// be blocked by our own security headers when the picture is opened by itself.
func badge(p api.PublicStatus) []byte {
	name, state := clean(p.Name), p.State
	if r := []rune(name); len(r) > 32 {
		name = string(r[:31]) + "…"
	}
	if p.Players != nil {
		state += fmt.Sprintf(" %d/%d", p.Players.Online, p.Players.Max)
	}
	const pad = 8
	nameWidth, stateWidth := textWidth(name), textWidth(state)
	left, right := nameWidth+2*pad, stateWidth+2*pad
	name, state = html.EscapeString(name), html.EscapeString(state)
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" width="%[1]d" height="22" viewBox="0 0 %[1]d 22" role="img" aria-label="%[2]s: %[3]s">`+
		`<title>%[2]s: %[3]s</title>`+
		`<clipPath id="r"><rect width="%[1]d" height="22" rx="5"/></clipPath>`+
		`<g clip-path="url(#r)"><rect width="%[4]d" height="22" fill="#1d2723"/><rect x="%[4]d" width="%[5]d" height="22" fill="%[6]s"/></g>`+
		`<rect x=".5" y=".5" width="%[7]d" height="21" rx="4.5" fill="none" stroke="#5d6e66"/>`+
		`<g font-family="'Plus Jakarta Sans',Verdana,'DejaVu Sans',sans-serif" font-size="11" font-weight="600">`+
		`<text x="%[8]d" y="15" textLength="%[9]d" lengthAdjust="spacingAndGlyphs" fill="#eaf0ea">%[2]s</text>`+
		`<text x="%[10]d" y="15" textLength="%[11]d" lengthAdjust="spacingAndGlyphs" fill="#0e1412">%[3]s</text></g></svg>`,
		left+right, name, state, left, right, stateColor[p.State], left+right-1, pad, nameWidth, left+pad, stateWidth)
}

// textWidth estimates pixels. The viewer's font is unknown; textLength then
// makes the text fit exactly.
func textWidth(s string) int {
	w := 0.0
	for _, r := range s {
		switch {
		case strings.ContainsRune("iIljtf.,:;'|!()[]/ ", r):
			w += 4
		case strings.ContainsRune("mwMW@%", r):
			w += 10
		case r >= 0x1100: // CJK, emoji
			w += 12
		case unicode.IsUpper(r):
			w += 8
		default:
			w += 7
		}
	}
	return max(int(w), 1)
}

// clean drops what XML does not allow at all, not even escaped.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
}
