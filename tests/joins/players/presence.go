// Package players has clients for games: small programs that come in the way a
// player does, and say how far they got.
package players

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// presence is what a client knows while it is in a game. The goroutine that
// reads from the server updates it, tests wait for it.
type presence struct {
	mu     sync.Mutex
	heard  []string
	ended  error
	change chan struct{}
}

// update changes something and wakes who waits for it.
func (p *presence) update(f func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f()
	if p.change != nil {
		close(p.change)
	}
	p.change = make(chan struct{})
}

func (p *presence) until(ctx context.Context, what string, ok func() bool) error {
	for {
		p.mu.Lock()
		if p.change == nil {
			p.change = make(chan struct{})
		}
		done, ended, change := ok(), p.ended, p.change
		p.mu.Unlock()
		if done {
			return nil
		}
		if ended != nil {
			return fmt.Errorf("%s: %w", what, ended)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s: %w", what, ctx.Err())
		case <-change:
		}
	}
}

// Hear waits until the server passed on a message with that text.
func (p *presence) Hear(ctx context.Context, message string) error {
	return p.until(ctx, fmt.Sprintf("hearing %q", message), func() bool {
		return strings.Contains(strings.Join(p.heard, "\n"), message)
	})
}

// Err is nil as long as the player is in the game.
func (p *presence) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ended
}
