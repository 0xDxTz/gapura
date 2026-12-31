package relay

import (
	"net/netip"
	"sync"
	"time"
)

// Limits protect the public side, and everybody who shares it, from strangers
// and from its own users. They count for each link, except where noted.
type Limits struct {
	Ports int // public ports
	Conns int // players at a time, TCP connections and UDP flows together
	PerIP int // of these, from one address (a /64 for IPv6), over all links
	Mbit  int // megabits per second, both directions together; 0 = no limit
}

// DefaultLimits suit friends, not a hosting business.
var DefaultLimits = Limits{Ports: 20, Conns: 200, PerIP: 16, Mbit: 100}

const (
	maxAll     = 4096 // connections over all links
	newBurst   = 40   // new connections from one address at once ...
	newPerSec  = 5    // ... and then at this pace
	forgetIdle = time.Minute
)

// door counts who is in. It belongs to all links of an Exit.
type door struct {
	mu    sync.Mutex
	all   int
	hosts map[netip.Prefix]*visitor
	swept time.Time
}

type visitor struct {
	in     int
	tokens float64
	at     time.Time
}

// household is what one customer of a provider has.
func household(a netip.Addr) netip.Prefix {
	bits := 32
	if a.Is6() {
		bits = 64
	}
	p, _ := a.Prefix(bits)
	return p
}

func (d *door) enter(a netip.Addr, perIP int, now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.hosts == nil {
		d.hosts = map[netip.Prefix]*visitor{}
	}
	if now.Sub(d.swept) > forgetIdle { // strangers choose their addresses, so none stays for ever
		d.swept = now
		for k, v := range d.hosts {
			if v.in == 0 && now.Sub(v.at) > forgetIdle {
				delete(d.hosts, k)
			}
		}
	}
	h := household(a)
	v := d.hosts[h]
	if v == nil {
		if len(d.hosts) >= 16*maxAll {
			return false
		}
		v = &visitor{tokens: newBurst, at: now}
		d.hosts[h] = v
	}
	v.tokens = min(newBurst, v.tokens+now.Sub(v.at).Seconds()*newPerSec)
	v.at = now
	if v.tokens < 1 || v.in >= perIP || d.all >= maxAll {
		return false
	}
	v.tokens--
	v.in++
	d.all++
	return true
}

func (d *door) leave(a netip.Addr) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.all--
	if v := d.hosts[household(a)]; v != nil {
		v.in--
	}
}

// bucket limits bytes per second. A nil one limits nothing.
type bucket struct {
	mu    sync.Mutex
	rate  float64 // bytes per second
	burst float64
	have  float64
	at    time.Time
}

func newBucket(mbit int) *bucket {
	if mbit <= 0 {
		return nil
	}
	rate := float64(mbit) * 1e6 / 8
	burst := max(rate/10, 64<<10)
	return &bucket{rate: rate, burst: burst, have: burst, at: time.Now()}
}

// take uses n bytes and returns how long to wait for them; a debt is paid by
// whoever comes next as well.
func (b *bucket) take(n int, now time.Time) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.have = min(b.burst, b.have+now.Sub(b.at).Seconds()*b.rate)
	b.at = now
	b.have -= float64(n)
	if b.have >= 0 {
		return 0
	}
	return time.Duration(-b.have / b.rate * float64(time.Second))
}

// wait slows a TCP connection down.
func (b *bucket) wait(n int) {
	if b != nil {
		if d := b.take(n, time.Now()); d > 0 {
			time.Sleep(d)
		}
	}
}

// drop tells whether a datagram has to go. Waiting would only make it late.
func (b *bucket) drop(n int) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	b.have = min(b.burst, b.have+now.Sub(b.at).Seconds()*b.rate)
	b.at = now
	if b.have < float64(n) {
		return true
	}
	b.have -= float64(n)
	return false
}
