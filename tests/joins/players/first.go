package players

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

// Games that let nobody in without an account at Steam, or whose protocol is not
// public, still answer the first packet of a connection. That proves that
// players reach the game, not that they get in.

// FirstPacket is the beginning of a connection in one way games talk.
type FirstPacket struct {
	Name string
	ask  [][]byte // variants
	is   func(b []byte) bool
}

// SteamSockets is what Steam's networking library begins with.
// https://github.com/ValveSoftware/GameNetworkingSockets
var SteamSockets = FirstPacket{"Steam's networking library", [][]byte{steamChallenge()}, func(b []byte) bool { return b[0] == 33 }}

func steamChallenge() []byte {
	m := []byte{1<<3 | 5, 0x47, 0x50, 0x52, 0x41}           // connection id
	m = append(m, 3<<3|1, 1, 2, 3, 4, 5, 6, 7, 8, 4<<3, 13) // our time, protocol
	b := append(binary.LittleEndian.AppendUint16([]byte{32}, uint16(len(m))), m...)
	return append(b, make([]byte, 512-len(b))...)
}

var raknetMagic = []byte{0x00, 0xff, 0xff, 0x00, 0xfe, 0xfe, 0xfe, 0xfe, 0xfd, 0xfd, 0xfd, 0xfd, 0x12, 0x34, 0x56, 0x78}

// RakNet answers with its size of packets, or with the version it wants.
var RakNet = FirstPacket{"RakNet", [][]byte{raknetOpen(6), raknetOpen(10), raknetOpen(11)}, func(b []byte) bool {
	return (b[0] == 0x06 || b[0] == 0x19) && strings.Contains(string(b), string(raknetMagic))
}}

func raknetOpen(protocol byte) []byte {
	b := append(append([]byte{0x05}, raknetMagic...), protocol)
	return append(b, make([]byte, 1000-len(b))...)
}

// SourceEngine answers a challenge, which the real client asks for as well.
var SourceEngine = FirstPacket{"the Source engine", [][]byte{[]byte("\xff\xff\xff\xffqconnect0x00000000\x00")}, func(b []byte) bool {
	return len(b) > 5 && string(b[:4]) == "\xff\xff\xff\xff" && b[4] == 'A'
}}

// Unreal is the handshake without state that Unreal Engine makes before it
// remembers a player. The server answers with a cookie, or, as Palworld does,
// with a shorter packet that asks for another version of the handshake; both are
// padded with random bits.
var Unreal = FirstPacket{"Unreal Engine", [][]byte{unreal(false, false), unreal(true, false), unreal(true, true)}, func(b []byte) bool { return len(b) >= 12 }}

func unreal(versions, session bool) []byte {
	var bits []bool
	add := func(n int, v uint64) {
		for i := range n {
			bits = append(bits, v>>i&1 == 1)
		}
	}
	if session {
		add(5, 0) // which session and client of this address
	}
	add(2, 1) // a handshake, not a restarted one
	if versions {
		add(8, 3) // oldest and
		add(8, 4) // newest handshake we know
		add(8, 0) // first packet
		add(8, 0) // for the first time
		add(32, 0)
		add(16, 0)
	}
	add(1, 0) // secret
	add(64, 0)
	add(160, 0) // no cookie yet
	add(1, 1)   // the end
	b := make([]byte, (len(bits)+7)/8)
	for i, set := range bits {
		if set {
			b[i/8] |= 1 << (i % 8)
		}
	}
	return b
}

// SatisfactoryState is the question from the documentation that comes with the
// server (DedicatedServerAPIDocs.md, "Lightweight Query API"). The game asks it
// for its list of servers, on the port where players come in.
var SatisfactoryState = FirstPacket{"Satisfactory's lightweight query", [][]byte{{0xd5, 0xf6, 0, 1, 'g', 'a', 'p', 'u', 'r', 'a', '!', '!', 1}}, func(b []byte) bool {
	return len(b) > 21 && b[0] == 0xd5 && b[1] == 0xf6 && b[2] == 1 && string(b[4:12]) == "gapura!!"
}}

// FactorioInfo is what the game asks before it connects. The answer has the
// name of the server, its version and its mods.
var FactorioInfo = FirstPacket{"Factorio's question for the game", [][]byte{{16}}, func(b []byte) bool { return b[0] == 17 }}

// Knock sends the first packet and returns the answer.
func (f FirstPacket) Knock(ctx context.Context, address string) ([]byte, error) {
	var errs []error
	for _, ask := range f.ask {
		ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		b, err := exchange(ctx, address, ask)
		cancel()
		if err == nil && len(b) > 0 && f.is(b) {
			return b, nil
		}
		if err == nil {
			err = fmt.Errorf("a strange answer: %q", b)
		}
		errs = append(errs, err)
	}
	return nil, errors.Join(errs...)
}

// AskSource asks a server on Steam how it is called and how many play, as the
// list of servers does.
func AskSource(ctx context.Context, address string) (string, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "udp", address)
	if err != nil {
		return "", err
	}
	defer c.Close()
	ask := []byte("\xff\xff\xff\xffTSource Engine Query\x00")
	b := make([]byte, 64<<10)
	for {
		c.SetReadDeadline(time.Now().Add(time.Second))
		_, err := c.Write(ask)
		n := 0
		if err == nil {
			n, err = c.Read(b)
		}
		switch {
		case err != nil:
		case n >= 9 && b[4] == 'A': // proves that we are who we say
			ask = append(ask[:25:25], b[5:9]...)
			continue
		case n > 6 && b[4] == 'I':
			f := strings.SplitN(string(b[6:n]), "\x00", 5)
			if len(f) < 5 || len(f[4]) < 4 {
				return "", fmt.Errorf("a strange answer: %q", b[:n])
			}
			return fmt.Sprintf("%q, map %s, %d of %d players", f[0], f[1], f[4][2], f[4][3]), nil
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("no answer: %w", err)
		case <-time.After(100 * time.Millisecond):
		}
	}
}
