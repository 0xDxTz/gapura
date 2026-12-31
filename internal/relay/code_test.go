package relay

import (
	"bytes"
	"strings"
	"testing"
)

func TestCode(t *testing.T) {
	token, hash := NewToken()
	if len(hash) != 64 || hash != HashToken(token) || strings.Contains(hash, token) {
		t.Errorf("%q %q", token, hash)
	}
	for _, host := range []string{"vps.example.com", "8.8.4.4", "2001:db8::1"} {
		c := Code{Host: host, Port: 8421, Token: token, Pin: bytes.Repeat([]byte{7}, 32)}
		got, err := ParseCode("  " + c.String() + "\n")
		if err != nil || got.Address() != c.Address() || got.Token != token || !bytes.Equal(got.Pin, c.Pin) {
			t.Errorf("%s: %+v %v", c.String(), got, err)
		}
	}
	good := Code{Host: "a.example", Port: 1, Token: token, Pin: make([]byte, 32)}.String()
	for _, bad := range []string{"", "@", "x", strings.Replace(good, "gpr_", "gpn_", 1), strings.Replace(good, "a.example", "a b", 1), strings.Replace(good, "a.example", "a/b", 1),
		strings.Replace(good, ":1", ":0", 1), strings.Replace(good, ":1", ":99999", 1), strings.Replace(good, ".", "", 1), good[10:], strings.Replace(good, "@", "A@", 1), good + "@b:1"} {
		if c, err := ParseCode(bad); err == nil {
			t.Errorf("%q became %+v", bad, c)
		}
	}
}

func FuzzParseCode(f *testing.F) {
	f.Add("gpr_x.y@h:1")
	f.Fuzz(func(t *testing.T, s string) {
		if c, err := ParseCode(s); err == nil {
			if again, err := ParseCode(c.String()); err != nil || again.String() != c.String() {
				t.Errorf("%q does not survive", s)
			}
		}
	})
}
