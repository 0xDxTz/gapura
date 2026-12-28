package core

import "time"

// Pace allows a burst of something and then one per interval. The zero value
// is ready; it is not safe for concurrent use.
type Pace struct {
	used float64
	at   time.Time
}

func (p *Pace) Allow(burst int, every time.Duration) bool {
	now := time.Now()
	if !p.at.IsZero() {
		p.used = max(0, p.used-float64(now.Sub(p.at))/float64(every))
	}
	p.at = now
	if p.used+1 > float64(burst) {
		return false
	}
	p.used++
	return true
}
