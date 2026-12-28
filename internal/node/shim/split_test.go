package shim

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func split(chunks ...string) []string {
	got := []string{}
	s := Splitter{Emit: func(l string) { got = append(got, l) }}
	for _, c := range chunks {
		if c == "<idle>" {
			s.Flush()
		} else {
			s.Write([]byte(c))
		}
	}
	return got
}

func TestSplitter(t *testing.T) {
	for name, tc := range map[string]struct{ in, want []string }{
		"lines across chunks":     {[]string{"he", "llo\nwor", "ld\n"}, []string{"hello", "world"}},
		"crlf and blank lines":    {[]string{"a\r\n\r", "\nb\r\r\n"}, []string{"a", "", "b"}},
		"carriage return redraws": {[]string{"10%\r20%\r30%\n"}, []string{"30%"}},
		"keeps colour":            {[]string{"\x1b[1;3", "1mred\x1b[0m\n"}, []string{"\x1b[1;31mred\x1b[0m"}},
		"drops cursor movement":   {[]string{"\x1b[2J\x1b[Hhi\x1b[K\x1b[?25l\x1b[>4m\n"}, []string{"hi"}},
		"drops titles":            {[]string{"\x1b]0;evil\x07a\x1b]0;x\x1b\\b\x1bP1$q\x1b\\c\n"}, []string{"abc"}},
		"drops charset and misc":  {[]string{"\x1b(Ba\x1b=b\x1bcc\x00\x08\x7f\n"}, []string{"abc"}},
		"newline ends a sequence": {[]string{"\x1b]0;never closed\nnext\n"}, []string{"", "next"}},
		"c1 controls":             {[]string{"a\u009b2Jb ©\n"}, []string{"a2Jb ©"}},
		"invalid utf8":            {[]string{"a\xffb\n"}, []string{"a\uFFFDb"}},
		"prompt then answer":      {[]string{"name> ", "<idle>", "<idle>", "bob\n", "ok\n"}, []string{"name> ", "bob", "ok"}},
		"prompt then newline":     {[]string{"> ", "<idle>", "\n\n"}, []string{"> ", ""}},
		"prompt redrawn by jline": {[]string{"> ", "<idle>", "\r\x1b[Kjoined\n"}, []string{"> ", "joined"}},
		"flush keeps half a rune": {[]string{"x\xe2\x82", "<idle>", "\xac\n"}, []string{"x", "€"}},
	} {
		if got := split(tc.in...); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestSplitterCapsLines(t *testing.T) {
	in := strings.Repeat("é", maxLineBytes) // odd cap position inside runes
	got := split("x"+in, "\n")
	if strings.Join(got, "") != "x"+in {
		t.Fatal("a long line lost characters")
	}
	for _, l := range got {
		if len(l) > maxLineBytes || !utf8.ValidString(l) {
			t.Fatalf("bad piece of %d bytes", len(l))
		}
	}
	if got := split("\x1b]" + strings.Repeat("x", 3*maxEscapeBytes) + "\n"); len(got[0]) == 0 {
		t.Fatal("an endless sequence must not hide everything")
	}
}

func TestPlain(t *testing.T) {
	if got := plain("\x1b[32m[INFO]\x1b[0m Done (1.2s)!"); got != "[INFO] Done (1.2s)!" {
		t.Fatalf("got %q", got)
	}
}

func FuzzSplitter(f *testing.F) {
	f.Add([]byte("a\x1b[31mb\r\n\x1b]0;x\x07\xe2\x82"))
	f.Fuzz(func(t *testing.T, b []byte) {
		s := Splitter{Emit: func(l string) {
			if !utf8.ValidString(l) || len(l) > 3*maxLineBytes || strings.ContainsAny(plain(l), "\x1b\r\n\x07") {
				t.Fatalf("bad line %q", l)
			}
		}}
		s.Write(b)
		s.Flush()
	})
}
