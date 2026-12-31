package players

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
	"unicode/utf16"
)

// A client for Luanti: enough of its protocol to log in as a new player, stay
// and talk. It draws nothing, so it confirms what the server sends and forgets
// most of it.
// https://github.com/luanti-org/luanti/blob/master/src/network/networkprotocol.h

const (
	luantiMagic = 0x4f457403

	// Kinds of packets, and of those that steer the connection.
	luantiControl, luantiOriginal, luantiSplit, luantiReliable = 0, 1, 2, 3
	luantiAck, luantiPeer, luantiDisconnect                    = 0, 1, 3

	// To the server …
	luantiInit, luantiInit2, luantiSay, luantiReady, luantiFirstSRP = 0x02, 0x11, 0x32, 0x43, 0x50
	// … and from it.
	luantiHello, luantiAccept, luantiDeny, luantiChat, luantiMove, luantiNodes = 0x02, 0x03, 0x0a, 0x2f, 0x34, 0x3a
)

// LuantiClient is a player.
type LuantiClient struct {
	presence
	Name     string
	Protocol uint16 // the newest one that both sides know, as the server says

	net     net.Conn
	sending sync.Mutex
	peer    uint16
	next    [3]uint16            // number of the next packet on each channel
	open    map[[2]uint16][]byte // sent and not confirmed yet
	seen    map[[2]uint16]bool
	parts   map[[2]uint16][][]byte
	ready   bool
	moved   bool
}

// JoinLuanti logs in with a name the server does not know yet, and returns when
// the server has put the player into the world.
func JoinLuanti(ctx context.Context, address, name string) (*LuantiClient, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp", address)
	if err != nil {
		return nil, err
	}
	c := &LuantiClient{Name: name, net: conn, next: [3]uint16{65500, 65500, 65500}, open: map[[2]uint16][]byte{}, seen: map[[2]uint16]bool{}, parts: map[[2]uint16][][]byte{}}
	go c.play()
	go c.repeat()
	c.send(0, nil) // makes the server give us a number
	err = c.until(ctx, "getting a number", func() bool { return c.peer != 0 })
	if err == nil {
		hello := []byte{luantiInit >> 8, luantiInit, 29, 0, 0}
		hello = binary.BigEndian.AppendUint16(hello, 37) // protocols from here
		hello = binary.BigEndian.AppendUint16(hello, 1000)
		c.send(1, append(hello, short(name)...))
		err = c.until(ctx, "standing in the world", func() bool { return c.ready && c.moved })
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func short(s string) []byte { return append(binary.BigEndian.AppendUint16(nil, uint16(len(s))), s...) }

func (c *LuantiClient) play() {
	b := make([]byte, 64<<10)
	for c.Err() == nil {
		n, err := c.net.Read(b)
		if errors.Is(err, net.ErrClosed) {
			c.update(func() { c.ended = err })
			return
		}
		if err != nil || n < 8 || binary.BigEndian.Uint32(b) != luantiMagic {
			continue // a refused packet is not the end while the server starts
		}
		c.update(func() {
			if err := c.handle(uint16(b[6]), bytes.Clone(b[7:n])); err != nil {
				c.ended = err
			}
		})
	}
}

func (c *LuantiClient) handle(channel uint16, b []byte) error {
	if len(b) < 2 || channel > 2 {
		return nil
	}
	switch b[0] {
	case luantiReliable:
		if len(b) < 4 {
			return nil
		}
		key := [2]uint16{channel, binary.BigEndian.Uint16(b[1:])}
		c.write(byte(channel), []byte{luantiControl, luantiAck, b[1], b[2]})
		if c.seen[key] {
			return nil
		}
		c.seen[key] = true
		delete(c.seen, [2]uint16{channel, key[1] - 20000}) // the numbers start over
		return c.handle(channel, b[3:])
	case luantiControl:
		switch b[1] {
		case luantiAck:
			if len(b) >= 4 {
				c.sending.Lock()
				delete(c.open, [2]uint16{channel, binary.BigEndian.Uint16(b[2:])})
				c.sending.Unlock()
			}
		case luantiPeer:
			if len(b) >= 4 {
				c.sending.Lock()
				c.peer = binary.BigEndian.Uint16(b[2:])
				c.sending.Unlock()
			}
		case luantiDisconnect:
			return errors.New("the server hung up")
		}
	case luantiSplit:
		if len(b) < 7 {
			return nil
		}
		key := [2]uint16{channel, binary.BigEndian.Uint16(b[1:])}
		count, i := int(binary.BigEndian.Uint16(b[3:])), int(binary.BigEndian.Uint16(b[5:]))
		if c.parts[key] == nil {
			c.parts[key] = make([][]byte, count)
		}
		if i >= len(c.parts[key]) {
			return nil
		}
		c.parts[key][i] = b[7:]
		for _, p := range c.parts[key] {
			if p == nil {
				return nil
			}
		}
		whole := bytes.Join(c.parts[key], nil)
		delete(c.parts, key)
		return c.command(whole)
	case luantiOriginal:
		return c.command(b[1:])
	}
	return nil
}

func (c *LuantiClient) command(b []byte) error {
	if len(b) < 2 {
		return nil
	}
	kind, b := binary.BigEndian.Uint16(b), b[2:]
	switch kind {
	case luantiHello:
		if len(b) < 9 {
			return errors.New("a hello that is too short")
		}
		c.Protocol = binary.BigEndian.Uint16(b[3:])
		if ways := binary.BigEndian.Uint32(b[5:]); ways&4 == 0 { // "first SRP"
			return fmt.Errorf("the name is taken, or new players may not come (%d)", ways)
		}
		// With an empty password the server does not look at salt and verifier.
		c.send(1, append(append([]byte{0, luantiFirstSRP}, short("salt")...), append(short("verifier"), 1)...))
	case luantiAccept:
		c.send(1, append([]byte{0, luantiInit2}, short("")...))
	case luantiDeny:
		return fmt.Errorf("turned away: %q", b)
	case luantiNodes: // the last thing that a client has to have before it can start
		c.ready = true
		c.send(1, append([]byte{0, luantiReady, 5, 0, 0, 0}, append(short("Gapura test"), 0, 1)...))
	case luantiMove:
		c.moved = true
	case luantiChat:
		var text []uint16
		for i := 2; i+1 < len(b); i += 2 {
			text = append(text, binary.BigEndian.Uint16(b[i:]))
		}
		c.heard = append(c.heard, string(utf16.Decode(text)))
	}
	return nil
}

// repeat sends again what was not confirmed, and shows that we are there.
func (c *LuantiClient) repeat() {
	for i := 0; c.Err() == nil; i++ {
		time.Sleep(500 * time.Millisecond)
		c.sending.Lock()
		for key, b := range c.open {
			c.writeLocked(byte(key[0]), b)
		}
		c.sending.Unlock()
		if i%4 == 0 {
			c.write(0, []byte{luantiControl, 2}) // ping
		}
	}
}

// Say writes in the chat.
func (c *LuantiClient) Say(message string) error {
	text := utf16.Encode([]rune(message))
	b := binary.BigEndian.AppendUint16([]byte{0, luantiSay}, uint16(len(text)))
	for _, u := range text {
		b = binary.BigEndian.AppendUint16(b, u)
	}
	c.send(1, b)
	return nil
}

// Close leaves the game.
func (c *LuantiClient) Close() error {
	c.write(0, []byte{luantiControl, luantiDisconnect})
	return c.net.Close()
}

// send makes sure that a command arrives.
func (c *LuantiClient) send(channel byte, command []byte) {
	c.sending.Lock()
	defer c.sending.Unlock()
	seq := c.next[channel]
	c.next[channel]++
	b := binary.BigEndian.AppendUint16([]byte{luantiReliable}, seq)
	b = append(append(b, luantiOriginal), command...)
	c.open[[2]uint16{uint16(channel), seq}] = b
	c.writeLocked(channel, b)
}

func (c *LuantiClient) write(channel byte, b []byte) {
	c.sending.Lock()
	defer c.sending.Unlock()
	c.writeLocked(channel, b)
}

func (c *LuantiClient) writeLocked(channel byte, b []byte) {
	head := binary.BigEndian.AppendUint32(nil, luantiMagic)
	head = binary.BigEndian.AppendUint16(head, c.peer)
	c.net.Write(append(append(head, channel), b...))
}
