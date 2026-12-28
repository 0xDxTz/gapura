package sleep

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/node/query"
)

func testConfig() Config {
	return Config{Name: "Our world", Takes: 33 * time.Second,
		Status: Status{Version: "Paper 1.21.8", Protocol: 772, Max: 20, MOTD: "§6Our world", Icon: "data:image/png;base64,AAAA"}}
}

// listen starts a listener on a free port and collects who joined.
func listen(t *testing.T, conf Config) (*Listener, chan Visitor) {
	t.Helper()
	free, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	conf.Port = free.Addr().(*net.TCPAddr).Port
	free.Close()
	joined := make(chan Visitor, 10)
	l := Listen(t.Context(), conf, func(name string) bool { return name != "Stranger" }, func(v Visitor) { joined <- v }, func(err error) { t.Error(err) })
	t.Cleanup(l.Close)
	return l, joined
}

func dial(t *testing.T, l *Listener) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", l.conf.Port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(10 * time.Second))
	return c
}

func handshake(protocol int32, host string, next byte) []byte {
	b := binary.AppendUvarint(nil, uint64(uint32(protocol)))
	b = appendString(b, host)
	return build(0, append(b, 0x63, 0xdd, next))
}

func login(name string, after ...byte) []byte {
	return build(0, append(appendString(nil, name), after...))
}

var uuid = make([]byte, 16)

func modernJoin(name string) []byte {
	return append(handshake(772, "play.example.com", toLogin), login(name, uuid...)...)
}

// refusal reads the login refusal.
func refusal(t *testing.T, c net.Conn) string {
	t.Helper()
	p, err := packet(bufio.NewReader(c), 4096)
	if err != nil {
		return ""
	}
	text, rest, err := takeString(p[1:], 4096)
	var reason struct{ Text string }
	if p[0] != 0 || err != nil || len(rest) != 0 || json.Unmarshal([]byte(text), &reason) != nil {
		t.Fatalf("bad refusal %q", p)
	}
	return reason.Text
}

func none(t *testing.T, joined chan Visitor) {
	t.Helper()
	select {
	case v := <-joined:
		t.Errorf("woken by %+v", v)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestPingShowsTheServerAndWakesNobody(t *testing.T) {
	l, joined := listen(t, testConfig())
	got, err := query.JavaStatus(t.Context(), l.conf.Port) // our own client, as for a real server
	if want := l.conf.Status; err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}

	c := dial(t, l)
	c.Write(handshake(772, "x", toStatus))
	c.Write([]byte{1, 0})
	r := bufio.NewReader(c)
	p, err := packet(r, 1<<20)
	if err != nil || !strings.Contains(string(p), `Our world\n§7Asleep. Join to wake it up.`) {
		t.Errorf("status %q, %v", p, err)
	}
	c.Write(build(1, []byte("12345678")))
	if p, err := packet(r, 100); err != nil || string(p) != "\x0112345678" {
		t.Errorf("echo %q, %v", p, err)
	}
	none(t, joined)
}

func TestLoginWakesOnce(t *testing.T) {
	l, joined := listen(t, testConfig())
	for i := range 2 {
		c := dial(t, l)
		c.Write(modernJoin(fmt.Sprint("dxtz", i)))
		if got, want := refusal(t, c), "Our world was asleep and is starting now. Please join again in about 40 seconds."; got != want {
			t.Errorf("got %q", got)
		}
		c.Close()
	}
	select {
	case v := <-joined:
		// Either may be named: the answer goes out before the wake-up call.
		if v.Name != "dxtz0" && v.Name != "dxtz1" || v.Addr.String() != "127.0.0.1" {
			t.Errorf("woken by %+v", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nobody woke it")
	}
	none(t, joined)
}

func TestLoginsOfAllVersions(t *testing.T) {
	key := append([]byte{1}, bytes.Repeat([]byte{7}, 800)...)
	id := append([]byte{1}, uuid...)
	for name, tc := range map[string]struct {
		protocol int32
		after    []byte
		ok       bool
	}{
		"1.8":              {47, nil, true},
		"1.18.2":           {758, nil, true},
		"1.18.2 and more":  {758, uuid, false},
		"1.19 no key":      {759, []byte{0}, true},
		"1.19.2 with key":  {760, append(key, id...), true},
		"1.20.1 with id":   {763, id, true},
		"1.20.1 no id":     {763, []byte{0}, true},
		"1.20.1 broken id": {763, id[:5], false},
		"1.20.2":           {764, uuid, true},
		"1.21 without id":  {767, nil, false},
		"snapshot":         {snapshotBit | 200, uuid, true},
		"no version":       {-1, uuid, false},
	} {
		_, err := parseLogin(login("dxtz", tc.after...)[varintLen(login("dxtz", tc.after...)):], int(tc.protocol))
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func varintLen(p []byte) int { _, n := binary.Uvarint(p); return n }

// None of these may wake the server or get it to do much.
func TestScannersWakeNobody(t *testing.T) {
	l, joined := listen(t, testConfig())
	for name, bytes := range map[string][]byte{
		"nothing":            {},
		"http":               []byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"),
		"tls":                {0x16, 3, 1, 2, 0, 1, 0, 1, 0xfc, 3, 3},
		"legacy ping":        {0xfe, 1, 0xfa},
		"login without name": append(handshake(772, "x", toLogin), login("", uuid...)...),
		"login only":         handshake(772, "x", toLogin),
		"half a login":       append(handshake(772, "x", toLogin), login("dxtz", uuid...)[:9]...),
		"name too long":      append(handshake(772, "x", toLogin), login(strings.Repeat("a", 17), uuid...)...),
		"odd name":           append(handshake(772, "x", toLogin), login("a\nb", uuid...)...),
		"wrong state":        append(handshake(772, "x", 9), login("dxtz", uuid...)...),
		"huge packet":        {0xff, 0xff, 0xff, 0xff, 0x07, 0},
		"endless varint":     {0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
		"negative string":    {8, 0, 1, 0xff, 0xff, 0xff, 0xff, 0x0f, 1},
		"status then login":  append(handshake(772, "x", toStatus), login("dxtz", uuid...)...),
		"ping flood":         append(append(handshake(772, "x", toStatus), 1, 0), modernJoin("dxtz")...),
		"bad proxy header":   append([]byte("PROXY "+strings.Repeat("x", 300)+"\r\n"), modernJoin("dxtz")...),
	} {
		c := dial(t, l)
		c.Write(bytes)
		c.(*net.TCPConn).CloseWrite()
		if b, _ := io.ReadAll(c); strings.Contains(string(b), "starting") {
			t.Errorf("%s was taken for a player", name)
		}
		c.Close()
	}
	none(t, joined)
}

func TestPlayersBehindProxies(t *testing.T) {
	v2 := append([]byte("\r\n\r\n\x00\r\nQUIT\n\x21\x11\x00\x0c"), make([]byte, 12)...)
	for name, prefix := range map[string][]byte{
		"PROXY v1": []byte("PROXY TCP4 203.0.113.7 10.0.0.1 5000 25565\r\n"),
		"PROXY v2": v2,
	} {
		l, joined := listen(t, testConfig())
		dial(t, l).Write(append(bytes.Clone(prefix), modernJoin("dxtz")...))
		if v := <-joined; v.Name != "dxtz" {
			t.Errorf("%s: %+v", name, v)
		}
	}
	// BungeeCord's old way: address, id and skin in the host name.
	l, joined := listen(t, testConfig())
	host := "play.example.com\x00203.0.113.7\x00id\x00" + strings.Repeat("texture", 700)
	dial(t, l).Write(append(handshake(47, host, toLogin), login("dxtz")...))
	if v := <-joined; v.Name != "dxtz" {
		t.Error(v)
	}
}

func TestBusyAndDoubt(t *testing.T) {
	conf := testConfig()
	conf.Doubt = "127.0.0.1"
	l, joined := listen(t, conf)
	try := func() string {
		c := dial(t, l)
		defer c.Close()
		c.Write(modernJoin("dxtz"))
		return refusal(t, c)
	}
	l.SetBusy(true)
	if got := try(); got != "Our world cannot start right now. Please try again later." {
		t.Error(got)
	}
	l.SetBusy(false)
	if got := try(); got != "Our world is asleep. Join once more to wake it up." {
		t.Error(got)
	}
	none(t, joined)
	try()
	if v := <-joined; v.Name != "dxtz" {
		t.Error(v)
	}
}

func TestUninvitedPlayersWakeNobody(t *testing.T) {
	l, joined := listen(t, testConfig())
	try := func(name string) string {
		c := dial(t, l)
		defer c.Close()
		c.Write(modernJoin(name))
		return refusal(t, c)
	}
	l.SetBusy(true) // a stranger learns nothing about that
	for range 2 {
		if got := try("Stranger"); got != "You are not white-listed on this server!" {
			t.Error(got)
		}
	}
	l.SetBusy(false)
	if got := try("dxtz"); got != "Our world is asleep. Join once more to wake it up." {
		t.Error("trying names is suspicious:", got)
	}
	none(t, joined)
	try("dxtz")
	if v := <-joined; v.Name != "dxtz" {
		t.Error(v)
	}
}

func TestVisitorsAreLimited(t *testing.T) {
	l, _ := listen(t, testConfig())
	var held []net.Conn
	for range maxPerHost {
		held = append(held, dial(t, l))
	}
	time.Sleep(100 * time.Millisecond)
	// It may be gone before the dialer even knows that it was connected.
	if extra, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", l.conf.Port)); err == nil {
		defer extra.Close()
		extra.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := extra.Read(make([]byte, 1)); err == nil || strings.Contains(err.Error(), "timeout") {
			t.Errorf("one too many was let in: %v", err)
		}
	}
	// Those that say nothing are hung up on.
	begin := time.Now()
	held[0].Read(make([]byte, 1))
	if d := time.Since(begin); d > patience+time.Second {
		t.Errorf("a silent client stayed for %s", d)
	}
}

// The port must be free the moment Close returns, whoever was connected, also
// for a program that does not know about SO_REUSEADDR.
func TestCloseFreesThePort(t *testing.T) {
	l, joined := listen(t, testConfig())
	for i := range 6 {
		c := dial(t, l)
		switch i % 3 {
		case 0:
			c.Write(modernJoin("dxtz"))
			refusal(t, c)
			c.Close()
		case 1:
			c.Write(handshake(772, "x", toStatus))
		}
	}
	<-joined
	l.Close()
	fd := rawListen(t, l.conf.Port)
	fd()
}

func TestWaitsForThePort(t *testing.T) {
	other, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	conf := testConfig()
	conf.Port = other.Addr().(*net.TCPAddr).Port
	l := Listen(t.Context(), conf, nil, nil, nil)
	defer l.Close()
	other.Close()
	time.Sleep(1200 * time.Millisecond)
	if _, err := query.JavaStatus(t.Context(), conf.Port); err != nil {
		t.Error(err)
	}
}

func TestMemoryPerSleepingServer(t *testing.T) {
	const n = 200
	used := func() int64 {
		var m runtime.MemStats
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&m)
		return int64(m.HeapInuse + m.StackInuse)
	}
	before := used()
	conf := testConfig()
	conf.Status.Icon = "data:image/png;base64," + strings.Repeat("A", 4<<10)
	var all []*Listener
	for range n {
		conf.Port = 0 // any free one
		conf.Name = strings.Clone(conf.Name)
		all = append(all, Listen(t.Context(), conf, nil, nil, nil))
	}
	time.Sleep(50 * time.Millisecond)
	each := (used() - before) / n
	t.Logf("%d bytes for each sleeping server, icon included", each)
	if each > 32<<10 {
		t.Error("that is too much")
	}
	for _, l := range all {
		l.Close()
	}
}

func FuzzPackets(f *testing.F) {
	f.Add(modernJoin("dxtz"), 772)
	f.Add([]byte("\r\n\r\n\x00\r\nQUIT\n\x21\x11\x00\x0c"), 47)
	f.Fuzz(func(t *testing.T, b []byte, protocol int) {
		r := bufio.NewReader(bytes.NewReader(b))
		skipProxyHeader(r)
		if p, err := packet(r, maxHandshake); err == nil {
			parseHandshake(p)
			if name, err := parseLogin(p, protocol); err == nil && (name == "" || len(name) > 16) {
				t.Fatalf("name %q", name)
			}
		}
	})
}

// A length above 2^31 is negative as an int on a 32-bit machine.
func TestHugeLengthIsRefused(t *testing.T) {
	for _, n := range []uint64{1 << 31, 1<<32 - 1} {
		if _, _, err := takeString(append(binary.AppendUvarint(nil, n), "abc"...), 16); err == nil {
			t.Errorf("a string of %d bytes was found in three", n)
		}
	}
}
