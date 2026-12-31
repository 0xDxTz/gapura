package volume

import (
	"context"
	"sync"
	"time"
)

// budget enforces the disk limit while an operation writes.
//
// Volume.UsedBytes may be old and several operations may write at once, so an
// operation is only trusted with half of what seems free; then the directory
// is measured again. That converges on the limit with a handful of
// measurements however large the volume is. When little is free, the first
// write already measures.
type budget struct {
	vol  Volume
	disk DiskGuard

	mu        sync.Mutex
	left      int64 // may be written before measuring again
	fullUntil time.Time
	nextWalk  time.Time
}

const smallGrant = 64 << 20

func newBudget(v Volume) *budget {
	b := &budget{vol: v, disk: DiskGuard{Dir: v.Dir}}
	if free := v.LimitBytes - v.UsedBytes; free > smallGrant {
		b.left = grant(free)
	}
	return b
}

func grant(free int64) int64 {
	if free > smallGrant {
		return max(free/2, smallGrant)
	}
	return max(free, 0)
}

func (b *budget) take(n int64) error {
	if n < 0 {
		return errLimit
	}
	if err := b.disk.Take(n); err != nil {
		return err
	}
	if b.vol.LimitBytes <= 0 {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if n <= b.left {
		b.left -= n
		return nil
	}
	// A client that keeps writing to a full volume must not cause a walk per write.
	if time.Now().Before(b.fullUntil) {
		return errLimit
	}
	// Overwriting parts of a file in an almost full volume uses up grants but
	// no space. Slow that down instead of measuring all the time.
	time.Sleep(time.Until(b.nextWalk))
	start := time.Now()
	used, err := Usage(context.Background(), b.vol.Dir)
	if err != nil {
		return err
	}
	b.nextWalk = time.Now().Add(min(10*time.Since(start), time.Second))
	free := b.vol.LimitBytes - used
	if n > free {
		b.fullUntil = time.Now().Add(time.Second)
		return errLimit
	}
	b.left = max(grant(free), n) - n
	return nil
}

// DiskGuard keeps the node from filling the disk Dir is on: a full disk breaks
// every server, not only the one that wrote too much.
type DiskGuard struct {
	Dir string

	mu   sync.Mutex
	left int64 // may be written before asking the kernel again
}

func (g *DiskGuard) Take(n int64) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if n <= g.left {
		g.left -= n
		return nil
	}
	st, err := DiskSpace(g.Dir)
	if err != nil {
		return err
	}
	reserve := min(st.Total/20, 512<<20)
	free := st.Available - reserve
	// Some file systems have no fixed number of inodes and report 0.
	if n > free || (st.Files > 0 && st.FreeFiles < st.Files/100) {
		return errDiskFull
	}
	g.left = max(min(free, smallGrant), n) - n
	return nil
}

// Space tells how full the disk under a directory is, in bytes and entries.
type Space struct {
	Total, Free, Available int64 // Available leaves out what is reserved for root
	Files, FreeFiles       int64 // 0 when there is no fixed number
}

func DiskSpace(dir string) (Space, error) { return diskSpace(dir) }
