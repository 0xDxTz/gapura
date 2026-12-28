package sleep

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/0xDxTz/game-panel/internal/node/query"
)

// Status is what the server list showed while the server was up.
type Status = query.Status

const (
	// A proxy that forwards player information the old way (BungeeCord) puts
	// the skin into the host name, which takes a few kilobytes.
	maxHandshake = 8 << 10
	// Between 1.19 and 1.19.2 a login carries a public key and its signature.
	maxLogin = 2 << 10

	toStatus   = 1
	toLogin    = 2
	toTransfer = 3 // a login that another server sent over

	snapshotBit = 1 << 30 // protocol numbers of snapshots have no order
)

var errProtocol = errors.New("not the Minecraft protocol")

// serve talks to one client. It returns the visitor when somebody wants to
// join and the server should wake up.
func (l *Listener) serve(c net.Conn, addr netip.Addr) *Visitor {
	r := bufio.NewReaderSize(c, 512)
	if skipProxyHeader(r) != nil {
		return nil
	}
	hello, err := packet(r, maxHandshake)
	if err != nil {
		return nil
	}
	protocol, next, err := parseHandshake(hello)
	if err != nil {
		return nil
	}
	if next == toStatus {
		l.serveStatus(c, r)
		return nil
	}
	login, err := packet(r, maxLogin)
	if err != nil {
		return nil
	}
	name, err := parseLogin(login, protocol)
	if err != nil {
		return nil
	}
	text, wake := l.reply(name, addr)
	reason, _ := json.Marshal(map[string]string{"text": text}) // a login is refused in JSON in every version
	if _, err := c.Write(build(0, appendString(nil, reason))); err != nil {
		return nil
	}
	// The client hangs up when it has read this. Waiting for that delivers the
	// message for sure and leaves no socket of ours in TIME_WAIT on the port.
	c.SetReadDeadline(time.Now().Add(time.Second))
	io.Copy(io.Discard, io.LimitReader(r, maxLogin))
	if !wake {
		return nil
	}
	return &Visitor{Name: name, Addr: addr}
}

func (l *Listener) reply(name string, addr netip.Addr) (text string, wake bool) {
	if !l.mayWake(name) {
		l.refused(addr)
		return "You are not white-listed on this server!", false // what the server itself says
	}
	switch {
	case l.busy.Load():
		return l.conf.Name + " cannot start right now. Please try again later.", false
	case l.joined.Load():
	case l.doubted(addr):
		return l.conf.Name + " is asleep. Join once more to wake it up.", false
	}
	return fmt.Sprintf("%s was asleep and is starting now. Please join again in %s.", l.conf.Name, about(l.conf.Takes)), true
}

// about rounds up: coming back too early is more annoying than too late.
func about(d time.Duration) string {
	switch s := int(d.Seconds()) + 1; {
	case d <= 0:
		return "about a minute"
	case s <= 90:
		return fmt.Sprintf("about %d seconds", (s+9)/10*10)
	default:
		return fmt.Sprintf("about %d minutes", (s+59)/60)
	}
}

func (l *Listener) serveStatus(c net.Conn, r *bufio.Reader) {
	if p, err := packet(r, 1); err != nil || p[0] != 0 {
		return
	}
	if _, err := c.Write(l.answer); err != nil {
		return
	}
	// Then the client measures the delay with an echo.
	if p, err := packet(r, 9); err == nil && len(p) == 9 && p[0] == 1 {
		c.Write(build(1, p[1:]))
		c.SetReadDeadline(time.Now().Add(time.Second))
		r.ReadByte()
	}
}

func statusPacket(conf Config) []byte {
	type text struct {
		Text string `json:"text"`
	}
	s := conf.Status
	title := s.MOTD
	if title == "" {
		title = conf.Name
	}
	var out struct {
		Version struct {
			Name     string `json:"name"`
			Protocol int    `json:"protocol"`
		} `json:"version"`
		Players struct {
			Max    int `json:"max"`
			Online int `json:"online"`
		} `json:"players"`
		Description text   `json:"description"`
		Favicon     string `json:"favicon,omitempty"`
	}
	out.Version.Name, out.Version.Protocol = s.Version, s.Protocol
	out.Players.Max = s.Max
	out.Description.Text = title + "\n§7Asleep. Join to wake it up." // the list shows two lines
	out.Favicon = s.Icon
	body, _ := json.Marshal(out)
	return build(0, appendString(nil, body))
}

// ---------- the protocol ----------

// packet reads one packet, id first, without its length. Memory is only taken
// for what really arrives.
func packet(r *bufio.Reader, limit int) ([]byte, error) {
	n, err := query.ReadVarint(r)
	if err != nil {
		return nil, err
	}
	if n < 1 || n > uint32(limit) {
		return nil, errProtocol
	}
	b, err := io.ReadAll(io.LimitReader(r, int64(n)))
	if err == nil && len(b) < int(n) {
		err = io.ErrUnexpectedEOF
	}
	return b, err
}

func build(id byte, data []byte) []byte {
	return append(append(binary.AppendUvarint(nil, uint64(len(data)+1)), id), data...)
}

func appendString[T string | []byte](b []byte, s T) []byte {
	return append(binary.AppendUvarint(b, uint64(len(s))), s...)
}

func takeString(b []byte, maxChars int) (string, []byte, error) {
	r := newCursor(b)
	n, err := query.ReadVarint(r)
	if err != nil || uint64(n) > uint64(len(r.rest)) {
		return "", nil, errProtocol
	}
	s := string(r.rest[:n])
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxChars {
		return "", nil, errProtocol
	}
	return s, r.rest[n:], nil
}

type cursor struct{ rest []byte }

func newCursor(b []byte) *cursor { return &cursor{b} }

func (c *cursor) ReadByte() (byte, error) {
	if len(c.rest) == 0 {
		return 0, io.EOF
	}
	b := c.rest[0]
	c.rest = c.rest[1:]
	return b, nil
}

// parseHandshake: id 0, protocol version, host as typed, port, what comes next.
func parseHandshake(p []byte) (protocol, next int, err error) {
	c := newCursor(p)
	if id, err := c.ReadByte(); err != nil || id != 0 {
		return 0, 0, errProtocol
	}
	version, err := query.ReadVarint(c)
	if err != nil {
		return 0, 0, errProtocol
	}
	_, rest, err := takeString(c.rest, maxHandshake)
	if err != nil || len(rest) != 3 {
		return 0, 0, errProtocol
	}
	next = int(rest[2])
	if next < toStatus || next > toTransfer {
		return 0, 0, errProtocol
	}
	return int(int32(version)), next, nil
}

// parseLogin reads the login start packet. What follows the name depends on
// the version; a program that only pretends rarely gets it right.
func parseLogin(p []byte, protocol int) (string, error) {
	if len(p) == 0 || p[0] != 0 {
		return "", errProtocol
	}
	name, rest, err := takeString(p[1:], 16)
	if err != nil || name == "" || strings.ContainsFunc(name, func(r rune) bool { return r <= ' ' || r >= 0x7f }) {
		return "", errProtocol
	}
	optionalID := func(b []byte) bool { return len(b) == 1 && b[0] == 0 || len(b) == 17 && b[0] == 1 }
	ok := false
	switch {
	case protocol <= 0:
	case protocol&snapshotBit != 0:
		ok = true
	case protocol <= 758: // up to 1.18.2
		ok = len(rest) == 0
	case protocol <= 760: // up to 1.19.2: an optional key, then an optional id
		ok = len(rest) >= 1 && rest[0] <= 1
	case protocol <= 763: // up to 1.20.1
		ok = optionalID(rest)
	default:
		ok = len(rest) == 16
	}
	if !ok {
		return "", errProtocol
	}
	return name, nil
}

// skipProxyHeader reads past what load balancers and tunnels put in front of
// a connection when the server is set up for the PROXY protocol. The address
// in it is not used: whoever connects directly could write anything there.
func skipProxyHeader(r *bufio.Reader) error {
	b, err := r.Peek(2) // a handshake is longer than that
	if err != nil {
		return err
	}
	switch {
	case b[0] == 'P' && b[1] == 'R': // version 1: a line of text
		line, err := r.ReadSlice('\n')
		if err != nil || len(line) > 107 || !strings.HasPrefix(string(line), "PROXY ") {
			return errProtocol
		}
	case b[0] == '\r' && b[1] == '\n': // version 2
		var h [16]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return err
		}
		n := int(binary.BigEndian.Uint16(h[14:]))
		if string(h[:12]) != "\r\n\r\n\x00\r\nQUIT\n" || n > 1024 {
			return errProtocol
		}
		_, err := r.Discard(n)
		return err
	}
	return nil
}
