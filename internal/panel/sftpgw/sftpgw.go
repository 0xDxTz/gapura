// Package sftpgw is the SFTP entrance to all servers. It ends the SSH
// connection, checks the panel account, and passes the SFTP bytes to the node
// that has the files; it does not look inside them.
package sftpgw

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/brand"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
)

const (
	maxConns        = 512
	maxConnsPerIP   = 20 // graphical clients open several for parallel transfers
	maxSessions     = 10 // per connection, the same as OpenSSH
	maxAuthAttempts = 6  // the same as OpenSSH: agents offer several keys before the right one
)

// Keys is implemented by internal/panel/sshkeys.
type Keys interface {
	// Find returns the account named login if it has this key; nothing is
	// proven at that point.
	Find(ctx context.Context, login string, key ssh.PublicKey, ip string) (core.Actor, error)
	// Use is called after the client proved that it holds the key.
	Use(ctx context.Context, a core.Actor) (core.Actor, error)
	// Refresh is like core.Accounts.Refresh, for actors from Find.
	Refresh(ctx context.Context, a core.Actor) (core.Actor, error)
}

type Server struct {
	accounts core.Accounts
	keys     Keys
	servers  core.Servers
	rec      core.Recorder
	key      ssh.Signer

	// Shorter in tests.
	handshakeTimeout, idleTimeout, checkEvery time.Duration

	mu    sync.Mutex
	conns map[netip.Prefix]int
	total int
}

// New loads the host key, creating it on first use.
func New(acc core.Accounts, keys Keys, s core.Servers, rec core.Recorder, hostKeyPath string) (*Server, error) {
	key, err := loadHostKey(hostKeyPath)
	if err != nil {
		return nil, err
	}
	return &Server{
		accounts: acc, keys: keys, servers: s, rec: rec, key: key, conns: map[netip.Prefix]int{},
		handshakeTimeout: 30 * time.Second, idleTimeout: 15 * time.Minute, checkEvery: 30 * time.Second,
	}, nil
}

// Serve accepts connections on addr until ctx ends, then closes them all.
func (s *Server) Serve(ctx context.Context, addr string) error {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("SFTP: %w", err)
	}
	return s.serve(ctx, ln)
}

func (s *Server) serve(ctx context.Context, ln net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	defer context.AfterFunc(ctx, func() { ln.Close() })()
	for {
		conn, err := ln.Accept()
		if ctx.Err() != nil {
			if err == nil {
				conn.Close()
			}
			return nil
		}
		if errors.Is(err, net.ErrClosed) {
			return err
		}
		if err != nil { // e.g. out of file descriptors: keep serving, but do not spin
			slog.Warn("SFTP connection not accepted", "err", err)
			select {
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
			}
			continue
		}
		ip, network := remote(conn)
		if !s.admit(network) {
			slog.Warn("SFTP connection refused, too many from this address", "ip", ip)
			conn.Close()
			continue
		}
		wg.Go(func() {
			defer s.release(network)
			defer conn.Close()
			s.handle(ctx, conn, ip)
		})
	}
}

// remote returns the client's address and the network that limits apply to:
// one IPv6 customer controls at least a /64.
func remote(c net.Conn) (netip.Addr, netip.Prefix) {
	ap, err := netip.ParseAddrPort(c.RemoteAddr().String())
	if err != nil {
		return netip.Addr{}, netip.Prefix{}
	}
	ip, bits := ap.Addr().Unmap().WithZone(""), 32
	if ip.Is6() {
		bits = 64
	}
	network, _ := ip.Prefix(bits) // cannot fail for these lengths
	return ip, network
}

func (s *Server) admit(network netip.Prefix) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total >= maxConns || s.conns[network] >= maxConnsPerIP {
		return false
	}
	s.total++
	s.conns[network]++
	return true
}

func (s *Server) release(network netip.Prefix) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total--
	if s.conns[network]--; s.conns[network] == 0 {
		delete(s.conns, network)
	}
}

// login is who signed in to which server.
type login struct {
	actor    core.Actor
	server   core.ServerRef
	readOnly bool
	method   string                                                // password|key
	refresh  func(context.Context, core.Actor) (core.Actor, error) // of whoever checked the credential
}

// loginKey carries a login, and offeredKey the actor of a key whose owner has
// not signed yet, from the callbacks to what follows.
type (
	loginKey   struct{}
	offeredKey struct{}
)

func (s *Server) handle(ctx context.Context, raw net.Conn, ip netip.Addr) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Closing the socket is what unblocks everything below.
	defer context.AfterFunc(ctx, func() { raw.Close() })()

	conn := &idleConn{Conn: raw}
	raw.SetDeadline(time.Now().Add(s.handshakeTimeout)) //nolint:errcheck // fails only when closed, which the handshake reports
	config := &ssh.ServerConfig{
		ServerVersion: "SSH-2.0-" + brand.Name,
		MaxAuthTries:  maxAuthAttempts,
		PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			l, err := s.authenticate(ctx, meta.User(), string(password), ip.String())
			if err != nil {
				return nil, tell(err)
			}
			return &ssh.Permissions{ExtraData: map[any]any{loginKey{}: l}}, nil
		},
		// Clients ask with this whether a key would do. Whoever asks may not
		// hold it, so the answer is a bare yes or no without any reason.
		PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			name, _, err := splitUser(meta.User())
			if err != nil {
				return nil, err
			}
			a, err := s.keys.Find(ctx, name, key, ip.String())
			if err != nil {
				return nil, err
			}
			return &ssh.Permissions{ExtraData: map[any]any{offeredKey{}: a}}, nil
		},
		VerifiedPublicKeyCallback: func(meta ssh.ConnMetadata, _ ssh.PublicKey, p *ssh.Permissions, _ string) (*ssh.Permissions, error) {
			l, err := s.useKey(ctx, meta.User(), p.ExtraData[offeredKey{}].(core.Actor))
			if err != nil {
				return nil, tell(err)
			}
			return &ssh.Permissions{ExtraData: map[any]any{loginKey{}: l}}, nil
		},
	}
	config.AddHostKey(s.key)
	client, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		slog.Debug("SFTP sign-in failed", "ip", ip, "err", err)
		return
	}
	conn.start(s.idleTimeout)
	l := client.Permissions.ExtraData[loginKey{}].(login)
	s.rec.Record(ctx, l.actor, "sftp.login", &l.server, map[string]any{"read_only": l.readOnly, "method": l.method})

	go ssh.DiscardRequests(requests) // no port forwarding
	go s.watch(ctx, cancel, l)

	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel() // before waiting: sessions end with the connection
	slots := make(chan struct{}, maxSessions)
	for ch := range channels {
		if ch.ChannelType() != "session" {
			ch.Reject(ssh.UnknownChannelType, "only SFTP is available") //nolint:errcheck // the connection is gone then
			continue
		}
		select {
		case slots <- struct{}{}:
		default:
			ch.Reject(ssh.ResourceShortage, "too many sessions") //nolint:errcheck // as above
			continue
		}
		wg.Go(func() {
			defer func() { <-slots }()
			s.session(ctx, ch, l)
		})
	}
}

// splitUser takes "<username>.<server id>" apart. Usernames may contain dots,
// ids never do.
func splitUser(user string) (name, serverID string, err error) {
	i := strings.LastIndexByte(user, '.')
	if i < 1 || i == len(user)-1 {
		return "", "", httpx.Invalid("The username has the form <username>.<server id>, see the server's Files page.", nil)
	}
	return user[:i], user[i+1:], nil
}

func (s *Server) authenticate(ctx context.Context, user, password, ip string) (login, error) {
	name, serverID, err := splitUser(user)
	if err != nil {
		return login{}, err
	}
	a, err := s.accounts.Login(ctx, name, password, ip)
	if err != nil {
		return login{}, err
	}
	l, err := s.access(ctx, a, serverID)
	l.method, l.refresh = "password", s.accounts.Refresh
	return l, err
}

func (s *Server) useKey(ctx context.Context, user string, a core.Actor) (login, error) {
	_, serverID, err := splitUser(user)
	if err != nil {
		return login{}, err
	}
	if a, err = s.keys.Use(ctx, a); err != nil {
		return login{}, err
	}
	l, err := s.access(ctx, a, serverID)
	l.method, l.refresh = "key", s.keys.Refresh
	return l, err
}

func (s *Server) access(ctx context.Context, a core.Actor, serverID string) (login, error) {
	server, err := s.servers.Authorize(ctx, a, serverID, api.PermFilesRead)
	if err != nil {
		return login{}, err
	}
	_, err = s.servers.Authorize(ctx, a, serverID, api.PermFilesWrite)
	if e, ok := errors.AsType[*httpx.Error](err); err != nil && (!ok || e.Status != http.StatusForbidden) {
		return login{}, err
	}
	return login{actor: a, server: server, readOnly: err != nil}, nil
}

// tell passes messages meant for people on as an SSH banner, because clients
// show nothing but "permission denied" otherwise.
func tell(err error) error {
	if e, ok := errors.AsType[*httpx.Error](err); ok {
		return &ssh.BannerError{Err: err, Message: e.Body.Message + "\r\n"}
	}
	slog.Error("SFTP sign-in failed", "err", err)
	return err
}

// watch ends the connection soon after the account or its access is gone, or
// writing was taken away from a session that has it.
func (s *Server) watch(ctx context.Context, disconnect func(), l login) {
	t := time.NewTicker(s.checkEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		a, err := l.refresh(ctx, l.actor)
		var now login
		if err == nil {
			now, err = s.access(ctx, a, l.server.ID)
		}
		if err != nil || (now.readOnly && !l.readOnly) {
			if ctx.Err() == nil {
				slog.Info("SFTP connection closed, access changed", "user", l.actor.Name, "server", l.server.ID, "err", err)
			}
			disconnect()
			return
		}
	}
}

// session serves one channel: it waits for the "sftp" subsystem and refuses
// everything else (shell, exec, pty, environment).
func (s *Server) session(ctx context.Context, newChannel ssh.NewChannel, l login) {
	ch, requests, err := newChannel.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	for r := range requests {
		var subsystem struct{ Name string }
		if r.Type != "subsystem" || ssh.Unmarshal(r.Payload, &subsystem) != nil || subsystem.Name != "sftp" {
			r.Reply(false, nil) //nolint:errcheck // the connection is gone then
			continue
		}
		files, err := s.servers.OpenSFTP(ctx, l.server.ID, l.readOnly)
		if err != nil {
			message := "The files cannot be reached right now."
			if e, ok := errors.AsType[*httpx.Error](err); ok {
				message = e.Body.Message
			} else {
				slog.Error("SFTP session not opened", "server", l.server.ID, "err", err)
			}
			fmt.Fprintf(ch.Stderr(), "%s\r\n", message) //nolint:errcheck // best effort
			r.Reply(false, nil)                         //nolint:errcheck // as above
			return
		}
		r.Reply(true, nil)               //nolint:errcheck // the copy below notices
		go ssh.DiscardRequests(requests) // e.g. a second subsystem
		pipe(ch, files)
		return
	}
}

// pipe copies both ways until either side is done. SFTP has no half-closed
// state: once the client stops asking there is nothing left to answer.
func pipe(ch ssh.Channel, files io.ReadWriteCloser) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		io.Copy(files, ch) //nolint:errcheck // how it ended does not matter, only that it did
		files.Close()
	}()
	io.Copy(ch, files)                                                         //nolint:errcheck // as above
	ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{})) //nolint:errcheck // OpenSSH reports failure without it
	ch.Close()
	files.Close()
	<-done
}

// idleConn closes itself, by way of a deadline, when nothing was transferred
// for a while. Until start is called the deadline set by the owner stays.
type idleConn struct {
	net.Conn
	mu      sync.Mutex
	timeout time.Duration
}

func (c *idleConn) start(timeout time.Duration) {
	c.mu.Lock()
	c.timeout = timeout
	c.mu.Unlock()
	c.active()
}

func (c *idleConn) active() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timeout > 0 {
		c.Conn.SetDeadline(time.Now().Add(c.timeout)) //nolint:errcheck // fails only when closed, which the caller sees
	}
}

func (c *idleConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if n > 0 {
		c.active()
	}
	return n, err
}

func (c *idleConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	if n > 0 {
		c.active()
	}
	return n, err
}
