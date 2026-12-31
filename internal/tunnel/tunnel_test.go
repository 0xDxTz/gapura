package tunnel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"
)

func TestMain(m *testing.M) {
	pingInterval, deadAfter = 200*time.Millisecond, 2*time.Second
	os.Exit(m.Run())
}

const size = 200 << 20

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// nodeHandler is a stand-in for the real node API.
func nodeHandler(gone chan<- struct{}) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "hi") })
	mux.HandleFunc("PUT /sink", func(w http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, r.Body)
		fmt.Fprint(w, n, err)
	})
	mux.HandleFunc("GET /source", func(w http.ResponseWriter, r *http.Request) {
		io.Copy(w, io.LimitReader(zeros{}, size))
	})
	mux.HandleFunc("GET /endless", func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		gone <- struct{}{}
	})
	mux.HandleFunc("GET /echo", func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for {
			typ, b, err := c.Read(r.Context())
			if err != nil {
				return
			}
			c.Write(r.Context(), typ, b)
		}
	})
	return mux
}

// connect starts a node against a real HTTP server and returns the panel's end
// of each connection it makes.
func connect(t *testing.T, h http.Handler, front func(string) string) <-chan *Conn {
	t.Helper()
	conns := make(chan *Conn, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != Path || r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		c, err := Accept(w, r)
		if err != nil {
			t.Error(err)
			return
		}
		conns <- c
	}))
	addr := srv.Listener.Addr().String()
	if front != nil {
		addr = front(addr)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error)
	go func() {
		stopped <- Run(ctx, Options{Panel: "http://" + addr, Token: "secret", Handler: h, Log: slog.New(slog.DiscardHandler)})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-stopped; err != nil {
			t.Error(err)
		}
		srv.Close()
	})
	return conns
}

func next(t *testing.T, conns <-chan *Conn) *Conn {
	t.Helper()
	select {
	case c := <-conns:
		return c
	case <-time.After(10 * time.Second):
		t.Fatal("node did not connect")
		return nil
	}
}

func get(c *Conn, path string) (string, error) {
	res, err := (&http.Client{Transport: c.Transport(), Timeout: 5 * time.Second}).Get("http://node" + path)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return string(b), err
}

func testConn(t *testing.T, c *Conn, gone <-chan struct{}) {
	client := &http.Client{Transport: c.Transport()}

	t.Run("large bodies stay out of memory", func(t *testing.T) {
		var before runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		var peak atomic.Uint64
		stop := make(chan struct{})
		go func() {
			var m runtime.MemStats
			for {
				select {
				case <-stop:
					return
				case <-time.After(10 * time.Millisecond):
					runtime.ReadMemStats(&m)
					peak.Store(max(peak.Load(), m.HeapInuse))
				}
			}
		}()
		req, _ := http.NewRequest("PUT", "http://node/sink", io.LimitReader(zeros{}, size))
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if want := fmt.Sprint(size, " <nil>"); string(b) != want {
			t.Fatalf("node received %q, want %q", b, want)
		}
		if res, err = client.Get("http://node/source"); err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if n != size || err != nil {
			t.Fatalf("received %d, %v", n, err)
		}
		close(stop)
		grown := int64(peak.Load()) - int64(before.HeapInuse)
		t.Logf("heap grew by at most %d KiB", grown>>10)
		if grown > 32<<20 {
			t.Fatalf("heap grew by %d MiB while streaming", grown>>20)
		}
	})

	t.Run("a stalled reader does not block others", func(t *testing.T) {
		res, err := client.Get("http://node/source")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		time.Sleep(100 * time.Millisecond) // let its window fill
		for range 20 {
			if s, err := get(c, "/hello"); s != "hi" || err != nil {
				t.Fatal(s, err)
			}
		}
	})

	t.Run("websocket", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ws, _, err := websocket.Dial(ctx, "ws://node/echo", &websocket.DialOptions{HTTPClient: client})
		if err != nil {
			t.Fatal(err)
		}
		defer ws.CloseNow()
		msg := bytes.Repeat([]byte("x"), 30000)
		for range 50 {
			if err := ws.Write(ctx, websocket.MessageBinary, msg); err != nil {
				t.Fatal(err)
			}
			if _, b, err := ws.Read(ctx); err != nil || !bytes.Equal(b, msg) {
				t.Fatal(len(b), err)
			}
		}
	})

	t.Run("cancel reaches the node", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://node/endless", nil)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		cancel()
		select {
		case <-gone:
		case <-time.After(5 * time.Second):
			t.Fatal("the handler on the node kept running")
		}
	})
}

func TestRemote(t *testing.T) {
	gone := make(chan struct{}, 1)
	testConn(t, next(t, connect(t, nodeHandler(gone), nil)), gone)
}

func TestLocal(t *testing.T) {
	gone := make(chan struct{}, 1)
	c := Local(nodeHandler(gone))
	testConn(t, c, gone)
	c.Close()
	if _, err := get(c, "/hello"); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

func TestReconnects(t *testing.T) {
	conns := connect(t, nodeHandler(nil), nil)
	for range 2 {
		c := next(t, conns)
		if s, err := get(c, "/hello"); s != "hi" {
			t.Fatal(err)
		}
		c.Close()
	}
	next(t, conns)
}

// A cable that is pulled sends no FIN: both ends must notice by silence.
func TestDeadPeer(t *testing.T) {
	var frozen atomic.Bool
	conns := connect(t, nodeHandler(nil), func(addr string) string {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		pipe := func(dst, src net.Conn) {
			buf := make([]byte, 4096)
			for {
				n, err := src.Read(buf)
				if err != nil {
					return
				}
				if !frozen.Load() {
					dst.Write(buf[:n])
				}
			}
		}
		go func() {
			for {
				in, err := l.Accept()
				if err != nil {
					return
				}
				out, err := net.Dial("tcp", addr)
				if err != nil {
					return
				}
				go pipe(in, out)
				go pipe(out, in)
			}
		}()
		return l.Addr().String()
	})
	c := next(t, conns)
	time.Sleep(deadAfter + pingInterval) // an idle but healthy tunnel stays up
	select {
	case <-c.Done():
		t.Fatal("idle tunnel was closed")
	default:
	}
	frozen.Store(true)
	select {
	case <-c.Done():
	case <-time.After(3 * deadAfter):
		t.Fatal("dead peer not detected")
	}
	time.Sleep(deadAfter) // the node side gives up too
	frozen.Store(false)
	next(t, conns)
}

func TestRefusesPlainHTTPToPublicAddress(t *testing.T) {
	o := Options{Panel: "http://203.0.113.7:8420", Token: "secret", Log: slog.New(slog.DiscardHandler)}
	u, client, err := o.client()
	if err != nil {
		t.Fatal(err)
	}
	if err := o.serveOnce(context.Background(), u, client); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("got %v", err)
	}
	for _, bad := range []string{"panel.example.com", "ftp://x", ""} {
		if err := Run(context.Background(), Options{Panel: bad, Token: "x"}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// Without a name or an authority, the key itself has to be the right one.
func TestPinnedKey(t *testing.T) {
	conns := make(chan *Conn, 1)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/elsewhere" {
			t.Errorf("asked for %s", r.URL.Path)
		}
		if c, err := AcceptMany(w, r); err == nil {
			conns <- c
		}
	}))
	defer srv.Close()
	pin := KeyPin(srv.Certificate())
	o := Options{Panel: srv.URL, Path: "/elsewhere", Many: true, Token: "secret", Handler: nodeHandler(nil), Log: slog.New(slog.DiscardHandler)}
	for name, wrong := range map[string][]byte{"another key": bytes.Repeat([]byte{1}, 32), "an empty one": {}} {
		o.Pin = wrong
		u, client, err := o.client()
		if err != nil {
			t.Fatal(err)
		}
		if err := o.serveOnce(t.Context(), u, client); !errors.Is(err, ErrWrongKey) {
			t.Errorf("%s: %v", name, err)
		}
	}
	o.Pin = pin
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	go func() { done <- Run(ctx, o) }()
	c := next(t, conns)
	if s, err := get(c, "/hello"); s != "hi" {
		t.Error(s, err)
	}
	cancel()
	<-done
	o.Panel = "http://127.0.0.1:1"
	if err := Run(t.Context(), o); err == nil {
		t.Error("a pin without encryption was accepted")
	}
}

// raw is a hostile end of a connection: it does what it likes with its streams.
func raw(t *testing.T, public bool) (hostile *yamux.Session) {
	t.Helper()
	sessions := make(chan *yamux.Session, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !public {
			AcceptMany(w, r)
			return
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		if s, err := newSession(ws, yamux.Client, narrowWindow); err == nil {
			sessions <- s
		}
	}))
	t.Cleanup(srv.Close)
	if public {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			Run(ctx, Options{Panel: srv.URL, Many: true, Token: "x", Handler: http.NotFoundHandler(), Log: slog.New(slog.DiscardHandler)})
		}()
		t.Cleanup(func() { cancel(); <-done })
		return <-sessions
	}
	ws, _, err := websocket.Dial(t.Context(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := newSession(ws, yamux.Server, narrowWindow)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// Every stream may fill a window at the other end, so their number has a limit.
func TestTooManyStreams(t *testing.T) {
	s := raw(t, true)
	var err error
	opened := 0
	for ; opened < 2*maxStreams && err == nil; opened++ {
		var c net.Conn
		if c, err = s.Open(); err == nil {
			_, err = c.Write([]byte("G")) // and nothing more
		}
	}
	if err == nil {
		t.Errorf("%d streams that say nothing are fine", opened)
	}
}

// Only the public side opens streams. What the other one opens would wait, with
// a full window each, for somebody to accept it.
func TestStreamsFromTheWrongSide(t *testing.T) {
	s := raw(t, false)
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if c, err := s.Open(); errors.Is(err, yamux.ErrRemoteGoAway) {
			return
		} else if err == nil {
			c.Close()
		}
	}
	t.Error("the public side takes streams that nobody will read")
}
