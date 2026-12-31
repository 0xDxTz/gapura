package relay

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/tunnel"
)

func runServer(t *testing.T, dir string) string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ready, done := make(chan net.Addr, 1), make(chan error, 1)
	first := int(firstPort.Add(20)) - 20
	go func() {
		done <- RunServer(ctx, ServerOptions{Dir: dir, Listen: "127.0.0.1:0", Host: "127.0.0.1", First: first, Last: first + 19, Limits: DefaultLimits,
			Log: slog.New(slog.NewTextHandler(t.Output(), nil)), Ready: func(a net.Addr) { ready <- a }})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	select {
	case a := <-ready:
		return a.String()
	case err := <-done:
		t.Fatal(err)
		return ""
	}
}

func TestServerWantsAToken(t *testing.T) {
	dir := t.TempDir()
	if _, err := AddToken(dir, "early"); err == nil {
		t.Error("a code for a relay that nobody has started")
	}
	addr := runServer(t, dir)
	code, err := AddToken(dir, "home")
	if err != nil || code.Address() != addr {
		t.Fatal(code, err)
	}
	if _, err := AddToken(dir, "HOME"); err == nil {
		t.Error("two of the same name")
	}
	call := func(path, token string) int {
		c := http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}, Timeout: 5 * time.Second}
		req, _ := http.NewRequest("GET", "https://"+addr+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if b, _ := io.ReadAll(res.Body); len(b) > 100 {
			t.Errorf("%s says too much: %s", path, b)
		}
		return res.StatusCode
	}
	for path, token := range map[string]string{PublicPath: "", PublicPath + "?": "gpr_wrong", "/": code.Token, "/metrics": code.Token, offersPath: code.Token} {
		if got := call(path, token); got != 401 {
			t.Errorf("%s with %q: %d", path, token, got)
		}
	}
	// Plain text and old TLS get nothing.
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(3 * time.Second))
	io.WriteString(c, "GET "+PublicPath+" HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer "+code.Token+"\r\n\r\n")
	if b, _ := io.ReadAll(c); strings.Contains(string(b), "101") {
		t.Errorf("%q", b)
	}
	c.Close()
	if _, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true, MaxVersion: tls.VersionTLS12}); err == nil {
		t.Error("TLS 1.2")
	}

	// What is on the disk does not open the door.
	b, _ := os.ReadFile(filepath.Join(dir, "tokens.json"))
	var list []Token
	if json.Unmarshal(b, &list) != nil || len(list) != 1 || strings.Contains(string(b), code.Token) {
		t.Errorf("%s", b)
	}
	if got := call(PublicPath, list[0].Hash); got != 401 {
		t.Errorf("the hash is as good as the token: %d", got)
	}
	time.Sleep(lookAgain + 500*time.Millisecond)
	if got := call(PublicPath, code.Token); got == 401 {
		t.Error("the token does not work")
	}
	if err := RevokeToken(dir, "nobody"); err == nil {
		t.Error("revoked nobody")
	}
	if err := RevokeToken(dir, "home"); err != nil {
		t.Error(err)
	}
	time.Sleep(lookAgain + 500*time.Millisecond)
	if got := call(PublicPath, code.Token); got != 401 {
		t.Errorf("revoked and still good: %d", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "tokens.json"), []byte(`[{"id":`), 0o600); err != nil { // half written
		t.Fatal(err)
	}
	time.Sleep(lookAgain + 500*time.Millisecond)
	if got := call(PublicPath, "x"); got != 401 {
		t.Errorf("%d", got)
	}
}

func TestServerLimitsCallers(t *testing.T) {
	addr := runServer(t, t.TempDir())
	var open []net.Conn
	defer func() {
		for _, c := range open {
			c.Close()
		}
	}()
	for range perCaller {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		open = append(open, c)
	}
	time.Sleep(100 * time.Millisecond)
	c, err := net.Dial("tcp", addr)
	if err == nil {
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, err = c.Read(make([]byte, 1))
		c.Close()
	}
	if err == nil || os.IsTimeout(err) {
		t.Errorf("one address may hold as many connections as it likes: %v", err)
	}
	open[0].Close()
	time.Sleep(100 * time.Millisecond)
	if c, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true}); err != nil {
		t.Errorf("no room after somebody left: %v", err)
	} else {
		c.Close()
	}
}

// A stranger may ask once. Promising a body or asking again keeps no place.
func TestStrangersDoNotStay(t *testing.T) {
	addr := runServer(t, t.TempDir())
	for name, request := range map[string]string{
		"a body that never comes": "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 9\r\n\r\n",
		"nothing more":            "GET / HTTP/1.1\r\nHost: x\r\n\r\n",
	} {
		c, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true})
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(3 * time.Second))
		io.WriteString(c, request)
		b, err := io.ReadAll(c)
		if os.IsTimeout(err) || !strings.Contains(string(b), "401") {
			t.Errorf("%s: %q %v", name, b, err)
		}
		c.Close()
	}
}

// The identity outlives a restart, or every code would be worthless.
func TestIdentityStays(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key.pem")
	a, err := identity(path)
	b, err2 := identity(path)
	if err != nil || err2 != nil || string(tunnel.KeyPin(a.Leaf)) != string(tunnel.KeyPin(b.Leaf)) {
		t.Error(err, err2)
	}
	os.WriteFile(path, []byte("x"), 0o600)
	if _, err := identity(path); err == nil {
		t.Error("a broken key was replaced in silence")
	}
}
