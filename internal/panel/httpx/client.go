package httpx

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
)

// Proxies are the networks whose X-Forwarded-* headers are believed.
type Proxies []netip.Prefix

type client struct {
	ip    netip.Addr
	https bool
}

type clientKey struct{}

// Resolve works out who is really calling and stores it in the context. Only
// p and whoever connects over a unix socket may speak for others. Loopback is
// nothing special: games share the machine's network and reach it too.
func (p Proxies) Resolve(next http.Handler) http.Handler {
	var hint sync.Once
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := client{https: r.TLS != nil}
		if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
			c.ip = ap.Addr().Unmap().WithZone("")
		}
		_, trusted := r.Context().Value(http.LocalAddrContextKey).(*net.UnixAddr)
		trusted = trusted || p.trusts(c.ip)
		if forwarded := r.Header.Values("X-Forwarded-For"); trusted {
			// Each proxy appends the address it saw; walk back to the first
			// one that is not ours, because everything before it can be forged.
			hops := strings.Split(strings.Join(forwarded, ","), ",")
			for i := len(hops) - 1; i >= 0 && trusted; i-- {
				ip, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
				if err != nil {
					break
				}
				c.ip = ip.Unmap().WithZone("")
				trusted = p.trusts(c.ip)
			}
			if proto := r.Header.Values("X-Forwarded-Proto"); len(proto) > 0 {
				c.https = strings.EqualFold(strings.TrimSpace(proto[len(proto)-1]), "https")
			}
		} else if len(forwarded) > 0 && (c.ip.IsLoopback() || c.ip.IsPrivate()) {
			hint.Do(func() {
				slog.Warn("X-Forwarded-For was ignored, so everyone behind this address counts as one visitor. "+
					"If it is your reverse proxy, let it use --listen unix:/path or set --trusted-proxy", "address", c.ip)
			})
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

// ClientIP is the caller's address, or "" when a proxy did not tell.
func ClientIP(r *http.Request) string {
	c, _ := r.Context().Value(clientKey{}).(client)
	if !c.ip.IsValid() {
		return ""
	}
	return c.ip.String()
}

// IsHTTPS reports whether the browser talks https, directly or to the proxy.
func IsHTTPS(r *http.Request) bool {
	c, _ := r.Context().Value(clientKey{}).(client)
	return c.https
}
