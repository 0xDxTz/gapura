// Package tunnel carries HTTP from the panel to a node over one connection
// that the node opened, so nodes need no open port: yamux streams over a
// WebSocket. The local node uses the same Conn over in-memory pipes.
package tunnel

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"
)

// Variables only so that TestMain can shorten them.
var (
	pingInterval = 10 * time.Second
	// A peer that sent nothing for this long, not even a pong, is dead. On a bad
	// home line, silences of 25 seconds were seen on connections that recovered.
	deadAfter = 60 * time.Second
)

// ErrClosed is returned by Dial once the tunnel is gone.
var ErrClosed = errors.New("tunnel closed")

// Conn is the panel's end of a connection to one node.
type Conn struct {
	dial      func(context.Context) (net.Conn, error)
	transport *http.Transport
	done      chan struct{}
	close     func()
	once      sync.Once
}

func newConn(dial func(context.Context) (net.Conn, error), closeFn func()) *Conn {
	c := &Conn{dial: dial, done: make(chan struct{}), close: closeFn}
	c.transport = &http.Transport{
		DialContext:         func(ctx context.Context, _, _ string) (net.Conn, error) { return c.Dial(ctx) },
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     time.Minute,
		DisableCompression:  true, // bodies are relayed as they are
	}
	return c
}

// Dial opens one stream to the node's HTTP server.
func (c *Conn) Dial(ctx context.Context) (net.Conn, error) {
	select {
	case <-c.done:
		return nil, ErrClosed
	default:
		return c.dial(ctx)
	}
}

// Transport sends requests to the node; the host in the URL is ignored.
// Upgraded connections and endless bodies work as over TCP.
func (c *Conn) Transport() http.RoundTripper { return c.transport }

// Done is closed when the tunnel is gone.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Close drops the tunnel and every stream in it.
func (c *Conn) Close() {
	c.once.Do(func() {
		close(c.done)
		c.close()
		c.transport.CloseIdleConnections()
	})
}

// Windows decide how much one stream may have on its way: speed on a long line
// against memory when many streams stand still.
const (
	wideWindow   = 1 << 20   // 5 MB/s per stream at 200 ms round trip
	narrowWindow = 256 << 10 // the smallest that yamux knows
)

// maxStreams is for connections with a stream for every player, whose ends do not
// trust each other: whoever opens a stream can fill a window with it, also for a
// while after it was closed.
const maxStreams = 1280

var errTooMany = errors.New("too many streams in one connection")

// counted is the end of such a connection that accepts. One stream too many
// ends all of it, because a stream that is refused still has its window.
type counted struct{ *yamux.Session }

func (s counted) Accept() (net.Conn, error) {
	c, err := s.Session.Accept()
	if err == nil && s.NumStreams() > maxStreams {
		s.Close()
		return nil, errTooMany
	}
	return c, err
}

// Accept upgrades an already authenticated request from a node.
func Accept(w http.ResponseWriter, r *http.Request) (*Conn, error) { return accept(w, r, false) }

// AcceptMany is Accept for a connection with a stream for every player.
func AcceptMany(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	return accept(w, r, true)
}

func windowFor(many bool) uint32 {
	if many {
		return narrowWindow
	}
	return wideWindow
}

func accept(w http.ResponseWriter, r *http.Request, many bool) (*Conn, error) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true}) // not a browser
	if err != nil {
		return nil, err
	}
	s, err := newSession(ws, yamux.Client, windowFor(many))
	if err != nil {
		return nil, err
	}
	if err := s.GoAway(); err != nil { // refuses streams from the node: nobody would read them
		s.Close()
		return nil, err
	}
	c := newConn(func(context.Context) (net.Conn, error) {
		if many && s.NumStreams() >= maxStreams {
			return nil, errTooMany
		}
		return s.Open()
	}, func() { s.Close() })
	go func() {
		<-s.CloseChan()
		c.Close()
	}()
	return c, nil
}

// Local connects to a node in the same process.
func Local(h http.Handler) *Conn {
	l := &pipeListener{conns: make(chan net.Conn), done: make(chan struct{})}
	srv := newServer(h)
	go srv.Serve(l) //nolint:errcheck // ends with the listener
	return newConn(l.dial, func() { srv.Close() })
}

func newServer(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: time.Minute, IdleTimeout: 2 * time.Minute}
}

// session watches for a dead peer itself: any received byte counts as a sign of
// life. yamux only counts pongs, which on a slow uplink queue behind a big
// transfer and would end healthy connections.
func newSession(ws *websocket.Conn, open func(io.ReadWriteCloser, *yamux.Config) (*yamux.Session, error), window uint32) (*yamux.Session, error) {
	conn := &watchedConn{Conn: websocket.NetConn(context.Background(), ws, websocket.MessageBinary), ws: ws}
	conn.touch()
	cfg := yamux.DefaultConfig()
	cfg.EnableKeepAlive = false
	cfg.ConnectionWriteTimeout = deadAfter
	cfg.StreamCloseTimeout = deadAfter
	cfg.MaxStreamWindowSize = window
	cfg.LogOutput = io.Discard // errors reach us through the streams
	s, err := open(conn, cfg)
	if err != nil {
		ws.CloseNow() //nolint:errcheck // already failing
		return nil, err
	}
	go func() {
		t := time.NewTicker(pingInterval)
		defer t.Stop()
		for {
			select {
			case <-s.CloseChan():
				return
			case <-t.C:
				if conn.silence() > deadAfter {
					s.Close()
					return
				}
				go s.Ping() //nolint:errcheck // the reply is what counts
			}
		}
	}()
	return s, nil
}

type watchedConn struct {
	net.Conn
	ws       *websocket.Conn
	lastRead atomic.Int64
	header   []byte // of a frame whose body comes with the next Write
}

func (c *watchedConn) touch()                 { c.lastRead.Store(time.Now().UnixNano()) }
func (c *watchedConn) silence() time.Duration { return time.Since(time.Unix(0, c.lastRead.Load())) }

func (c *watchedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.touch()
	}
	return n, err
}

// Write sends a frame as one message. yamux writes its header and its body one
// after the other, from a single goroutine; as messages of their own the small
// packets of games would take twice the packets on the line.
func (c *watchedConn) Write(p []byte) (int, error) {
	const headerSize, typeData = 12, 0
	if c.header == nil && len(p) == headerSize && p[1] == typeData && binary.BigEndian.Uint32(p[8:]) > 0 {
		c.header = append(make([]byte, 0, headerSize), p...)
		return len(p), nil
	}
	if c.header == nil {
		return c.Conn.Write(p)
	}
	frame := append(c.header, p...)
	c.header = nil
	if _, err := c.Conn.Write(frame); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Close skips the closing handshake: a dead peer would make it wait.
func (c *watchedConn) Close() error { return c.ws.CloseNow() }

type pipeListener struct {
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
}

func (l *pipeListener) dial(ctx context.Context) (net.Conn, error) {
	ours, theirs := net.Pipe()
	select {
	case l.conns <- theirs:
		return ours, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-l.done:
		return nil, ErrClosed
	}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return &net.UnixAddr{Name: "local", Net: "pipe"} }
