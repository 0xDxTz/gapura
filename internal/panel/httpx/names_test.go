package httpx

import (
	"strings"
	"testing"
)

func TestCleanName(t *testing.T) {
	for _, good := range []string{"Sunda Survival", "خادم ماين كرافت", "שרת 1", "🏝️ 👨\u200d👩\u200d👧", strings.Repeat("ä", 64)} {
		if name, problem := CleanName(" " + good + " "); name != good || problem != "" {
			t.Errorf("%q became %q: %s", good, name, problem)
		}
	}
	bad := []string{"", " ", "a\nb", "a\x1b[31m", "a\x00", "a\u2028b", "a\u2029b", "\xff", strings.Repeat("a", 65)}
	for _, r := range "\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069\u200e\u200f\u061c" {
		bad = append(bad, "a"+string(r)+"b")
	}
	for _, name := range bad {
		if _, problem := CleanName(name); problem == "" {
			t.Errorf("%q was accepted", name)
		}
	}
}
