package webhooks

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/0xDxTz/game-panel/internal/netguard"
)

var errPrivate = errors.New("Blocked: the address is private. Start the panel with --webhook-allow-private to allow it.") //nolint:staticcheck // shown as a sentence

// newClient returns a client that checks the address of every connection after
// DNS resolution, right before connecting. Checking the URL or a separate
// lookup instead could be tricked by a name that resolves differently later.
func newClient(allowPrivate bool) *http.Client {
	d := net.Dialer{Timeout: attemptTimeout}
	if !allowPrivate {
		d.Control = func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			if isPrivate(ap.Addr()) {
				return errPrivate
			}
			return nil
		}
	}
	return &http.Client{
		// No Proxy: through one, the check above would see the proxy's address.
		Transport: &http.Transport{
			DialContext:           d.DialContext,
			ForceAttemptHTTP2:     true,
			TLSHandshakeTimeout:   attemptTimeout,
			ResponseHeaderTimeout: attemptTimeout,
			MaxIdleConns:          20,
			IdleConnTimeout:       30 * time.Second,
		},
		// A followed redirect turns the POST into a GET, which delivers nothing.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func isPrivate(ip netip.Addr) bool { return netguard.IsPrivate(ip) }
