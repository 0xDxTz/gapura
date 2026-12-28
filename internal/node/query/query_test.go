package query

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

func check(t *testing.T, kind, addr string, want *api.Players) {
	t.Helper()
	got, err := Players(t.Context(), kind, addr)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestMinecraft(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	body := `{"version":{"name":"1.21"},"players":{"max":20,"online":3,"sample":[{"name":"dxtz"},{"name":"§aVisit our shop"},{"name":"bob\u0000"}]},"description":"hi"}`
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		hello := make([]byte, 256)
		n, _ := c.Read(hello)
		if n < 3 || int(hello[0]) != n-3 || !bytes.HasSuffix(hello[:n], []byte{1, 1, 0}) {
			t.Errorf("bad handshake %x", hello[:n])
		}
		packet := binary.AppendUvarint([]byte{0}, uint64(len(body)))
		packet = append(packet, body...)
		packet = append(binary.AppendUvarint(nil, uint64(len(packet))), packet...)
		for _, b := range packet { // in the smallest pieces
			c.Write([]byte{b})
		}
	}()
	check(t, "minecraft", ln.Addr().String(), &api.Players{Online: 3, Max: 20, Names: []string{"dxtz", "bob"}})
}

// udp answers each datagram with answer(request); nil is a lost packet.
func udp(t *testing.T, answer func(n int, req []byte) []byte) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 2048)
		for i := 0; ; i++ {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if a := answer(i, buf[:n]); a != nil {
				pc.WriteTo(a, from)
			}
		}
	}()
	return pc.LocalAddr().String()
}

func bedrockAnswer(text string) []byte {
	b := append(make([]byte, 17), raknetMagic...)
	b[0] = 0x1c
	b = binary.BigEndian.AppendUint16(b, uint16(len(text)))
	return append(b, text...)
}

const sourceInfo = "\xff\xff\xff\xffI\x11name\x00map\x00folder\x00game\x00\x0a\x00\x05\x10\x02dl"

func TestBedrockSurvivesALostPacket(t *testing.T) {
	addr := udp(t, func(n int, _ []byte) []byte {
		if n == 0 {
			return nil
		}
		return bedrockAnswer(`MCPE;Hi\; there;800;1.21;7;30;123;world`)
	})
	check(t, "bedrock", addr, &api.Players{Online: 7, Max: 30})
}

func TestSourceWithChallenge(t *testing.T) {
	addr := udp(t, func(_ int, req []byte) []byte {
		if !bytes.HasSuffix(req, []byte("\x00abcd")) {
			return []byte("\xff\xff\xff\xffAabcd")
		}
		return []byte(sourceInfo)
	})
	check(t, "source", addr, &api.Players{Online: 3, Max: 16})
}

func TestHostileServersAreBounded(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for i := 0; ; i++ {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			switch i {
			case 0: // claims 2 GB
				c.Write([]byte{0xff, 0xff, 0xff, 0xff, 0x07, 0, 0xff, 0xff, 0xff, 0xff, 0x07})
			case 1: // endless
				go func() { io.Copy(c, zeros{}); c.Close() }()
			} // 2: silent
		}
	}()
	for range 3 {
		start := time.Now()
		if p, err := Players(t.Context(), "minecraft", ln.Addr().String()); err == nil {
			t.Error("accepted", p)
		}
		if d := time.Since(start); d > timeout+time.Second {
			t.Error("took", d)
		}
	}
	loop := udp(t, func(int, []byte) []byte { return []byte("\xff\xff\xff\xffAabcd") })
	if _, err := Players(t.Context(), "source", loop); err == nil {
		t.Error("an endless challenge was accepted")
	}
}

type zeros struct{}

func (zeros) Read(b []byte) (int, error) { clear(b); return len(b), nil }

func FuzzParsers(f *testing.F) {
	f.Add([]byte(sourceInfo))
	f.Add(bedrockAnswer("MCPE;a;1;1;1;2"))
	f.Add([]byte(`{"players":{"online":-5,"max":1e9,"sample":[{"name":"` + strings.Repeat("x", 99) + `"}]}}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		parseSource(b)
		parseBedrock(b)
		if p, err := parseMinecraft(b); err == nil && len(p.Names) > maxNames {
			t.Fatal("too many names")
		}
		varint(bytes.NewReader(b))
	})
}
