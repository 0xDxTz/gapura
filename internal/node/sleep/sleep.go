// Package sleep holds the place of a Minecraft: Java Edition server that was
// stopped because nobody was on. A small listener on the game's own port shows
// up in the server list, and reports when a player tries to join.
//
// It faces the open internet for as long as the server sleeps, so everything a
// visitor can make it do is bounded, and nothing but a well-formed login
// counts as somebody joining: server lists, proxies and port scanners ping all
// day long.
package sleep

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxVisitors = 64 // at a time, from everywhere
	maxPerHost  = 8  // at a time, from one address; a proxy brings many players
	patience    = 5 * time.Second
	// A server that was woken for nobody wants to be asked twice, this close
	// together. People try again when told to, scanners move on.
	doubtWindow = 90 * time.Second
)

// Config is everything a listener needs to know. It is comparable, so that the
// owner can tell whether an update matters.
type Config struct {
	Port   int
	Name   string        // of the server, in messages to players
	Status Status        // from when it last ran
	Takes  time.Duration // how long it took to start, 0 = unknown
	Doubt  string        // the address that last woke it although nobody came
}

// Visitor is the player who wants to join.
type Visitor struct {
	Name string
	Addr netip.Addr // of the proxy, when there is one
}

type Listener struct {
	conf    Config
	mayWake func(name string) bool
	onJoin  func(Visitor)
	answer  []byte // the status packet, built once
	busy    atomic.Bool
	joined  atomic.Bool
	ctx     context.Context
	cancel  context.CancelFunc
	running sync.WaitGroup

	mu       sync.Mutex
	conns    map[net.Conn]netip.Prefix
	doubt    string    // Config.Doubt, or who was turned away since
	askedOne time.Time // when the doubted address last tried
}

// Listen takes the port. When something else still has it, it keeps trying and
// calls onTrouble once. mayWake is asked about every player, by goroutines that
// Close waits for, so it must be quick; those it refuses wake nothing. onJoin is called at most once, in a goroutine that
// Close does not wait for, after the player got an answer.
func Listen(ctx context.Context, conf Config, mayWake func(name string) bool, onJoin func(Visitor), onTrouble func(error)) *Listener {
	ctx, cancel := context.WithCancel(ctx)
	l := &Listener{conf: conf, mayWake: mayWake, onJoin: onJoin, answer: statusPacket(conf), doubt: conf.Doubt,
		ctx: ctx, cancel: cancel, conns: map[net.Conn]netip.Prefix{}}
	ln, err := bind(ctx, conf.Port) // now, so that there is no gap when all is well
	l.running.Go(func() {
		for wait := time.Second; err != nil; wait = min(2*wait, 30*time.Second) {
			if wait == 8*time.Second {
				go onTrouble(err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			ln, err = bind(ctx, conf.Port)
		}
		defer context.AfterFunc(ctx, func() { release(ln) })()
		l.accept(ctx, ln)
	})
	return l
}

func bind(ctx context.Context, port int) (net.Listener, error) {
	var lc net.ListenConfig
	lc.SetMultipathTCP(false) // the game does not use it either, and this is smaller
	return lc.Listen(ctx, "tcp", ":"+strconv.Itoa(port))
}

func (l *Listener) Config() Config { return l.conf }

// SetBusy makes the listener turn players away without waking anything.
func (l *Listener) SetBusy(busy bool) { l.busy.Store(busy) }

// Close gives the port back. When it returns, every socket is gone, including
// what the kernel would otherwise keep in TIME_WAIT, so the game can bind.
func (l *Listener) Close() {
	l.cancel()
	l.mu.Lock()
	for c := range l.conns {
		hangUp(c)
	}
	l.mu.Unlock()
	l.running.Wait()
}

func hangUp(c net.Conn) {
	if t, ok := c.(*net.TCPConn); ok {
		t.SetLinger(0)
	}
	c.Close()
}

func (l *Listener) accept(ctx context.Context, ln net.Listener) {
	defer release(ln)
	for {
		c, err := ln.Accept()
		if ctx.Err() != nil {
			if err == nil {
				hangUp(c)
			}
			return
		}
		if err != nil { // too many open files, or a connection that died in the queue
			time.Sleep(100 * time.Millisecond)
			continue
		}
		l.Take(c, c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap())
	}
}

// Take treats a connection as if it had come to the port, from that address. It
// owns c from now on.
func (l *Listener) Take(c net.Conn, addr netip.Addr) {
	if !l.admit(c, addr) {
		hangUp(c)
		return
	}
	go func() {
		defer l.running.Done()
		c.SetDeadline(time.Now().Add(patience))
		visitor := l.serve(c, addr)
		l.mu.Lock()
		delete(l.conns, c)
		l.mu.Unlock()
		hangUp(c)
		if visitor != nil && l.joined.CompareAndSwap(false, true) {
			go l.onJoin(*visitor)
		}
	}()
}

// admit counts a visitor in l.running too, under the lock: after Close has held
// it, nobody comes in any more.
func (l *Listener) admit(c net.Conn, addr netip.Addr) bool {
	bits := 32
	if addr.Is6() {
		bits = 64 // what one customer has
	}
	host, err := addr.WithZone("").Prefix(bits)
	if err != nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	same := 0
	for _, h := range l.conns {
		if h == host {
			same++
		}
	}
	if l.ctx.Err() != nil || len(l.conns) >= maxVisitors || same >= maxPerHost {
		return false
	}
	l.conns[c] = host
	l.running.Add(1)
	return true
}

// refused remembers who tried a name that is not welcome. An address that
// goes through names until one fits then still has to ask twice with it.
func (l *Listener) refused(addr netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.doubt, l.askedOne = addr.String(), time.Time{}
}

// doubted reports whether this visitor has to ask once more.
func (l *Listener) doubted(addr netip.Addr) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.doubt == "" || l.doubt != addr.String() {
		return false
	}
	last := l.askedOne
	l.askedOne = time.Now()
	return time.Since(last) > doubtWindow
}
