package node

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/template"
)

const (
	// portPatience is longer than systems keep a finished connection: a minute
	// on Linux, less on macOS, and usually two on Windows.
	portPatience = 3 * time.Minute
	// listenPatience is how long after its own word a game may still take to
	// open its ports.
	listenPatience = 30 * time.Second
)

// portTaken ends a start. Unlike other reasons it can be gone at the next try.
type portTaken struct {
	port int
	wait time.Duration
}

func (e portTaken) Error() string {
	return fmt.Sprintf("port %d did not become free within %s, so nobody could have joined. Another program probably uses it: "+
		"stop that program, or give the server another port", e.port, minutes(int(e.wait.Minutes())))
}

// protocols takes tcp, udp or both apart.
func protocols(p string) []string {
	if p == "both" {
		return []string{"tcp", "udp"}
	}
	return []string{p}
}

// awaitPorts holds a start back until the game can open its ports, for games
// that need them completely free (template.Port.MustBeFree). Such a game does
// not always notice that it failed, and would run without anybody ever getting in.
func (s *server) awaitPorts(ctx context.Context, spec nodeapi.ServerSpec) error {
	for begin, told := time.Now(), false; ; {
		port := firstTaken(ctx, spec)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case port == 0:
			return nil
		case time.Since(begin) >= s.n.portPatience:
			return portTaken{port, s.n.portPatience}
		case !told:
			told = true
			s.say(fmt.Sprintf("Waiting for port %d to become free. After players were on, that takes about a minute.", port))
		}
		pause(ctx, 250*time.Millisecond)
	}
}

func firstTaken(ctx context.Context, spec nodeapi.ServerSpec) int {
	for _, p := range spec.Ports {
		if !slices.ContainsFunc(spec.Template.Ports, func(t template.Port) bool { return t.Name == p.Name && t.MustBeFree }) {
			continue
		}
		for _, protocol := range protocols(p.Protocol) {
			if taken(ctx, protocol, p.Port) {
				return p.Port
			}
		}
	}
	return 0
}

// taken tries what the game is about to do: open the port on all addresses,
// without SO_REUSEADDR. Only "in use" counts. Whatever else goes wrong here may
// go well in the game.
func taken(ctx context.Context, protocol string, port int) bool {
	lc := net.ListenConfig{Control: withoutReuse}
	lc.SetMultipathTCP(false)
	address := ":" + strconv.Itoa(port)
	for _, network := range []string{protocol, protocol + "4"} { // IPv6 and IPv4 at once, then IPv4 alone
		var err error
		if protocol == "udp" {
			var c net.PacketConn
			if c, err = lc.ListenPacket(ctx, network, address); err == nil {
				c.Close()
			}
		} else {
			var ln net.Listener
			if ln, err = lc.Listen(ctx, network, address); err == nil {
				ln.Close()
			}
		}
		if errors.Is(err, platform.ErrInUse) {
			return true
		}
	}
	return false
}

// checkPorts looks whether the ports that the template promises (Port.Listens)
// are open, now that the game says it is ready. If not, it says so until they
// are. Called with s.mu held, once for a run and node.
func (s *server) checkPorts(op *operation) {
	var want []api.ServerPort // with what has to be open as their protocol
	ports := op.Ports
	if ports == nil {
		ports = s.spec.Ports
	}
	for _, p := range ports {
		for _, t := range s.spec.Template.Ports {
			if t.Name == p.Name && t.Listens != "" {
				want = append(want, api.ServerPort{Name: p.Name, Protocol: t.Listens, Port: p.Port})
			}
		}
	}
	if op.Kind != shim.KindRun || len(want) == 0 {
		return
	}
	run := op.Run
	s.n.spawn(func() {
		for begin := time.Now(); ; {
			closed, protocol := firstClosed(s.n.ctx, want)
			if s.n.ctx.Err() != nil || !s.closedPort(run, closed, protocol, time.Since(begin) >= s.n.listenPatience) {
				return
			}
			pause(s.n.ctx, min(max(time.Since(begin)/10, 250*time.Millisecond), 10*time.Second))
		}
	})
}

// closedPort takes note of what checkPorts saw, and tells whether to go on.
func (s *server) closedPort(run int64, port int, protocol string, late bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	op := s.saved.Op
	if op == nil || op.Run != run || op.Asked != "" || s.saved.State != running {
		return false
	}
	switch before := op.ClosedPort; {
	case port == before || port != 0 && !late:
		return port != 0
	case port == 0:
		s.note(fmt.Sprintf("Port %d is open now, so players can join.", before))
	default:
		s.note(fmt.Sprintf("Players cannot join: the game says it is ready, but it does not listen on port %d (%s). "+
			"Restart the server. If that does not help, look for an error above.", port, strings.ToUpper(protocol)))
		s.n.log.Warn("a game does not listen on its port", "server", s.id, "port", port, "protocol", protocol)
	}
	op.ClosedPort = port
	s.save()
	s.publish()
	return port != 0
}

// firstClosed returns the first port that nothing listens on for sure.
func firstClosed(ctx context.Context, ports []api.ServerPort) (port int, protocol string) {
	for _, p := range ports {
		for _, protocol := range protocols(p.Protocol) {
			if open, known := listens(ctx, protocol, p.Port); known && !open {
				return p.Port, protocol
			}
		}
	}
	return 0, ""
}

// answers looks for a listener by connecting to it, on every address of this
// machine, because a game may use only one. Nothing listens when all of them
// refuse; silence proves nothing. The connections are reset, so that they
// leave nothing behind on the port.
func answers(ctx context.Context, port int) (open, known bool) {
	hosts := []string{"127.0.0.1", "::1"}
	addrs, err := net.InterfaceAddrs()
	for _, a := range addrs {
		if ip, ok := a.(*net.IPNet); ok && !ip.IP.IsLoopback() && !ip.IP.IsLinkLocalUnicast() {
			hosts = append(hosts, ip.IP.String())
		}
	}
	known = err == nil
	d := net.Dialer{Timeout: 5 * time.Second}
	d.SetMultipathTCP(false)
	for _, host := range hosts {
		c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err == nil {
			c.(*net.TCPConn).SetLinger(0) //nolint:errcheck // at worst the next start waits
			c.Close()
			return true, true
		}
		if !errors.Is(err, platform.ErrRefused) && host != "::1" { // which many machines do not have
			known = false
		}
	}
	return false, known
}
