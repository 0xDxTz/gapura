package auth

import (
	"net/netip"
	"sync"
	"time"
)

// limiter is a set of token buckets. A failed attempt costs a token; a
// successful one gets it back.
type limiter struct {
	burst  float64
	refill time.Duration // per token

	mu      sync.Mutex
	buckets map[string]bucket
}

type bucket struct {
	tokens float64
	at     time.Time
}

const maxBuckets = 20_000

func newLimiter(burst int, refill time.Duration) *limiter {
	return &limiter{burst: float64(burst), refill: refill, buckets: map[string]bucket{}}
}

func (l *limiter) level(b bucket, now time.Time) float64 {
	return min(l.burst, b.tokens+float64(now.Sub(b.at))/float64(l.refill))
}

func (l *limiter) take(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= maxBuckets {
			l.shrink(now)
		}
		b = bucket{l.burst, now}
	}
	tokens := l.level(b, now)
	if tokens < 1 {
		return false
	}
	l.buckets[key] = bucket{tokens - 1, now}
	return true
}

func (l *limiter) giveBack(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if b, ok := l.buckets[key]; ok {
		b.tokens = min(l.burst, b.tokens+1)
		l.buckets[key] = b
	}
}

// shrink drops full buckets, then arbitrary ones if that was not enough.
func (l *limiter) shrink(now time.Time) {
	for k, b := range l.buckets {
		if l.level(b, now) >= l.burst {
			delete(l.buckets, k)
		}
	}
	for k := range l.buckets {
		if len(l.buckets) < maxBuckets*3/4 {
			break
		}
		delete(l.buckets, k)
	}
}

// network is what the per-address limit counts: one IPv6 customer owns a whole /64.
func network(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Unmap().Is4() {
		return ip
	}
	p, _ := a.Prefix(64) // cannot fail for IPv6
	return p.String()
}
