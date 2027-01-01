package sftpgw

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/platform/platformtest"
)

// panel fakes accounts and one server, "srv1", whose files are in dir.
type panel struct {
	core.Servers
	dir string

	mu        sync.Mutex
	perms     []string
	suspended bool
	offline   bool
	events    []string
	open      int           // SFTP streams
	key       ssh.PublicKey // of ana.maria; nil = removed
	used      int
}

func (p *panel) set(change func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	change()
}

func (p *panel) Login(_ context.Context, login, password, ip string) (core.Actor, error) {
	if password != "correct horse123456" {
		return core.Actor{}, &httpx.Error{Status: 401, Body: api.Error{Code: "unauthorized", Message: "That username and password do not match."}}
	}
	return core.Actor{UserID: "u1", Name: login, IP: ip}, nil
}

func (p *panel) Refresh(_ context.Context, a core.Actor) (core.Actor, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.suspended {
		return a, httpx.Forbidden("Suspended.")
	}
	if a.Credential == "k1" && p.key == nil {
		return a, httpx.Unauthorized()
	}
	return a, nil
}

var errNoKey = errors.New("no such key")

func (p *panel) Find(_ context.Context, login string, key ssh.PublicKey, ip string) (core.Actor, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if login != "ana.maria" || p.key == nil || !bytes.Equal(p.key.Marshal(), key.Marshal()) {
		return core.Actor{}, errNoKey
	}
	return core.Actor{UserID: "u1", Name: login, IP: ip, Credential: "k1"}, nil
}

func (p *panel) Use(ctx context.Context, a core.Actor) (core.Actor, error) {
	p.set(func() { p.used++ })
	return a, nil
}

func (p *panel) Authorize(_ context.Context, _ core.Actor, id, perm string) (core.ServerRef, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if id != "srv1" || len(p.perms) == 0 {
		return core.ServerRef{}, httpx.NotFound("Server")
	}
	if !slices.Contains(p.perms, perm) {
		return core.ServerRef{}, httpx.Forbidden("You need %s.", perm)
	}
	return core.ServerRef{ID: id, Name: "Survival"}, nil
}

type stream struct {
	net.Conn
	closed func()
}

func (s stream) Close() error { s.closed(); return s.Conn.Close() }

func (p *panel) OpenSFTP(_ context.Context, _ string, readOnly bool) (io.ReadWriteCloser, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.offline {
		return nil, httpx.NodeOffline("home")
	}
	here, there := net.Pipe()
	opts := []sftp.ServerOption{sftp.WithServerWorkingDirectory(p.dir)}
	if readOnly {
		opts = append(opts, sftp.ReadOnly())
	}
	srv, err := sftp.NewServer(there, opts...)
	if err != nil {
		return nil, err
	}
	go func() { srv.Serve(); there.Close() }() //nolint:errcheck // ends with the pipe
	p.open++
	var once sync.Once
	return stream{here, func() { once.Do(func() { p.set(func() { p.open-- }) }) }}, nil
}

func (p *panel) Record(_ context.Context, a core.Actor, event string, s *core.ServerRef, data map[string]any) {
	p.set(func() { p.events = append(p.events, fmt.Sprint(a.Name, " ", event, " ", s.ID, " ", a.IP, " ", data)) })
}

func start(t *testing.T, tune func(*Server)) (*panel, *Server, string) {
	t.Helper()
	p := &panel{dir: t.TempDir(), perms: []string{api.PermFilesRead, api.PermFilesWrite}}
	s, err := New(p, p, p, p, filepath.Join(t.TempDir(), "panel", "ssh_host_ed25519"))
	if err != nil {
		t.Fatal(err)
	}
	if tune != nil {
		tune(s)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Serve did not return")
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.open != 0 {
			t.Errorf("%d streams to the node were left open", p.open)
		}
	})
	return p, s, ln.Addr().String()
}

func dial(addr, user, password string, banner *string) (*ssh.Client, error) {
	return ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User: user, Auth: []ssh.AuthMethod{ssh.Password(password)}, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second,
		BannerCallback: func(m string) error {
			if banner != nil {
				*banner += m
			}
			return nil
		},
	})
}

func connect(t *testing.T, addr string) (*ssh.Client, *sftp.Client) {
	t.Helper()
	c, err := dial(addr, "ana.maria.srv1", "correct horse123456", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	f, err := sftp.NewClient(c)
	if err != nil {
		t.Fatal(err)
	}
	return c, f
}

func TestTransfer(t *testing.T) {
	p, _, addr := start(t, nil)
	_, f := connect(t, addr)
	content := make([]byte, 5<<20)
	rand.Read(content) //nolint:errcheck // never fails
	w, err := f.Create("world.dat")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(w, bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(p.dir, "world.dat")); err != nil || !bytes.Equal(got, content) {
		t.Fatalf("uploaded file differs: %d bytes, %v", len(got), err)
	}
	r, err := f.Open("world.dat")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(r); err != nil || !bytes.Equal(got, content) {
		t.Fatalf("downloaded file differs: %d bytes, %v", len(got), err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.events) != 1 || p.events[0] != "ana.maria sftp.login srv1 127.0.0.1 map[method:password read_only:false]" {
		t.Fatalf("events %q", p.events)
	}
}

func TestReadOnlyWithoutWritePermission(t *testing.T) {
	p, _, addr := start(t, nil)
	p.set(func() { p.perms = []string{api.PermFilesRead} })
	if err := os.WriteFile(filepath.Join(p.dir, "a.txt"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, f := connect(t, addr)
	if l, err := f.ReadDir("."); err != nil || len(l) != 1 {
		t.Fatalf("list %v, %v", l, err)
	}
	if _, err := f.Create("b.txt"); err == nil {
		t.Fatal("a member without files.write created a file")
	}
}

func TestSignInRefused(t *testing.T) {
	p, _, addr := start(t, nil)
	for _, c := range []struct{ user, password, banner string }{
		{"ana.srv1", "wrong", "do not match"},
		{"ana", "correct horse123456", "<username>.<server id>"},
		{"ana.", "correct horse123456", "<username>.<server id>"},
		{"ana.other", "correct horse123456", "Server not found."},
	} {
		var banner string
		if conn, err := dial(addr, c.user, c.password, &banner); err == nil {
			conn.Close()
			t.Errorf("%s with %q got in", c.user, c.password)
		} else if !strings.Contains(banner, c.banner) {
			t.Errorf("%s: banner %q, want %q", c.user, banner, c.banner)
		}
	}
	p.set(func() { p.perms = []string{api.PermConsoleRead} })
	if conn, err := dial(addr, "ana.srv1", "correct horse123456", nil); err == nil {
		conn.Close()
		t.Error("a member without files.read got in")
	}
	if len(p.events) != 0 {
		t.Errorf("events %q", p.events)
	}
}

func TestOnlySFTP(t *testing.T) {
	_, _, addr := start(t, nil)
	c, err := dial(addr, "ana.srv1", "correct horse123456", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for name, try := range map[string]func(*ssh.Session) error{
		"exec":            func(s *ssh.Session) error { return s.Run("id") },
		"shell":           func(s *ssh.Session) error { return s.Shell() },
		"pty":             func(s *ssh.Session) error { return s.RequestPty("xterm", 24, 80, nil) },
		"other subsystem": func(s *ssh.Session) error { return s.RequestSubsystem("netconf") },
		"env":             func(s *ssh.Session) error { return s.Setenv("LD_PRELOAD", "/x.so") },
	} {
		s, err := c.NewSession()
		if err != nil {
			t.Fatal(err)
		}
		if try(s) == nil {
			t.Errorf("%s was accepted", name)
		}
		s.Close()
	}
	if conn, err := c.Dial("tcp", addr); err == nil {
		conn.Close()
		t.Error("local forwarding was accepted")
	}
	if ln, err := c.Listen("tcp", "127.0.0.1:0"); err == nil {
		ln.Close()
		t.Error("remote forwarding was accepted")
	}
}

func TestNodeOffline(t *testing.T) {
	p, _, addr := start(t, nil)
	p.set(func() { p.offline = true })
	c, err := dial(addr, "ana.srv1", "correct horse123456", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	stderr, _ := s.StderrPipe()
	if s.RequestSubsystem("sftp") == nil {
		t.Fatal("the subsystem started without a node")
	}
	if b, _ := io.ReadAll(stderr); !strings.Contains(string(b), "not connected") {
		t.Fatalf("stderr %q", b)
	}
}

func waitClosed(t *testing.T, c *ssh.Client) {
	t.Helper()
	done := make(chan struct{})
	go func() { c.Wait(); close(done) }() //nolint:errcheck // any end will do
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still connected")
	}
}

func TestLosingAccessDisconnects(t *testing.T) {
	for name, lose := range map[string]func(*panel){
		"suspended":   func(p *panel) { p.suspended = true },
		"removed":     func(p *panel) { p.perms = nil },
		"write taken": func(p *panel) { p.perms = p.perms[:1] },
	} {
		t.Run(name, func(t *testing.T) {
			p, _, addr := start(t, func(s *Server) { s.checkEvery = 50 * time.Millisecond })
			c, f := connect(t, addr)
			time.Sleep(200 * time.Millisecond)
			if _, err := f.ReadDir("."); err != nil {
				t.Fatalf("disconnected although nothing changed: %v", err)
			}
			p.set(func() { lose(p) })
			waitClosed(t, c)
		})
	}
}

func TestIdleAndHandshakeTimeouts(t *testing.T) {
	_, _, addr := start(t, func(s *Server) { s.idleTimeout, s.handshakeTimeout = 1500*time.Millisecond, 2*time.Second })
	c, f := connect(t, addr)
	for range 8 { // longer than the timeout in total, but never idle that long, even on a busy machine
		time.Sleep(250 * time.Millisecond)
		if _, err := f.ReadDir("."); err != nil {
			t.Fatalf("an active connection was closed: %v", err)
		}
	}
	waitClosed(t, c)

	silent, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	silent.SetDeadline(time.Now().Add(10 * time.Second)) //nolint:errcheck // cannot fail
	if _, err := io.ReadAll(silent); errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("a client that never signs in is kept")
	}
}

func TestConnectionLimitPerAddress(t *testing.T) {
	_, s, addr := start(t, nil)
	var conns []net.Conn
	for range maxConnsPerIP {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if _, err := c.Read(make([]byte, 1)); err != nil { // the version line: admitted
			t.Fatal(err)
		}
		conns = append(conns, c)
	}
	if c, err := dial(addr, "ana.srv1", "correct horse123456", nil); err == nil {
		c.Close()
		t.Fatal("one connection too many was accepted")
	}
	conns[0].Close()
	for range 100 {
		if c, err := dial(addr, "ana.srv1", "correct horse123456", nil); err == nil {
			c.Close()
			for _, c := range conns {
				c.Close()
			}
			for range 100 { // the counters must return to nothing
				s.mu.Lock()
				left := s.total + len(s.conns)
				s.mu.Unlock()
				if left == 0 {
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			t.Fatal("closed connections are still counted")
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("a freed slot was not reused")
}

func TestHostKeyIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "key")
	first, err := loadHostKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := loadHostKey(path)
	if err != nil || !bytes.Equal(first.PublicKey().Marshal(), second.PublicKey().Marshal()) {
		t.Fatalf("the key changed, %v", err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != platformtest.Mode(0o600) {
		t.Fatalf("mode %v, %v", fi.Mode(), err)
	}
	if l, _ := os.ReadDir(filepath.Dir(path)); len(l) != 1 {
		t.Fatalf("left behind: %v", l)
	}
	if err := os.WriteFile(path, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadHostKey(path); err == nil {
		t.Fatal("a damaged key was accepted or replaced")
	}
}

// TestOpenSSH runs the sftp command most people have.
func TestOpenSSH(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("askpass is a shell script")
	}
	bin, err := exec.LookPath("sftp")
	if err != nil {
		t.Skip("no sftp command here")
	}
	p, _, addr := start(t, nil)
	tmp := t.TempDir()
	askpass := filepath.Join(tmp, "askpass")
	if err := os.WriteFile(askpass, []byte("#!/bin/sh\necho 'correct horse123456'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "local.txt"), bytes.Repeat([]byte("gapura\n"), 50_000), 0o600); err != nil {
		t.Fatal(err)
	}
	batch := filepath.Join(tmp, "batch")
	commands := fmt.Sprintf("mkdir plugins\nput %[1]s/local.txt plugins/a.txt\nrename plugins/a.txt plugins/b.txt\nls -l plugins\nget plugins/b.txt %[1]s/back.txt\n", tmp)
	if err := os.WriteFile(batch, []byte(commands), 0o600); err != nil {
		t.Fatal(err)
	}
	host, port, _ := net.SplitHostPort(addr)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-F", "/dev/null", "-P", port,
		"-oBatchMode=no", // before -b, which would turn password prompts off
		"-oStrictHostKeyChecking=accept-new", "-oUserKnownHostsFile="+filepath.Join(tmp, "known_hosts"),
		"-oPreferredAuthentications=password", "-oPubkeyAuthentication=no",
		"-b", batch, "ana.srv1@"+host)
	cmd.Env = append(os.Environ(), "SSH_ASKPASS="+askpass, "SSH_ASKPASS_REQUIRE=force", "SSH_AUTH_SOCK=")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sftp: %v\n%s", err, out)
	}
	want, _ := os.ReadFile(filepath.Join(tmp, "local.txt"))
	for _, name := range []string{filepath.Join(p.dir, "plugins/b.txt"), filepath.Join(tmp, "back.txt")} {
		if got, err := os.ReadFile(name); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s: %d bytes, %v\n%s", name, len(got), err, out)
		}
	}
}

func newKey(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func dialKeys(addr, user string, banner *string, keys ...ssh.Signer) (*ssh.Client, error) {
	return ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User: user, Auth: []ssh.AuthMethod{ssh.PublicKeys(keys...)}, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second,
		BannerCallback: func(m string) error { *banner += m; return nil },
	})
}

func TestSignInWithKey(t *testing.T) {
	p, _, addr := start(t, func(s *Server) { s.checkEvery = 50 * time.Millisecond })
	mine := newKey(t)
	p.set(func() { p.key = mine.PublicKey() })
	var banner string
	// Agents offer every key they hold; the right one may come late.
	c, err := dialKeys(addr, "ana.maria.srv1", &banner, newKey(t), newKey(t), newKey(t), newKey(t), mine)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	f, err := sftp.NewClient(c)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond) // checked again a few times meanwhile
	if _, err := f.ReadDir("."); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	if p.used != 1 || len(p.events) != 1 || !strings.Contains(p.events[0], "method:key") {
		t.Errorf("used %d times, events %q", p.used, p.events)
	}
	p.mu.Unlock()
	p.set(func() { p.key = nil })
	waitClosed(t, c)
}

func TestKeyRefused(t *testing.T) {
	p, _, addr := start(t, nil)
	mine := newKey(t)
	p.set(func() { p.key = mine.PublicKey() })
	var banner string
	for user, keys := range map[string][]ssh.Signer{
		"ana.maria.srv1": {newKey(t)}, "bob.srv1": {mine}, "ana": {mine},
	} {
		if c, err := dialKeys(addr, user, &banner, keys...); err == nil {
			c.Close()
			t.Errorf("%q got in", user)
		}
	}
	if banner != "" {
		t.Errorf("told a stranger %q", banner)
	}
	if c, err := dialKeys(addr, "ana.maria.srv1", &banner, impostor{mine.PublicKey(), newKey(t)}); err == nil {
		c.Close()
		t.Error("got in with the public key alone")
	}
	if p.used != 0 || banner != "" {
		t.Errorf("used %d, banner %q", p.used, banner)
	}
	if c, err := dialKeys(addr, "ana.maria.other", &banner, mine); err == nil {
		c.Close()
		t.Error("got in to an unknown server")
	}
	if !strings.Contains(banner, "Server not found.") {
		t.Errorf("banner %q", banner)
	}
}

// impostor offers one key and signs with another.
type impostor struct {
	public ssh.PublicKey
	ssh.Signer
}

func (i impostor) PublicKey() ssh.PublicKey { return i.public }

func TestOpenSSHWithKey(t *testing.T) {
	bin, err := exec.LookPath("sftp")
	if err != nil {
		t.Skip("no sftp command here")
	}
	for _, kind := range [][]string{{"ed25519"}, {"rsa", "-b", "2048"}, {"ecdsa"}} {
		t.Run(kind[0], func(t *testing.T) {
			p, _, addr := start(t, nil)
			tmp := t.TempDir()
			identity := filepath.Join(tmp, "id")
			if out, err := exec.Command("ssh-keygen", append([]string{"-q", "-N", "", "-f", identity, "-t"}, kind...)...).CombinedOutput(); err != nil {
				t.Skipf("ssh-keygen: %v %s", err, out)
			}
			line, err := os.ReadFile(identity + ".pub")
			if err != nil {
				t.Fatal(err)
			}
			key, _, _, _, err := ssh.ParseAuthorizedKey(line)
			if err != nil {
				t.Fatal(err)
			}
			p.set(func() { p.key = key })
			batch := filepath.Join(tmp, "batch")
			if err := os.WriteFile(batch, []byte("mkdir from-key\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			host, port, _ := net.SplitHostPort(addr)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "-F", "/dev/null", "-P", port, "-i", identity, "-oIdentitiesOnly=yes",
				"-oStrictHostKeyChecking=accept-new", "-oUserKnownHostsFile="+filepath.Join(tmp, "known_hosts"), "-b", batch, "ana.maria.srv1@"+host)
			cmd.Env = append(os.Environ(), "SSH_AUTH_SOCK=")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("sftp: %v\n%s", err, out)
			}
			if _, err := os.Stat(filepath.Join(p.dir, "from-key")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
