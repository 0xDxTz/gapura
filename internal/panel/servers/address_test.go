package servers

import (
	"errors"
	"strings"
	"testing"
)

func TestCleanPublicAddress(t *testing.T) {
	for in, want := range map[string]string{
		"":                                   "",
		"  \t ":                              "",
		" Play.Example.COM ":                 "play.example.com",
		"play.example.com:25565":             "play.example.com:25565",
		"my-server.gl.at.ply.gg:1":           "my-server.gl.at.ply.gg:1",
		"xn--mnchen-3ya.example:65535":       "xn--mnchen-3ya.example:65535",
		"1.example":                          "1.example",
		"203.0.113.5":                        "203.0.113.5",
		"203.0.113.5:30001":                  "203.0.113.5:30001",
		"100.101.102.103:25565":              "100.101.102.103:25565", // a VPN with friends
		"[2001:DB8:0::1]":                    "[2001:db8::1]",
		"[2001:db8::1]:25565":                "[2001:db8::1]:25565",
		strings.Repeat("a", 63) + ".example": strings.Repeat("a", 63) + ".example",
	} {
		if got, err := cleanPublicAddress(in); got != want || err != nil {
			t.Errorf("%q: got %q, %v", in, got, err)
		} else if again, err := cleanPublicAddress(got); again != got || err != nil {
			t.Errorf("%q does not stay the same: %q, %v", got, again, err)
		}
	}
	for in, want := range map[string]error{
		"https://play.example.com":        errAddress,
		"play.example.com/survival":       errAddress,
		"play.example.com:25565/x":        errAddress,
		"user@play.example.com":           errAddress,
		"play.example.com 25565":          errAddress,
		"play.example.com\nvisit evil.co": errAddress,
		"play.exa\x00mple.com":            errAddress,
		"play.exa\u202emple.com":          errAddress,
		"play\u3002example.com":           errAddress,
		"münchen.example":                 errAddress,
		"survival":                        errAddress,
		"play..example.com":               errAddress,
		"play.example.com.":               errAddress,
		"-a.example.com":                  errAddress,
		"a-.example.com":                  errAddress,
		"a_b.example.com":                 errAddress,
		"192.168.1.256":                   errAddress,
		"192.168.1":                       errAddress,
		"224.0.0.1":                       errAddress,
		"2001:db8::1":                     errAddress,
		"2001:db8::1:25565":               errAddress,
		"[2001:db8::1":                    errAddress,
		"[2001:db8::1]25565":              errAddress,
		"[fe80::1%eth0]":                  errAddress,
		"[::ffff:203.0.113.5]":            errAddress,
		"[203.0.113.5]":                   errAddress,
		"[play.example.com]":              errAddress,
		"[]":                              errAddress,
		":25565":                          errAddress,
		"localhost:25565":                 errLoopback,
		"a.localhost":                     errLoopback,
		"127.0.0.1:25565":                 errLoopback,
		"0.0.0.0":                         errLoopback,
		"[::1]:25565":                     errLoopback,
		"play.example.com:":               errPort,
		"play.example.com:0":              errPort,
		"play.example.com:65536":          errPort,
		"play.example.com:+25565":         errAddress,
		"play.example.com:025565":         errPort,
		"play.example.com:25565\n":        nil, // only the ends are trimmed
		"play.example.com:25 565":         errAddress,
		"play.example.com:99999999999999": errPort,
		strings.Repeat("a", 64) + ".com":  errAddress,
		strings.Repeat("a.", 127) + "com": errAddress,
		strings.Repeat("a", 1<<20):        errAddress,
	} {
		if got, err := cleanPublicAddress(in); !errors.Is(err, want) || err != nil && got != "" {
			t.Errorf("%.60q: got %q, %v, want %v", in, got, err, want)
		}
	}
}
