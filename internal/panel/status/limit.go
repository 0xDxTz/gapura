package status

import (
	"net/netip"
	"sync"
	"time"
)

const (
	window     = time.Minute
	perWindow  = 120 // a page asks 6 times a minute; whole schools share an address
	maxClients = 50_000
)

// limiter counts requests per client in fixed windows.
type limiter struct {
	mu     sync.Mutex
	since  time.Time
	counts map[string]int
}

func (l *limiter) allow(ip string, now time.Time) bool {
	if a, err := netip.ParseAddr(ip); err == nil && a.Unmap().Is6() {
		network, _ := a.Prefix(64) // cannot fail; one customer owns all of it
		ip = network.String()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if age := now.Sub(l.since); l.counts == nil || age >= window || age < 0 {
		l.since, l.counts = now, map[string]int{}
	}
	if _, known := l.counts[ip]; !known && len(l.counts) >= maxClients {
		return true // answers are cached and cheap; do not lock newcomers out
	}
	l.counts[ip]++
	return l.counts[ip] <= perWindow
}
