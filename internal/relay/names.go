package relay

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"time"
	"unicode/utf8"
)

// A relay with a domain gives names instead of only numbers: every home is
// <home>.<domain>, and every Minecraft: Java Edition server
// <server>.<home>.<domain> on the one port that Java clients try by themselves.
// That works because the client says in its first packet which name it was
// given. DNS needs a single record for all of them: *.<domain>.

const (
	helloTime = 5 * time.Second
	// Clients with Forge and proxies that forward players put more than a name
	// into the field, up to a few kilobytes.
	maxHello = 8 << 10
)

var errHello = errors.New("not a Minecraft client")

// readHello reads the first packet of a Java client and returns the host name
// in it, together with all bytes that were read, for the game.
func readHello(c net.Conn) (host string, head []byte, err error) {
	c.SetReadDeadline(time.Now().Add(helloTime)) //nolint:errcheck
	defer c.SetReadDeadline(time.Time{})         //nolint:errcheck
	var seen bytes.Buffer
	r := bufio.NewReaderSize(io.TeeReader(io.LimitReader(c, maxHello+5), &seen), 512)
	size, err := binary.ReadUvarint(r)
	if err != nil || size < 7 || size > maxHello {
		return "", nil, errHello
	}
	packet := make([]byte, size)
	if _, err := io.ReadFull(r, packet); err != nil {
		return "", nil, errHello
	}
	host, err = helloHost(packet)
	return host, seen.Bytes(), err
}

// helloHost parses id 0, protocol version, host as typed, port, what comes next.
func helloHost(p []byte) (string, error) {
	r := bytes.NewReader(p)
	id, err := binary.ReadUvarint(r)
	if err != nil || id != 0 {
		return "", errHello
	}
	if _, err := binary.ReadUvarint(r); err != nil {
		return "", errHello
	}
	n, err := binary.ReadUvarint(r)
	if err != nil || n > uint64(r.Len()) || r.Len()-int(n) < 3 {
		return "", errHello
	}
	name := make([]byte, n)
	io.ReadFull(r, name) //nolint:errcheck // that much is there
	if !utf8.Valid(name) {
		return "", errHello
	}
	host, _, _ := strings.Cut(string(name), "\x00") // Forge and proxies add their own behind it
	return strings.ToLower(strings.TrimSuffix(host, ".")), nil
}

// JavaHello is what a client sends to ask how a server looks in the list.
func JavaHello(host string, port int) []byte {
	b := binary.AppendUvarint(nil, 0)
	b = append(b, 0xff, 0xff, 0xff, 0xff, 0x0f) // protocol -1: only asking
	b = append(binary.AppendUvarint(b, uint64(len(host))), host...)
	b = append(binary.BigEndian.AppendUint16(b, uint16(port)), 1)
	return append(append(binary.AppendUvarint(nil, uint64(len(b))), b...), 1, 0)
}

// Label makes one part of a host name out of a name that a person chose, or ""
// when nothing is left of it.
func Label(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
		if b.Len() >= 40 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// ---------- the shared port ----------

// serveJava takes players of all Java servers and finds out who they want.
func (e *Exit) serveJava(ctx context.Context, ln net.Listener) {
	defer context.AfterFunc(ctx, func() { ln.Close() })()
	waiting := make(chan struct{}, 256) // who has not said a name yet
	for {
		c, err := ln.Accept()
		if ctx.Err() != nil {
			if err == nil {
				c.Close()
			}
			return
		}
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		from := addrOf(c.RemoteAddr())
		select {
		case waiting <- struct{}{}:
		default:
			reset(c)
			continue
		}
		if !e.door.enter(from.Addr(), e.o.Limits.PerIP, time.Now()) {
			<-waiting
			reset(c)
			continue
		}
		go func() {
			host, head, err := readHello(c)
			<-waiting
			e.door.leave(from.Addr()) // counted again with the link, which has limits of its own
			var p *public
			if err == nil {
				p = e.named(host)
			}
			if p == nil {
				reset(c)
				return
			}
			defer p.wg.Done()
			p.link.pass(p, c, from, head)
		}()
	}
}

// named finds the offer behind a name. Its wg counts the caller, who has to
// call Done.
func (e *Exit) named(host string) *public {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.names[host]
	if p != nil {
		p.wg.Add(1)
	}
	return p
}

// takeName gives an offer a name that no other has, and returns it.
func (e *Exit) takeName(p *public, home string) string {
	base := Label(p.offer.Name)
	if base == "" {
		base = "server"
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := 1; ; i++ {
		label := base
		if i > 1 {
			label += "-" + itoa(i)
		}
		host := label + "." + home
		if e.names[host] == nil {
			e.names[host] = p
			return host
		}
	}
}

func (e *Exit) dropName(host string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.names, host)
}
