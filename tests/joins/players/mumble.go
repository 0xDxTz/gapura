package players

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// A client for Mumble that is seen and can write, but has no voice: that is
// UDP with encryption of its own. PingMumble at least shows that UDP arrives.
// https://mumble-protocol.readthedocs.io

const (
	mumbleVersion  = 0
	mumbleLogin    = 2
	mumblePing     = 3
	mumbleReject   = 4
	mumbleReady    = 5
	mumbleText     = 11
	mumbleProtocol = 1<<16 | 5<<8
)

// MumbleClient is somebody in the root channel.
type MumbleClient struct {
	presence
	Name string

	net     net.Conn
	writing sync.Mutex
}

// PingMumble asks over UDP how many are on, as the server list does.
func PingMumble(ctx context.Context, address string) (users, slots int, err error) {
	ask := append(make([]byte, 4), "gapura!!"...)
	b, err := exchange(ctx, address, ask)
	if err != nil {
		return 0, 0, err
	}
	if len(b) < 24 || string(b[4:12]) != "gapura!!" {
		return 0, 0, fmt.Errorf("a strange answer: %q", b)
	}
	return int(binary.BigEndian.Uint32(b[12:])), int(binary.BigEndian.Uint32(b[16:])), nil
}

// exchange sends a packet until something comes back.
func exchange(ctx context.Context, address string, ask []byte) ([]byte, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "udp", address)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	b := make([]byte, 64<<10)
	for {
		if _, err = c.Write(ask); err == nil {
			c.SetReadDeadline(time.Now().Add(time.Second))
			var n int
			if n, err = c.Read(b); err == nil {
				return b[:n], nil
			}
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("no answer: %w", err)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// JoinMumble connects and returns when the server says that we are in.
func JoinMumble(ctx context.Context, address, name, password string) (*MumbleClient, error) {
	// The server makes its own certificate, which a person confirms once.
	d := tls.Dialer{Config: &tls.Config{InsecureSkipVerify: true}}
	conn, err := d.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	c := &MumbleClient{Name: name, net: conn}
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

func (c *MumbleClient) login(password string) error {
	if err := c.send(mumbleVersion, append(field(1, mumbleProtocol), bytesField(2, "Gapura test")...)); err != nil {
		return err
	}
	login := bytesField(1, c.Name)
	if password != "" {
		login = append(login, bytesField(2, password)...)
	}
	if err := c.send(mumbleLogin, append(login, field(5, 1)...)); err != nil {
		return err
	}
	for {
		kind, body, err := c.read()
		switch {
		case err != nil:
			return fmt.Errorf("login: %w", err)
		case kind == mumbleReject:
			return fmt.Errorf("turned away: %q", body)
		case kind == mumbleReady:
			return nil
		}
	}
}

func (c *MumbleClient) play() {
	go func() {
		for c.Err() == nil {
			c.send(mumblePing, nil)
			time.Sleep(10 * time.Second)
		}
	}()
	for {
		kind, body, err := c.read()
		c.update(func() {
			if kind == mumbleText {
				c.heard = append(c.heard, string(body))
			}
			c.ended = err
		})
		if err != nil {
			return
		}
	}
}

// Say writes to everybody in the root channel.
func (c *MumbleClient) Say(message string) error {
	return c.send(mumbleText, append(field(3, 0), bytesField(5, message)...))
}

// Close leaves.
func (c *MumbleClient) Close() error { return c.net.Close() }

func (c *MumbleClient) send(kind uint16, body []byte) error {
	b := binary.BigEndian.AppendUint16(nil, kind)
	b = binary.BigEndian.AppendUint32(b, uint32(len(body)))
	c.writing.Lock()
	defer c.writing.Unlock()
	_, err := c.net.Write(append(b, body...))
	return err
}

func (c *MumbleClient) read() (uint16, []byte, error) {
	var head [6]byte
	if _, err := io.ReadFull(c.net, head[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(head[2:])
	if n > 8<<20 {
		return 0, nil, errors.New("a message that is too long")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(c.net, b)
	return binary.BigEndian.Uint16(head[:]), b, err
}

// Fields of protocol buffers: a number, and something with a length.
func field(number, value int) []byte {
	return append(varint(number<<3), varint(value)...)
}

func bytesField(number int, value string) []byte {
	return append(varint(number<<3|2), text(value)...)
}
