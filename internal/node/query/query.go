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
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/0xDxTz/game-panel/internal/api"
)

const (
	timeout    = 2 * time.Second
	maxStatus  = 1 << 20 // a Minecraft status can carry an icon
	maxNames   = 100
	maxNameLen = 48
	maxPlayers = 1_000_000
)

var errMalformed = errors.New("malformed answer")

// Players queries addr ("127.0.0.1:25565") with one of the template's query
// types: minecraft, bedrock or source.
func Players(ctx context.Context, kind, addr string) (*api.Players, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	network, ask := "udp", source
	switch kind {
	case "minecraft":
		network, ask = "tcp", minecraft
	case "bedrock":
		ask = bedrock
	case "source":
	default:
		return nil, fmt.Errorf("unknown query type %q", kind)
	}
	var d net.Dialer
	c, err := d.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	deadline, _ := ctx.Deadline()
	c.SetDeadline(deadline)
	p, err := ask(c)
	if err != nil {
		return nil, err
	}
	p.Online = min(max(p.Online, 0), maxPlayers)
	p.Max = min(max(p.Max, 0), maxPlayers)
	return p, nil
}

// ---------- Minecraft: Java Edition, status ping ----------

func minecraft(c net.Conn) (*api.Players, error) {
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
	if _, err := varint(r); err != nil { // packet length; the string has its own
		return nil, err
	}
	if id, err := varint(r); err != nil || id != 0 {
		return nil, errMalformed
	}
	n, err := varint(r)
	if err != nil || n > maxStatus {
		return nil, errMalformed
	}
	body, err := io.ReadAll(io.LimitReader(r, int64(n)))
	if err != nil {
		return nil, err
	}
	return parseMinecraft(body)
}

// varint reads the protocol's 32-bit LEB128 number.
func varint(r io.ByteReader) (uint32, error) {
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
	p := &api.Players{Online: s.Players.Online, Max: s.Players.Max}
	for _, e := range s.Players.Sample {
		// Plugins use the sample for advertising lines.
		if name := cleanName(e.Name); name != "" && !strings.ContainsAny(name, "§ ") && len(p.Names) < maxNames {
			p.Names = append(p.Names, name)
		}
	}
	return p, nil
}

// ---------- Minecraft: Bedrock Edition, unconnected ping ----------

var raknetMagic = []byte{0x00, 0xff, 0xff, 0x00, 0xfe, 0xfe, 0xfe, 0xfe, 0xfd, 0xfd, 0xfd, 0xfd, 0x12, 0x34, 0x56, 0x78}

func bedrock(c net.Conn) (*api.Players, error) {
	msg := make([]byte, 9, 33) // id and time
	msg[0] = 0x01
	msg = append(append(msg, raknetMagic...), 0, 0, 0, 0, 0, 0, 0, 0) // client id
	b, err := ask(c, msg)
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
	return &api.Players{Online: online, Max: limit}, nil
}

// ---------- Source engine and relatives, A2S_INFO ----------

func source(c net.Conn) (*api.Players, error) {
	msg := []byte("\xff\xff\xff\xffTSource Engine Query\x00")
	b, err := ask(c, msg)
	if err != nil {
		return nil, err
	}
	for range 2 { // a challenge must be sent back, normally once
		if len(b) < 9 || b[4] != 'A' {
			break
		}
		if b, err = ask(c, append(bytes.Clone(msg), b[5:9]...)); err != nil {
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
	return &api.Players{Online: max(int(b[2])-int(b[4]), 0), Max: int(b[3])}, nil
}

// ask sends a datagram and returns the answer, trying once more when it got lost.
func ask(c net.Conn, msg []byte) ([]byte, error) {
	buf := make([]byte, 4096)
	end := time.Now().Add(timeout)
	for try := range 2 {
		if _, err := c.Write(msg); err != nil {
			return nil, err
		}
		if try == 0 {
			c.SetReadDeadline(time.Now().Add(timeout / 3))
		} else {
			c.SetReadDeadline(end)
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

func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	if r := []rune(s); len(r) > maxNameLen {
		s = string(r[:maxNameLen])
	}
	return strings.TrimSpace(s)
}
