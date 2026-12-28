package httpx

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
)

// Proxies are the networks whose X-Forwarded-* headers are believed.
type Proxies []netip.Prefix

type client struct {
	ip    netip.Addr
	https bool
}

type clientKey struct{}

// Resolve works out who is really calling and stores it in the context.
func (p Proxies) Resolve(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := client{https: r.TLS != nil}
		if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
			c.ip = ap.Addr().Unmap().WithZone("")
		}
		if p.trusts(c.ip) {
			// Each proxy appends the address it saw; walk back to the first
			// one that is not ours, because everything before it can be forged.
			hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
			for i := len(hops) - 1; i >= 0 && p.trusts(c.ip); i-- {
				ip, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
				if err != nil {
					break
				}
				c.ip = ip.Unmap().WithZone("")
			}
			if proto := r.Header.Values("X-Forwarded-Proto"); len(proto) > 0 {
				c.https = strings.EqualFold(strings.TrimSpace(proto[len(proto)-1]), "https")
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientKey{}, c)))
	})
}

func (p Proxies) trusts(ip netip.Addr) bool {
	for _, n := range p {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// ClientIP is the caller's address; it is the zero Addr outside Resolve.
func ClientIP(r *http.Request) netip.Addr {
	c, _ := r.Context().Value(clientKey{}).(client)
	return c.ip
}

// IsHTTPS reports whether the browser talks https, directly or to the proxy.
func IsHTTPS(r *http.Request) bool {
	c, _ := r.Context().Value(clientKey{}).(client)
	return c.https
}
