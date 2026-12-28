package httpx

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestResolve(t *testing.T) {
	proxies := Proxies{netip.MustParsePrefix("10.0.0.0/8")}
	for _, tc := range []struct {
		name, remote string
		unix         bool
		forwarded    []string
		proto        string
		ip           string
		https        bool
	}{
		{"direct", "203.0.113.1:1", false, nil, "", "203.0.113.1", false},
		{"a stranger pretends", "203.0.113.1:1", false, []string{"1.2.3.4"}, "https", "203.0.113.1", false},
		{"a game on this machine pretends", "127.0.0.1:1", false, []string{"1.2.3.4"}, "https", "127.0.0.1", false},
		{"proxy", "10.0.0.1:1", false, []string{"203.0.113.1"}, "https", "203.0.113.1", true},
		{"a visitor of the proxy pretends", "10.0.0.1:1", false, []string{"1.2.3.4, 203.0.113.1"}, "", "203.0.113.1", false},
		{"two proxies, two headers", "10.0.0.1:1", false, []string{"1.2.3.4, 203.0.113.1", "10.0.0.2"}, "", "203.0.113.1", false},
		{"proxy says nothing", "10.0.0.1:1", false, nil, "", "10.0.0.1", false},
		{"unix socket", "@", true, []string{"1.2.3.4, 203.0.113.1"}, "https", "203.0.113.1", true},
		{"unix socket, silent proxy", "@", true, nil, "", "", false},
		{"IPv4 in IPv6", "[::ffff:203.0.113.1]:1", false, nil, "", "203.0.113.1", false},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.remote
		if tc.unix {
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.UnixAddr{Name: "/x", Net: "unix"}))
		}
		for _, v := range tc.forwarded {
			r.Header.Add("X-Forwarded-For", v)
		}
		if tc.proto != "" {
			r.Header.Set("X-Forwarded-Proto", tc.proto)
		}
		proxies.Resolve(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			if ip, https := ClientIP(r), IsHTTPS(r); ip != tc.ip || https != tc.https {
				t.Errorf("%s: %q %v", tc.name, ip, https)
			}
		})).ServeHTTP(httptest.NewRecorder(), r)
	}
}
