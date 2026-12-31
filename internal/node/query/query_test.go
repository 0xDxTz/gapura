package query

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
)

// portOf turns a listener's address into what New takes.
func portOf(t *testing.T, a net.Addr) int {
	t.Helper()
	_, p, err := net.SplitHostPort(a.String())
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(p)
	return port
}

func players(t *testing.T, kind string, port int) (*api.Players, error) {
	t.Helper()
	q, err := New(kind, port)
	if err != nil {
		t.Fatal(err)
	}
	return q.Players(t.Context())
}

func check(t *testing.T, kind string, port int, want *api.Players) {
	t.Helper()
	got, err := players(t, kind, port)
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
	check(t, "minecraft", portOf(t, ln.Addr()), &api.Players{Online: 3, Max: 20, Names: []string{"dxtz", "bob"}, Version: "1.21"})
}

// udp answers each datagram with answer(request); nil is a lost packet.
func udp(t *testing.T, answer func(n int, req []byte) []byte) int {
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
	return portOf(t, pc.LocalAddr())
}

func bedrockAnswer(text string) []byte {
	b := append(make([]byte, 17), raknetMagic...)
	b[0] = 0x1c
	b = binary.BigEndian.AppendUint16(b, uint16(len(text)))
	return append(b, text...)
}

const sourceInfo = "\xff\xff\xff\xffI\x11name\x00map\x00folder\x00game\x00\x0a\x00\x05\x10\x02dl\x00\x011.40.4.1/14041\x00"

func TestBedrockSurvivesALostPacket(t *testing.T) {
	addr := udp(t, func(n int, _ []byte) []byte {
		if n == 0 {
			return nil
		}
		return bedrockAnswer(`MCPE;Hi\; there;800;1.21;7;30;123;world`)
	})
	check(t, "bedrock", addr, &api.Players{Online: 7, Max: 30, Version: "1.21"})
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

// Garry's Mod: silent on loopback, answers on the machine's own address.
func TestSourceSilentOnLoopback(t *testing.T) {
	own, err := ownAddress()
	if err != nil {
		t.Skip(err)
	}
	pc, err := net.ListenPacket("udp4", net.JoinHostPort(own, "0"))
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 1500)
		for {
			_, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			pc.WriteTo([]byte(sourceInfo), from)
		}
	}()
	q, err := New("source", portOf(t, pc.LocalAddr()))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := q.Players(t.Context()); err != nil || got.Online != 3 {
			t.Fatalf("got %+v, %v", got, err)
		}
		if q.worked == nil || q.worked.host == nil {
			t.Fatal("does not remember which address answered")
		}
	}
}

// bedrockServer listens on one port with both protocols, like the real server, and
// counts what it is asked.
type bedrockServer struct {
	port        int
	gets, pings atomic.Int32
}

func startBedrock(t *testing.T, join http.HandlerFunc, ping bool) *bedrockServer {
	t.Helper()
	b := &bedrockServer{}
	for range 20 { // the UDP port may not be free for TCP
		pc, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ln, err := net.Listen("tcp", pc.LocalAddr().String())
		if err != nil {
			pc.Close()
			continue
		}
		b.port = portOf(t, ln.Addr())
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b.gets.Add(1)
			if r.Method != "GET" || r.URL.Path != "/v1/join" {
				t.Errorf("asked %s %s", r.Method, r.URL)
			}
			join(w, r)
		})}
		go srv.Serve(ln)
		t.Cleanup(func() { srv.Close(); pc.Close() })
		go func() {
			buf := make([]byte, 100)
			for {
				_, from, err := pc.ReadFrom(buf)
				if err != nil {
					return
				}
				if b.pings.Add(1); ping {
					pc.WriteTo(bedrockAnswer("MCPE;x;1;1;4;40"), from)
				}
			}
		}()
		return b
	}
	t.Fatal("no free port")
	return nil
}

func TestBedrockRemembersWhatWorked(t *testing.T) {
	var broken atomic.Bool
	b := startBedrock(t, func(w http.ResponseWriter, _ *http.Request) {
		if broken.Load() {
			http.NotFound(w, nil)
			return
		}
		io.WriteString(w, `{"players":2,"maxPlayers":10,"motd":"hi","transports":[{"x":1}]}`)
	}, true)
	q, _ := New("bedrock", b.port)
	ask := func(want api.Players) {
		t.Helper()
		if p, err := q.Players(t.Context()); err != nil || !reflect.DeepEqual(*p, want) {
			t.Fatal(p, err)
		}
	}
	for range 3 {
		ask(api.Players{Online: 2, Max: 10})
	}
	if b.gets.Load() != 3 || b.pings.Load() != 0 {
		t.Errorf("%d gets and %d pings", b.gets.Load(), b.pings.Load())
	}
	broken.Store(true)
	if _, err := q.Players(t.Context()); err == nil || b.pings.Load() != 0 {
		t.Error("one failure asks nothing else", err)
	}
	for range 3 { // the next one looks again, then stays with the ping
		ask(api.Players{Online: 4, Max: 40, Version: "1"})
	}
	if b.gets.Load() != 5 || b.pings.Load() != 3 {
		t.Errorf("%d gets and %d pings", b.gets.Load(), b.pings.Load())
	}
}

// As 1.26.71 answers. With enable-lan-visibility=false it says 200 and nothing
// else, and its game port does not answer a ping either.
func TestBedrockToday(t *testing.T) {
	const answer = `{"name":"Dedicated Server","protocol":2259,"version":"1.26.71","level":"w","players":0,"maxPlayers":10,"gameType":0}`
	b := startBedrock(t, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, answer) }, false)
	check(t, "bedrock", b.port, &api.Players{Max: 10, Version: "1.26.71"})
	hidden := startBedrock(t, func(http.ResponseWriter, *http.Request) {}, false)
	if p, err := players(t, "bedrock", hidden.port); err == nil {
		t.Error("made up", p)
	}
}

func TestBedrockIgnoresHostileHTTP(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		elsewhere.Add(1)
		io.WriteString(w, `{"players":9,"maxPlayers":9}`)
	}))
	defer other.Close()
	raw := func(answer string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			c, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				io.WriteString(c, answer)
				c.Close()
			}
		}
	}
	for name, join := range map[string]http.HandlerFunc{
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/v1/join", http.StatusFound)
		},
		"not json":  func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "<html>") },
		"no fields": func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"players":3}`) },
		"wrong types": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"players":"3","maxPlayers":1e99}`)
		},
		"garbage":        raw("\x00\xff\x00\xff\n\n"),
		"endless header": raw("HTTP/1.1 200 OK\r\nX: " + strings.Repeat("a", 4<<20)),
		"huge body":      raw("HTTP/1.1 200 OK\r\n\r\n" + strings.Repeat(" ", 4<<20) + `{"players":3,"maxPlayers":3}`),
		"lying length":   raw("HTTP/1.1 200 OK\r\nContent-Length: 99999999999\r\n\r\n" + `{"players":3,"maxPlayers":3}`),
	} {
		b := startBedrock(t, join, true)
		p, err := players(t, "bedrock", b.port)
		if err != nil || p.Online != 4 { // the ping still tells
			t.Errorf("%s: %v %v", name, p, err)
		}
	}
	if elsewhere.Load() != 0 {
		t.Error("a redirect was followed")
	}

	silent := startBedrock(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }, false)
	begin := time.Now()
	if p, err := players(t, "bedrock", silent.port); err == nil {
		t.Error("answered", p)
	}
	if d := time.Since(begin); d > 2*timeout+time.Second {
		t.Error("took", d)
	}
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
		if p, err := players(t, "minecraft", portOf(t, ln.Addr())); err == nil {
			t.Error("accepted", p)
		}
		if d := time.Since(start); d > timeout+time.Second {
			t.Error("took", d)
		}
	}
	loop := udp(t, func(int, []byte) []byte { return []byte("\xff\xff\xff\xffAabcd") })
	if _, err := players(t, "source", loop); err == nil {
		t.Error("an endless challenge was accepted")
	}
}

type zeros struct{}

func (zeros) Read(b []byte) (int, error) { clear(b); return len(b), nil }

func TestParseStatus(t *testing.T) {
	got, err := parseStatus([]byte(`{"version":{"name":"Paper 1.21.8","protocol":772},"players":{"max":20,"online":0},
		"description":{"text":"","extra":[{"text":"§6Our "},"world\nsecond line"]},"favicon":"data:image/png;base64,AAAA"}`))
	want := Status{Version: "Paper 1.21.8", Protocol: 772, Max: 20, MOTD: "§6Our world", Icon: "data:image/png;base64,AAAA"}
	if err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	got, _ = parseStatus([]byte(`{"version":{"name":"x","protocol":47},"description":"plain","favicon":"http://evil/x.png"}`))
	if got.MOTD != "plain" || got.Icon != "" {
		t.Errorf("got %+v", got)
	}
}

func FuzzParsers(f *testing.F) {
	f.Add([]byte(sourceInfo))
	f.Add(bedrockAnswer("MCPE;a;1;1;1;2"))
	f.Add([]byte(`{"players":{"online":-5,"max":1e9,"sample":[{"name":"` + strings.Repeat("x", 99) + `"}]}}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		parseSource(b)
		parseBedrock(b)
		parseJoin(b)
		if p, err := parseMinecraft(b); err == nil && len(p.Names) > maxNames {
			t.Fatal("too many names")
		}
		if st, err := parseStatus(b); err == nil && (len(st.Icon) > maxIcon || len([]rune(st.MOTD)) > maxMOTD) {
			t.Fatal("too much")
		}
		ReadVarint(bytes.NewReader(b))
	})
}

func TestGameVersion(t *testing.T) {
	for in, want := range map[string]string{"1.21.8": "1.21.8", "Paper 1.21.8": "1.21.8", "Velocity 1.7.2-1.21.8": "1.7.2-1.21.8", "24w14a": "24w14a",
		"v0.12.1": "0.12.1", "§4Under maintenance": "", "Requires MC 1.8 / 1.21": "", "": "", "1.2\x00<b>": "", "1" + strings.Repeat("0", 60): ""} {
		if got := GameVersion(in); got != want {
			t.Errorf("%q gave %q, want %q", in, got, want)
		}
	}
}
