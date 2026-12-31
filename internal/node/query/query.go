// Package query asks a running game who is playing, with the protocols server
// lists use. The game is untrusted code, so every answer is bounded in time
// and size and parsed defensively.
package query

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/0xDxTz/gapura/internal/api"
)

const (
	timeout    = 2 * time.Second // for one protocol, all its round trips included
	maxStatus  = 1 << 20         // a Minecraft status can carry an icon
	maxHTTP    = 16 << 10        // headers and body of Bedrock's answer
	maxNames   = 100
	maxNameLen = 48
	maxPlayers = 1_000_000
)

var errMalformed = errors.New("malformed answer")

// protocol asks one question on a fresh connection. Its deadline is absolute.
type protocol struct {
	network string
	ask     func(c net.Conn, deadline time.Time) (*api.Players, error)
	host    func() (string, error) // an address of this machine; nil = loopback
}

var protocols = map[string][]protocol{ // in the order they are tried
	"minecraft": {{network: "tcp", ask: minecraft}},
	"bedrock":   {{network: "tcp", ask: bedrockHTTP}, {network: "udp", ask: bedrockPing}},
	// Games on the Source engine itself (Garry's Mod) never answer 127.0.0.1.
	"source": {{network: "udp", ask: source}, {network: "udp", ask: source, host: ownAddress}},
}

// Query watches one run of a game. It is not safe for concurrent use.
type Query struct {
	port   int
	try    []protocol
	worked *protocol // asked alone from then on, until it fails
}

// New prepares a query of one of the template's types: minecraft, bedrock or
// source. It takes a port and no host, because it must never ask anything but
// a server of this machine.
func New(kind string, port int) (*Query, error) {
	try := protocols[kind]
	if try == nil {
		return nil, fmt.Errorf("unknown query type %q", kind)
	}
	return &Query{port: port, try: try}, nil
}

func (q *Query) Players(ctx context.Context) (*api.Players, error) {
	try := q.try
	if q.worked != nil {
		try = []protocol{*q.worked}
	}
	q.worked = nil
	var errs []error
	for _, p := range try {
		players, err := q.askOne(ctx, p)
		if err == nil {
			q.worked = &p
			players.Online = min(max(players.Online, 0), maxPlayers)
			players.Max = min(max(players.Max, 0), maxPlayers)
			return players, nil
		}
		errs = append(errs, err)
	}
	return nil, errors.Join(errs...)
}

func (q *Query) askOne(ctx context.Context, p protocol) (*api.Players, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	host := "127.0.0.1"
	if p.host != nil {
		var err error
		if host, err = p.host(); err != nil {
			return nil, err
		}
	}
	var d net.Dialer
	c, err := d.DialContext(ctx, p.network, net.JoinHostPort(host, strconv.Itoa(q.port)))
	if err != nil {
		return nil, err
	}
	defer c.Close()
	deadline, _ := ctx.Deadline()
	c.SetDeadline(deadline)
	return p.ask(c, deadline)
}

// ownAddress is the address this machine uses towards others. Connecting a UDP
// socket only looks up the route; nothing is sent to the address, which is
// reserved for documentation anyway.
func ownAddress() (string, error) {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return "", fmt.Errorf("this machine has no address besides loopback: %w", err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String(), nil
}

// ---------- Minecraft: Java Edition, status ping ----------

func minecraft(c net.Conn, _ time.Time) (*api.Players, error) {
	b, err := minecraftStatus(c)
	if err != nil {
		return nil, err
	}
	return parseMinecraft(b)
}

func minecraftStatus(c net.Conn) ([]byte, error) {
	host, portText, _ := net.SplitHostPort(c.RemoteAddr().String())
	port, _ := strconv.Atoi(portText)
	var hello []byte
	hello = binary.AppendUvarint(hello, 0)              // handshake
	hello = append(hello, 0xff, 0xff, 0xff, 0xff, 0x0f) // protocol -1: only asking
	hello = binary.AppendUvarint(hello, uint64(len(host)))
	hello = append(hello, host...)
	hello = binary.BigEndian.AppendUint16(hello, uint16(port))
	hello = append(hello, 1) // next: status
	msg := append(binary.AppendUvarint(nil, uint64(len(hello))), hello...)
	if _, err := c.Write(append(msg, 1, 0)); err != nil { // and the empty status request
		return nil, err
	}

	r := bufio.NewReader(io.LimitReader(c, maxStatus+16))
	if _, err := ReadVarint(r); err != nil { // packet length; the string has its own
		return nil, err
	}
	if id, err := ReadVarint(r); err != nil || id != 0 {
		return nil, errMalformed
	}
	n, err := ReadVarint(r)
	if err != nil || n > maxStatus {
		return nil, errMalformed
	}
	return io.ReadAll(io.LimitReader(r, int64(n)))
}

// Status is the part of a server's appearance that outlives it: the listener
// that stands in for a sleeping server shows it.
type Status struct {
	Version  string `json:"version"`
	Protocol int    `json:"protocol"`
	Max      int    `json:"max"`
	MOTD     string `json:"motd,omitempty"` // its first line, with colour codes
	Icon     string `json:"icon,omitempty"` // a data: URL
}

const (
	maxIcon = 32 << 10 // 64x64 pixels are usually a tenth of that
	maxMOTD = 100
)

// JavaStatus asks a Minecraft: Java Edition server of this machine how it
// looks in the server list.
func JavaStatus(ctx context.Context, port int) (Status, error) {
	q := &Query{port: port}
	var st Status
	_, err := q.askOne(ctx, protocol{network: "tcp", ask: func(c net.Conn, _ time.Time) (*api.Players, error) {
		b, err := minecraftStatus(c)
		if err == nil {
			st, err = parseStatus(b)
		}
		return nil, err
	}})
	return st, err
}

func parseStatus(body []byte) (Status, error) {
	var in struct {
		Version struct {
			Name     string `json:"name"`
			Protocol int    `json:"protocol"`
		} `json:"version"`
		Players struct {
			Max int `json:"max"`
		} `json:"players"`
		Description any    `json:"description"`
		Favicon     string `json:"favicon"`
	}
	if json.Unmarshal(body, &in) != nil || in.Version.Protocol == 0 {
		return Status{}, errMalformed
	}
	st := Status{Version: cleanName(in.Version.Name), Protocol: in.Version.Protocol, Max: min(max(in.Players.Max, 0), maxPlayers)}
	line, _, _ := strings.Cut(strings.TrimSpace(flatten(in.Description, 0)), "\n")
	st.MOTD = clean(line, maxMOTD)
	if len(in.Favicon) <= maxIcon && strings.HasPrefix(in.Favicon, "data:image/png;base64,") {
		st.Icon = in.Favicon
	}
	return st, nil
}

// flatten takes the text out of a chat component; colours given as fields are lost.
func flatten(v any, depth int) string {
	if depth > 8 {
		return ""
	}
	switch v := v.(type) {
	case string:
		return v
	case []any:
		var b strings.Builder
		for _, e := range v {
			if b.Len() < 1024 {
				b.WriteString(flatten(e, depth+1))
			}
		}
		return b.String()
	case map[string]any:
		return flatten(v["text"], depth+1) + flatten(v["extra"], depth+1)
	}
	return ""
}

// ReadVarint reads the protocol's 32-bit LEB128 number.
func ReadVarint(r io.ByteReader) (uint32, error) {
	var v uint32
	for i := range 5 {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		v |= uint32(b&0x7f) << (7 * i)
		if b < 0x80 {
			return v, nil
		}
	}
	return 0, errMalformed
}

func parseMinecraft(body []byte) (*api.Players, error) {
	var s struct {
		Version struct {
			Name string `json:"name"`
		} `json:"version"`
		Players *struct {
			Online int `json:"online"`
			Max    int `json:"max"`
			Sample []struct {
				Name string `json:"name"`
			} `json:"sample"`
		} `json:"players"`
	}
	if err := json.Unmarshal(body, &s); err != nil {
		return nil, errMalformed
	}
	if s.Players == nil { // the server hides them
		return nil, errors.New("the server does not tell its players")
	}
	p := &api.Players{Online: s.Players.Online, Max: s.Players.Max, Version: GameVersion(s.Version.Name)}
	for _, e := range s.Players.Sample {
		// Plugins use the sample for advertising lines.
		if name := cleanName(e.Name); name != "" && !strings.ContainsAny(name, "§ ") && len(p.Names) < maxNames {
			p.Names = append(p.Names, name)
		}
	}
	return p, nil
}

// ---------- Minecraft: Bedrock Edition ----------

// bedrockHTTP is how servers since 1.26.70 or so tell their players. The
// request is written on our own connection instead of through http.Client, so
// neither a redirect nor a proxy setting can lead it anywhere else. The answer is
// empty when enable-lan-visibility is off; nobody knows the players then.
func bedrockHTTP(c net.Conn, _ time.Time) (*api.Players, error) {
	req, err := http.NewRequest(http.MethodGet, "http://"+c.RemoteAddr().String()+"/v1/join", nil)
	if err != nil {
		return nil, err
	}
	req.Close = true
	// The server hangs up first. Its end of the connection would linger on the
	// game's port for a minute, and a restart in that time could not open the
	// port (template.Port.MustBeFree). Closing with a reset leaves nothing.
	if tcp, ok := c.(*net.TCPConn); ok {
		tcp.SetLinger(0) //nolint:errcheck // then the node waits before the next start
	}
	if err := req.Write(c); err != nil {
		return nil, err
	}
	res, err := http.ReadResponse(bufio.NewReader(io.LimitReader(c, maxHTTP)), req)
	if err != nil {
		return nil, errMalformed
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("answered %d", res.StatusCode)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, errMalformed
	}
	return parseJoin(body)
}

func parseJoin(body []byte) (*api.Players, error) {
	var j struct {
		Players    *int   `json:"players"`
		MaxPlayers *int   `json:"maxPlayers"`
		Version    string `json:"version"`
	}
	if json.Unmarshal(body, &j) != nil || j.Players == nil || j.MaxPlayers == nil {
		return nil, errMalformed
	}
	return &api.Players{Online: *j.Players, Max: *j.MaxPlayers, Version: GameVersion(j.Version)}, nil
}

var raknetMagic = []byte{0x00, 0xff, 0xff, 0x00, 0xfe, 0xfe, 0xfe, 0xfe, 0xfd, 0xfd, 0xfd, 0xfd, 0x12, 0x34, 0x56, 0x78}

// bedrockPing is RakNet's unconnected ping, which older servers answer.
func bedrockPing(c net.Conn, deadline time.Time) (*api.Players, error) {
	msg := make([]byte, 9, 33) // id and time
	msg[0] = 0x01
	msg = append(append(msg, raknetMagic...), 0, 0, 0, 0, 0, 0, 0, 0) // client id
	b, err := ask(c, msg, deadline)
	if err != nil {
		return nil, err
	}
	return parseBedrock(b)
}

func parseBedrock(b []byte) (*api.Players, error) {
	// id, time(8), server id(8), magic(16), length(2), "MCPE;motd;protocol;version;online;max;..."
	if len(b) < 35 || b[0] != 0x1c || !bytes.Equal(b[17:33], raknetMagic) {
		return nil, errMalformed
	}
	// The motd may contain an escaped "\;".
	text := strings.ReplaceAll(string(b[35:]), `\;`, "")
	f := strings.Split(text, ";")
	if len(f) < 6 {
		return nil, errMalformed
	}
	online, err1 := strconv.Atoi(f[4])
	limit, err2 := strconv.Atoi(f[5])
	if err1 != nil || err2 != nil {
		return nil, errMalformed
	}
	return &api.Players{Online: online, Max: limit, Version: GameVersion(f[3])}, nil
}

// ---------- Source engine and relatives, A2S_INFO ----------

func source(c net.Conn, deadline time.Time) (*api.Players, error) {
	msg := []byte("\xff\xff\xff\xffTSource Engine Query\x00")
	b, err := ask(c, msg, deadline)
	if err != nil {
		return nil, err
	}
	for range 2 { // a challenge must be sent back, normally once
		if len(b) < 9 || b[4] != 'A' {
			break
		}
		if b, err = ask(c, append(bytes.Clone(msg), b[5:9]...), deadline); err != nil {
			return nil, err
		}
	}
	return parseSource(b)
}

func parseSource(b []byte) (*api.Players, error) {
	if len(b) < 6 || !bytes.HasPrefix(b, []byte("\xff\xff\xff\xff")) || b[4] != 'I' {
		return nil, errMalformed
	}
	b = b[6:]     // header, type, protocol
	for range 4 { // name, map, folder, game
		_, rest, ok := bytes.Cut(b, []byte{0})
		if !ok {
			return nil, errMalformed
		}
		b = rest
	}
	if len(b) < 5 { // app id(2), players, max, bots
		return nil, errMalformed
	}
	// Bots are counted as players by the game, not by people.
	p := &api.Players{Online: max(int(b[2])-int(b[4]), 0), Max: int(b[3])}
	if len(b) > 9 { // server type, system, password, anti-cheat, version
		version, _, _ := bytes.Cut(b[9:], []byte{0})
		p.Version = GameVersion(string(version))
	}
	return p, nil
}

// ask sends a datagram and returns the answer, trying once more when it got lost.
func ask(c net.Conn, msg []byte, deadline time.Time) ([]byte, error) {
	buf := make([]byte, 4096)
	for try := range 2 {
		if _, err := c.Write(msg); err != nil {
			return nil, err
		}
		if try == 0 {
			c.SetReadDeadline(time.Now().Add(time.Until(deadline) / 3))
		} else {
			c.SetReadDeadline(deadline)
		}
		n, err := c.Read(buf)
		if err == nil {
			return buf[:n], nil
		}
		var ne net.Error
		if !errors.As(err, &ne) || !ne.Timeout() {
			return nil, err
		}
	}
	return nil, errors.New("no answer")
}

func cleanName(s string) string { return clean(s, maxNameLen) }

var version = regexp.MustCompile(`^(?:[A-Za-z+]+ )?v?([0-9][0-9A-Za-z.+_-]{0,31})$`)

// GameVersion takes the number out of what a server calls its version, "Paper
// 1.21.8" for example. Some show other text there; that is no version.
func GameVersion(s string) string {
	if m := version.FindStringSubmatch(clean(s, maxNameLen)); m != nil {
		return m[1]
	}
	return ""
}

func clean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit])
	}
	return strings.TrimSpace(s)
}
