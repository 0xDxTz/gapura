package relay

import (
	"net"
	"net/netip"
	"slices"
	"strconv"
	"sync"
)

// Book remembers which public port belongs to which offer, because friends
// have saved the address. Keys are "<link>/<offer>".
type Book struct {
	mu   sync.Mutex
	list []Entry // the least recently used first
	save func([]Entry)
}

type Entry struct {
	Key  string `json:"key"`
	Port int    `json:"port"`
}

// NewBook starts with what was saved. save gets a copy after every change.
func NewBook(list []Entry, save func([]Entry)) *Book {
	return &Book{list: slices.Clone(list), save: save}
}

func (b *Book) port(key string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, e := range b.list {
		if e.Key == key {
			return e.Port
		}
	}
	return 0
}

// takenFor tells whether a port is promised to somebody else.
func (b *Book) takenFor(key string, port int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.ContainsFunc(b.list, func(e Entry) bool { return e.Port == port && e.Key != key })
}

func (b *Book) set(key string, port int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.list = slices.DeleteFunc(b.list, func(e Entry) bool { return e.Key == key || e.Port == port })
	b.list = append(b.list, Entry{key, port})
	if b.save != nil {
		b.save(slices.Clone(b.list))
	}
}

// sockets are the listeners of one offer, on one number.
type sockets struct {
	port int
	tcp  net.Listener
	udp  *net.UDPConn
}

func (s *sockets) close() {
	if s.tcp != nil {
		s.tcp.Close()
	}
	if s.udp != nil {
		s.udp.Close()
	}
}

func addrPort(l net.Listener) int { return l.Addr().(*net.TCPAddr).Port }

func itoa(i int) string { return strconv.Itoa(i) }

func listen(ip netip.Addr, port int, o Offer) (*sockets, error) {
	host := ""
	if ip.IsValid() {
		host = ip.String()
	}
	address := net.JoinHostPort(host, strconv.Itoa(port))
	s := &sockets{port: port}
	var err error
	if o.speaks("tcp") {
		if s.tcp, err = net.Listen("tcp", address); err != nil {
			return nil, err
		}
	}
	if o.speaks("udp") {
		var c net.PacketConn
		if c, err = net.ListenPacket("udp", address); err != nil {
			s.close()
			return nil, err
		}
		s.udp = c.(*net.UDPConn)
	}
	return s, nil
}
