package shim

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

const (
	maxLineBytes   = 8 << 10
	maxEscapeBytes = 4 << 10 // an unterminated sequence must not swallow the console
)

type splitState uint8

const (
	inText splitState = iota
	afterEsc
	inIntermediate // ESC ( B and friends: ends at the first final byte
	inCSI
	inString // OSC, DCS, SOS, PM, APC: ends at BEL or ST
	inStringEsc
)

// Splitter turns raw program output into finished lines. SGR colour codes stay;
// every other control sequence and control character is removed. A lone
// carriage return restarts the line, as it would on a terminal.
type Splitter struct {
	Emit func(line string)

	line    []byte
	esc     []byte // the CSI sequence being read
	escLen  int
	state   splitState
	cr      bool
	flushed bool // the beginning of this line was already emitted as a prompt
}

func (s *Splitter) Write(p []byte) {
	for _, b := range p {
		if b == '\n' { // always ends a line, even inside a broken sequence
			s.state, s.cr = inText, false
			if len(s.line) > 0 || !s.flushed {
				s.emit()
			}
			s.flushed = false
			continue
		}
		s.step(b)
	}
}

func (s *Splitter) step(b byte) {
	if s.state != inText {
		if s.escLen++; s.escLen > maxEscapeBytes {
			s.state = inText
			return
		}
	}
	switch s.state {
	case inText:
		s.text(b)
	case afterEsc:
		switch {
		case b == '[':
			s.state, s.esc = inCSI, append(s.esc[:0], 0x1b, '[')
		case strings.IndexByte("]PX^_", b) >= 0:
			s.state = inString
		case b >= 0x20 && b <= 0x2f:
			s.state = inIntermediate
		case b != 0x1b:
			s.state = inText
		}
	case inIntermediate:
		if b < 0x20 || b > 0x2f {
			s.state = inText
		}
	case inCSI:
		switch {
		case b == 0x1b:
			s.state = afterEsc
		case b >= 0x40 && b <= 0x7e:
			s.state = inText
			if b == 'm' && len(s.esc) <= 64 && isSGR(s.esc[2:]) {
				s.put(append(s.esc, 'm')...)
			}
		case b >= 0x20:
			s.esc = append(s.esc, b)
		}
	case inString:
		switch b {
		case 0x07:
			s.state = inText
		case 0x1b:
			s.state = inStringEsc
		}
	case inStringEsc:
		s.state = inString
		if b == '\\' {
			s.state = inText
		}
	}
}

func isSGR(params []byte) bool {
	for _, c := range params {
		if (c < '0' || c > '9') && c != ';' && c != ':' {
			return false
		}
	}
	return true
}

func (s *Splitter) text(b byte) {
	switch {
	case b == '\r':
		s.cr = true
	case b == 0x1b:
		s.state, s.escLen = afterEsc, 0
	case b == '\t' || (b >= 0x20 && b != 0x7f):
		s.put(b)
	}
}

func (s *Splitter) put(b ...byte) {
	if s.cr {
		s.cr, s.line = false, s.line[:0]
	}
	s.line = append(s.line, b...)
	if len(s.line) >= maxLineBytes {
		s.emitWholeRunes()
		s.flushed = true
	}
}

// Pending reports whether an unterminated line is waiting.
func (s *Splitter) Pending() bool { return len(s.line) > 0 }

// Flush emits an unterminated line, such as a prompt.
func (s *Splitter) Flush() {
	if len(s.line) > 0 {
		s.emitWholeRunes()
		s.flushed, s.cr = true, false
	}
}

// emitWholeRunes keeps a character that is still incomplete for the next line.
func (s *Splitter) emitWholeRunes() {
	for i := 1; i < utf8.UTFMax && i < len(s.line); i++ {
		if tail := s.line[len(s.line)-i:]; utf8.RuneStart(tail[0]) {
			if !utf8.FullRune(tail) {
				rest := bytes.Clone(tail)
				s.line = s.line[:len(s.line)-i]
				s.emit()
				s.line = append(s.line, rest...)
				return
			}
			break
		}
	}
	s.emit()
}

func (s *Splitter) emit() {
	text := strings.ToValidUTF8(string(s.line), "\uFFFD")
	if bytes.IndexByte(s.line, 0xc2) >= 0 {
		text = strings.Map(func(r rune) rune {
			if r >= 0x80 && r < 0xa0 { // C1 controls, some terminals obey them
				return -1
			}
			return r
		}, text)
	}
	s.line = s.line[:0]
	s.Emit(text)
}

// plain removes the SGR sequences the Splitter kept, so that a colourful
// console still matches the template's ready expression.
func plain(text string) string {
	if strings.IndexByte(text, 0x1b) < 0 {
		return text
	}
	var b strings.Builder
	for {
		i := strings.IndexByte(text, 0x1b)
		if i < 0 {
			b.WriteString(text)
			return b.String()
		}
		b.WriteString(text[:i])
		m := strings.IndexByte(text[i:], 'm')
		if m < 0 {
			return b.String()
		}
		text = text[i+m+1:]
	}
}
