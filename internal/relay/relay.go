// Package relay lets players reach a game on a machine that nobody can connect
// to, through one that has a public address. The home side dials out and says
// which ports it offers; the public side listens and passes connections back
// through that same link.
//
//	player ──▶ Exit (public) ══ link that Home opened ══▶ Home ──▶ game on 127.0.0.1
//
// Who can do what is in docs/relay.md. The core of it: the public side names an
// offer, never an address, and Home looks up itself where that offer leads. No
// message in either direction asks the other side to connect to somewhere.
package relay

import (
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"regexp"
	"sync/atomic"
)

// Routes that Home answers. The public side is always the HTTP client.
//
//	GET  /relay/v1/offers  NDJSON of Offers: the whole list, now and at every change
//	PUT  /relay/v1/status  Status → 204
//	GET  /relay/v1/open?offer=&protocol=tcp|udp&from=ip:port with Upgrade: gapura-relay
//	     → 101 and then the bytes of the connection; for UDP each datagram behind its
//	     length in two bytes. 404 when nothing like that is offered, 502 when the game does not answer
const (
	offersPath = "/relay/v1/offers"
	statusPath = "/relay/v1/status"
	openPath   = "/relay/v1/open"
	upgrade    = "gapura-relay"
)

// Where Home calls: a panel, or `gapura relay`.
const (
	PanelPath  = "/api/node/relay"
	PublicPath = "/relay/link"
)

// Offer is one port of a game that wants to be reached.
type Offer struct {
	ID       string `json:"id"`       // chosen by Home, stable: the public port stays the same for it
	Protocol string `json:"protocol"` // tcp|udp|both
	Port     int    `json:"port"`     // of the game; the public one is the same if it is free
	// Base is the ID of the offer that this one keeps its distance to, because
	// the game counts its other ports from the first one.
	Base string `json:"base,omitempty"`
	// Name of the server and Java, that it speaks the protocol of Minecraft: Java
	// Edition, are for relays with a domain.
	Name string `json:"name,omitempty"`
	Java bool   `json:"java,omitempty"`
}

type offers struct {
	Offers []Offer `json:"offers"`
}

// Status is what the public side made of the offers.
type Status struct {
	// Host is where players connect; "" = the name under which Home called.
	Host  string              `json:"host,omitempty"`
	Ports map[string]Assigned `json:"ports"` // by offer
}

type Assigned struct {
	Port  int    `json:"port,omitempty"`  // public; 0 = not open
	Host  string `json:"host,omitempty"`  // "" = Status.Host
	Error string `json:"error,omitempty"` // full|limit|denied|busy
}

const (
	maxOffers   = 256 // in one list, far above what limits allow
	maxOfferID  = 100
	maxList     = 256 << 10
	maxDatagram = 65507
)

var offerID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_./-]*$`)

func (o Offer) valid() bool {
	return len(o.ID) <= maxOfferID && offerID.MatchString(o.ID) && len(o.Base) <= maxOfferID && len(o.Name) <= maxOfferID*4 && o.Port > 0 && o.Port <= 65535 &&
		(o.Protocol == "tcp" || o.Protocol == "udp" || o.Protocol == "both")
}

// speaks tells whether the offer is for this protocol.
func (o Offer) speaks(protocol string) bool { return o.Protocol == protocol || o.Protocol == "both" }

// buffered is a connection of which the HTTP code has read a little too much.
type buffered struct {
	net.Conn
	r io.Reader
}

func (b buffered) Read(p []byte) (int, error) { return b.r.Read(p) }

// ---------- datagrams on a stream ----------

// queue holds datagrams for a stream that is slower than they come. It is
// short, and when it is full the oldest go: for a game, late is worse than lost.
// Whatever is received from ch goes through take. Only one goroutine puts.
type queue struct {
	ch    chan []byte
	bytes *atomic.Int64
}

const (
	queueLength = 64
	queueBytes  = 128 << 10 // more than that many datagrams of a game
)

func newQueue() queue { return queue{make(chan []byte, queueLength), new(atomic.Int64)} }

func (q queue) take(datagram []byte) []byte {
	q.bytes.Add(-int64(len(datagram)))
	return datagram
}

func (q queue) put(datagram []byte) {
	n := int64(len(datagram))
	for q.bytes.Add(n); ; {
		if q.bytes.Load() <= queueBytes {
			select {
			case q.ch <- datagram:
				return
			default:
			}
		}
		select {
		case d := <-q.ch:
			q.take(d)
		default:
		}
	}
}

// sendDatagrams writes what is in the queue until done is closed. What waited
// together travels together.
func sendDatagrams(w io.Writer, q queue, done <-chan struct{}, sent func(int)) error {
	buf := make([]byte, 0, 4096)
	for {
		select {
		case <-done:
			return nil
		case d := <-q.ch:
			q.take(d)
			buf = append(binary.BigEndian.AppendUint16(buf[:0], uint16(len(d))), d...)
		}
		for more := true; more && len(buf) < 16<<10; {
			select {
			case d := <-q.ch:
				q.take(d)
				buf = append(binary.BigEndian.AppendUint16(buf, uint16(len(d))), d...)
			default:
				more = false
			}
		}
		if _, err := w.Write(buf); err != nil {
			return err
		}
		sent(len(buf))
	}
}

// readDatagram reads one into buf, which has room for the largest.
func readDatagram(r io.Reader, buf []byte) ([]byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(head[:]))
	if n > len(buf) {
		return nil, io.ErrShortBuffer
	}
	_, err := io.ReadFull(r, buf[:n])
	return buf[:n], err
}

func addrOf(a net.Addr) netip.AddrPort {
	switch a := a.(type) {
	case *net.TCPAddr:
		return unmap(a.AddrPort())
	case *net.UDPAddr:
		return unmap(a.AddrPort())
	}
	return netip.AddrPort{}
}

func unmap(a netip.AddrPort) netip.AddrPort {
	return netip.AddrPortFrom(a.Addr().Unmap().WithZone(""), a.Port())
}
