package relay

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	dialGame   = 5 * time.Second
	maxStreams = 1024 // players at a time through one link, whatever the public side allows
	noteAfter  = 5 * time.Second
)

// ErrNotOffered is returned by HomeOptions.Dial.
var ErrNotOffered = errors.New("nothing like that is offered")

type HomeOptions struct {
	Log *slog.Logger
	// Dial connects to the game behind an offer, for a player who comes from
	// that address. It decides alone where that is.
	Dial func(ctx context.Context, offer, protocol string, from netip.AddrPort) (net.Conn, error)
	// Changed is called without locks when the status is another one.
	Changed func()
	// Arrived is called when a player gets through.
	Arrived func(offer string, from netip.Addr)
}

// Home is the side with the game.
type Home struct {
	o HomeOptions

	mu      sync.Mutex
	offers  map[string][]Offer // by server
	changed chan struct{}      // closed at every change
	status  Status
	open    int
}

func NewHome(o HomeOptions) *Home {
	return &Home{o: o, offers: map[string][]Offer{}, changed: make(chan struct{})}
}

// Offer replaces what is offered for one server; none withdraws it, which also
// ends its connections on the other side.
func (h *Home) Offer(server string, list []Offer) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if slices.Equal(h.offers[server], list) {
		return
	}
	if len(list) == 0 {
		delete(h.offers, server)
	} else {
		h.offers[server] = slices.Clone(list)
	}
	close(h.changed)
	h.changed = make(chan struct{})
}

func (h *Home) list() (all []Offer, changed <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	all = []Offer{}
	for _, id := range slices.Sorted(maps.Keys(h.offers)) {
		all = append(all, h.offers[id]...)
	}
	return all, h.changed
}

// Wanted tells whether anything is offered, and when to ask again.
func (h *Home) Wanted() (bool, <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.offers) > 0, h.changed
}

// Status is the last word of the other side. Lost forgets it.
func (h *Home) Status() Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	return Status{Host: h.status.Host, Ports: maps.Clone(h.status.Ports)}
}

func (h *Home) Lost() { h.setStatus(Status{}) }

func (h *Home) setStatus(s Status) {
	h.mu.Lock()
	same := h.status.Host == s.Host && maps.Equal(h.status.Ports, s.Ports)
	h.status = s
	h.mu.Unlock()
	if !same && h.o.Changed != nil {
		h.o.Changed()
	}
}

// Handler is all that the public side can ask for. It is never the API of the
// node.
func (h *Home) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+offersPath, h.streamOffers)
	mux.HandleFunc("PUT "+statusPath, h.takeStatus)
	mux.HandleFunc("GET "+openPath, h.openGame)
	return mux
}

func (h *Home) streamOffers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	rc, enc := http.NewResponseController(w), json.NewEncoder(w)
	for {
		list, changed := h.list()
		if enc.Encode(offers{list}) != nil || rc.Flush() != nil {
			return
		}
		select {
		case <-changed:
		case <-r.Context().Done():
			return
		}
	}
}

func (h *Home) takeStatus(w http.ResponseWriter, r *http.Request) {
	var s Status
	if json.NewDecoder(io.LimitReader(r.Body, maxList)).Decode(&s) != nil || len(s.Ports) > maxOffers || len(s.Host) > 253 {
		http.Error(w, "bad status", http.StatusBadRequest)
		return
	}
	offered, _ := h.list()
	for id, a := range s.Ports { // only about what is really offered
		if a.Port < 0 || a.Port > 65535 || len(a.Error) > 32 || a.Host != "" && !ValidHost(a.Host) || !slices.ContainsFunc(offered, func(o Offer) bool { return o.ID == id }) {
			delete(s.Ports, id)
		}
	}
	h.setStatus(s)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Home) openGame(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id, protocol := q.Get("offer"), q.Get("protocol")
	from, err := netip.ParseAddrPort(q.Get("from"))
	offered, _ := h.list()
	ok := slices.ContainsFunc(offered, func(o Offer) bool { return o.ID == id && o.speaks(protocol) })
	if err != nil || !ok || (protocol != "tcp" && protocol != "udp") || r.Header.Get("Upgrade") != upgrade {
		http.Error(w, "not offered", http.StatusNotFound)
		return
	}
	from = unmap(from)
	h.mu.Lock()
	full := h.open >= maxStreams
	if !full {
		h.open++
	}
	h.mu.Unlock()
	if full {
		http.Error(w, "too many connections", http.StatusServiceUnavailable)
		return
	}
	defer func() { h.mu.Lock(); h.open--; h.mu.Unlock() }()

	ctx, cancel := context.WithTimeout(r.Context(), dialGame)
	game, err := h.o.Dial(ctx, id, protocol, from)
	cancel()
	if err != nil {
		h.o.Log.Debug("a player came through the relay, but the game does not answer", "offer", id, "from", from, "err", err)
		http.Error(w, "the game does not answer", http.StatusBadGateway)
		return
	}
	defer game.Close()
	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetDeadline(time.Time{}) //nolint:errcheck // the server had set one for the request
	if _, err := io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: "+upgrade+"\r\n\r\n"); err != nil {
		return
	}
	if h.o.Arrived != nil {
		h.o.Arrived(id, from.Addr())
	}
	start, seen := time.Now(), "nobody" // the stand-in of a sleeping server is not the game
	if a := addrOf(game.LocalAddr()); a.IsValid() {
		seen = a.Addr().String()
	}
	stream := buffered{conn, rw.Reader}
	var in, out int64
	if protocol == "tcp" {
		in, out = splice(stream, game, nil)
	} else {
		in, out = shuttle(stream, game)
	}
	level := slog.LevelDebug
	if time.Since(start) > noteAfter { // the rest are server lists that look every few seconds
		level = slog.LevelInfo
	}
	h.o.Log.Log(context.Background(), level, "a player left the relay", "offer", id, "protocol", protocol, "from", from.Addr(),
		"seen_by_game_as", seen, "seconds", int(time.Since(start).Seconds()), "bytes_in", in, "bytes_out", out)
}

// splice copies between a stream of the link and a TCP connection until both
// directions have ended. One that ended passes that on, so that the other can
// finish.
func splice(stream, conn net.Conn, rate *bucket) (fromStream, fromConn int64) {
	type result struct {
		up  bool
		n   int64
		err error
	}
	done := make(chan result, 2)
	pipe := func(up bool, dst, src net.Conn) {
		n, err := copyLimited(dst, src, rate)
		if err == nil {
			err = closeWrite(dst)
		}
		done <- result{up, n, err}
	}
	go pipe(true, conn, stream)
	go pipe(false, stream, conn)
	for i := range 2 {
		r := <-done
		if r.up {
			fromStream = r.n
		} else {
			fromConn = r.n
		}
		if i == 0 {
			if r.err != nil {
				kill(stream)
				conn.Close()
			} else { // half closed; nobody may keep the rest open for ever
				at := time.Now().Add(halfOpen)
				stream.SetDeadline(at) //nolint:errcheck
				conn.SetDeadline(at)   //nolint:errcheck
			}
		}
	}
	kill(stream)
	conn.Close()
	return fromStream, fromConn
}

// kill ends both directions of a stream. Close alone only ends ours, and a read
// goes on until the other side has finished too.
func kill(stream net.Conn) {
	stream.Close()
	stream.SetDeadline(time.Unix(1, 0)) //nolint:errcheck
}

const (
	halfOpen = 30 * time.Second
	stuck    = time.Minute
)

func closeWrite(c net.Conn) error {
	if b, ok := c.(buffered); ok {
		c = b.Conn
	}
	if w, ok := c.(interface{ CloseWrite() error }); ok {
		return w.CloseWrite()
	}
	return c.Close() // a yamux stream only closes our direction
}

func copyLimited(dst, src net.Conn, rate *bucket) (total int64, err error) {
	buf := make([]byte, 16<<10)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			rate.wait(n)
			dst.SetWriteDeadline(time.Now().Add(stuck)) //nolint:errcheck // whoever takes nothing for so long is gone
			if _, err := dst.Write(buf[:n]); err != nil {
				return total, err
			}
			total += int64(n)
		}
		if errors.Is(err, io.EOF) {
			return total, nil
		}
		if err != nil {
			return total, err
		}
	}
}

// shuttle carries datagrams between the link and the UDP socket of one player.
// The public side decides when it is over.
func shuttle(stream net.Conn, game net.Conn) (in, out int64) {
	done := make(chan struct{})
	q := newQueue()
	var wg sync.WaitGroup
	wg.Go(func() { // from the game
		buf := make([]byte, maxDatagram)
		for {
			n, err := game.Read(buf)
			if err != nil {
				select {
				case <-done:
					return
				case <-time.After(50 * time.Millisecond): // "connection refused" while it restarts
					if errors.Is(err, net.ErrClosed) {
						return
					}
					continue
				}
			}
			q.put(append([]byte(nil), buf[:n]...))
		}
	})
	wg.Go(func() {
		if err := sendDatagrams(stream, q, done, func(n int) { out += int64(n) }); err != nil {
			kill(stream)
		}
	})
	r, buf := bufio.NewReaderSize(stream, 16<<10), make([]byte, maxDatagram)
	for {
		d, err := readDatagram(r, buf)
		if err != nil {
			break
		}
		in += int64(len(d))
		game.Write(d) //nolint:errcheck // it may restart; UDP promises nothing
	}
	close(done)
	kill(stream)
	game.Close()
	wg.Wait()
	return in, out
}

// Disguise is the address under which the game sees a player: one of this
// machine's own (127.x.y.z), always the same for the same player. So a ban by
// address, or a limit for each address, still means one person. It is made from
// a /64 for IPv6, which is what one household has.
func Disguise(player netip.Addr) netip.Addr {
	player = player.Unmap().WithZone("")
	b := player.AsSlice()
	if player.Is6() {
		b = b[:8]
	}
	// FNV-1a; nobody gains anything from a collision but the same ban.
	h := uint32(2166136261)
	for _, c := range b {
		h = (h ^ uint32(c)) * 16777619
	}
	h ^= h >> 22 // 22 bits remain; 127.0.0.0/10 stays free for what people configure
	return netip.AddrFrom4([4]byte{127, 64 | byte(h>>16)&0x3f, byte(h >> 8), max(1, byte(h))})
}

// DialGame connects to a port of this machine in the disguise of a player.
// Where the system has no such address it is plain 127.0.0.1.
func DialGame(ctx context.Context, protocol string, port int, player netip.Addr) (net.Conn, error) {
	to := netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), uint16(port)).String()
	from := net.IP(Disguise(player).AsSlice())
	var d net.Dialer
	if protocol == "udp" {
		d.LocalAddr = &net.UDPAddr{IP: from}
	} else {
		d.LocalAddr = &net.TCPAddr{IP: from}
	}
	c, err := d.DialContext(ctx, protocol, to)
	if err != nil && ctx.Err() == nil && !strings.Contains(err.Error(), "refused") {
		d.LocalAddr = nil
		return d.DialContext(ctx, protocol, to)
	}
	return c, err
}
