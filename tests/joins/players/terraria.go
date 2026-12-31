package players

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// A client for Terraria, as far as a server can tell. The layout of the packets
// is that of 1.4.5, as the source of TShock has it.

// Kinds of packets; the game itself gives them no names.
const (
	terrariaHello       = 1
	terrariaKick        = 2
	terrariaWelcome     = 3
	terrariaPlayer      = 4
	terrariaAskWorld    = 6
	terrariaWorld       = 7
	terrariaAskSection  = 8
	terrariaSpawn       = 12
	terrariaLife        = 16
	terrariaAskPassword = 37
	terrariaPassword    = 38
	terrariaMana        = 42
	terrariaMaySpawn    = 49
	terrariaID          = 68
	terrariaModule      = 82
	terrariaIn          = 129
)

// TerrariaClient is a player.
type TerrariaClient struct {
	presence
	Name    string
	Release int // the number of the version the server accepted

	net     net.Conn
	in      *bufio.Reader
	slot    byte
	writing sync.Mutex
}

var errRelease = errors.New("the server has another version")

// JoinTerraria logs in and returns when the player stands in the world.
//
// The game has a number for each release that no question tells, so this tries
// them, the newest first.
func JoinTerraria(ctx context.Context, address, name, password string) (*TerrariaClient, error) {
	if last := lastRelease.Load(); last != 0 {
		return joinTerraria(ctx, address, name, password, int(last))
	}
	for release := 420; release >= 270; release-- {
		c, err := joinTerraria(ctx, address, name, password, release)
		if !errors.Is(err, errRelease) {
			return c, err
		}
	}
	return nil, errRelease
}

// lastRelease is the one that was right the last time; one run of the tests
// meets one version.
var lastRelease atomic.Int32

func joinTerraria(ctx context.Context, address, name, password string, release int) (*TerrariaClient, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	c := &TerrariaClient{Name: name, Release: release, net: conn, in: bufio.NewReader(conn)}
	stop := context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })
	err = c.login(password)
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	go c.play()
	return c, nil
}

func (c *TerrariaClient) login(password string) error {
	if err := c.send(terrariaHello, text(fmt.Sprint("Terraria", c.Release))); err != nil {
		return err
	}
	welcome := false
	for {
		kind, body, err := c.read()
		if err != nil && !welcome {
			return fmt.Errorf("%w: %w", errRelease, err) // it hangs up faster than it explains
		}
		if err != nil {
			return fmt.Errorf("login: %w", err)
		}
		switch kind {
		case terrariaKick:
			if !welcome && strings.Contains(string(body.b), "LegacyMultiplayer.4") {
				return errRelease
			}
			return fmt.Errorf("turned away: %q", body.b)
		case terrariaAskPassword:
			welcome = true
			err = c.send(terrariaPassword, text(password))
		case terrariaWelcome:
			welcome = true
			lastRelease.Store(int32(c.Release))
			c.slot, _ = body.ReadByte()
			player := []byte{c.slot, 0, 0, 0, 0, 0, 0, 0} // skin, voice, pitch, hair
			player = append(player, text(c.Name)...)
			player = append(player, make([]byte, 1+2+1+7*3+3)...) // dyes, colours and what was achieved
			for _, p := range []struct {
				kind byte
				body []byte
			}{
				{terrariaPlayer, player},
				{terrariaID, text("6d1f1c3e-0000-4000-8000-00000000000" + fmt.Sprint(c.slot%10))},
				{terrariaLife, []byte{c.slot, 100, 0, 100, 0}},
				{terrariaMana, []byte{c.slot, 20, 0, 20, 0}},
				{terrariaAskWorld, nil},
			} {
				if err == nil {
					err = c.send(p.kind, p.body)
				}
			}
		case terrariaWorld:
			// Where we want to stand: the spawn of the world. The team is none.
			err = c.send(terrariaAskSection, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0})
		case terrariaMaySpawn:
			spawn := []byte{c.slot, 0xff, 0xff, 0xff, 0xff}
			spawn = append(spawn, make([]byte, 4+2+2+1)...) // no waiting, no deaths, no team
			err = c.send(terrariaSpawn, append(spawn, 1))   // coming into the world
		case terrariaIn:
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (c *TerrariaClient) play() {
	for {
		kind, body, err := c.read()
		if err == nil && kind == terrariaKick {
			err = fmt.Errorf("thrown out: %q", body.b)
		}
		c.update(func() {
			if kind == terrariaModule {
				c.heard = append(c.heard, string(body.b))
			}
			c.ended = err
		})
		if err != nil {
			return
		}
	}
}

// Say writes in the chat.
func (c *TerrariaClient) Say(message string) error {
	return c.send(terrariaModule, append(append([]byte{1, 0}, text("Say")...), text(message)...))
}

// Close leaves the game.
func (c *TerrariaClient) Close() error { return c.net.Close() }

func (c *TerrariaClient) send(kind byte, body []byte) error {
	b := binary.LittleEndian.AppendUint16(nil, uint16(3+len(body)))
	c.writing.Lock()
	defer c.writing.Unlock()
	_, err := c.net.Write(append(append(b, kind), body...))
	return err
}

func (c *TerrariaClient) read() (byte, *reader, error) {
	var head [3]byte
	if _, err := io.ReadFull(c.in, head[:]); err != nil {
		return 0, nil, err
	}
	n := int(binary.LittleEndian.Uint16(head[:]))
	if n < 3 {
		return 0, nil, fmt.Errorf("a packet of %d bytes", n)
	}
	b := make([]byte, n-3)
	_, err := io.ReadFull(c.in, b)
	return head[2], &reader{b: bytes.Clone(b)}, err
}
