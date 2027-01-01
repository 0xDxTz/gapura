package node

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	// lastBreath is for a program that is just ending and still has the port.
	lastBreath = time.Second
)

// portTaken ends a start. Unlike other reasons it can be gone at the next try.
type portTaken struct {
	port   int
	holder string // see holder; "" = connections that do not expire
	wait   time.Duration
}

func (e portTaken) Error() string {
	if e.holder != "" {
		return fmt.Sprintf("port %d is used by %s, so nobody could join. Stop that one, or give this server another port", e.port, e.holder)
	}
	return fmt.Sprintf("port %d did not become free within %s, so nobody could join. Try again later, or give this server another port",
		e.port, minutes(int(e.wait.Minutes())))
}

// protocols takes tcp, udp or both apart.
func protocols(p string) []string {
	if p == "both" {
		return []string{"tcp", "udp"}
	}
	return []string{p}
}

// opening is something a game is about to open.
type opening struct {
	port     int
	protocol string // tcp or udp
	strict   bool   // without SO_REUSEADDR (template.Port.MustBeFree)
	needed   bool   // nobody can join without it, as far as the template tells
}

func openings(spec nodeapi.ServerSpec) (list []opening) {
	for i, p := range spec.Ports {
		var known template.Port
		if at := slices.IndexFunc(spec.Template.Ports, func(t template.Port) bool { return t.Name == p.Name }); at >= 0 {
			known = spec.Template.Ports[at]
		}
		for _, protocol := range protocols(p.Protocol) {
			list = append(list, opening{port: p.Port, protocol: protocol, strict: known.MustBeFree,
				needed: known.MustBeFree || i == 0 && (p.Protocol != "both" || known.Listens == "both" || known.Listens == protocol)})
		}
	}
	return list
}

// awaitPorts holds a start back until the game can open its ports. What stands
// in the way are mostly connections that ended and that the system remembers
// for a while (TIME_WAIT). On Linux they only let a new listener pass when it and
// the one they belonged to both set SO_REUSEADDR. So most games wait for nothing
// when they restart, unless a game that does not set it had the port before them.
// Some games do not notice that they failed, and would run without anybody ever
// getting in.
func (s *server) awaitPorts(ctx context.Context, spec nodeapi.ServerSpec) error {
	list := openings(spec)
	told := false
	begin, held := time.Now(), time.Time{}
	for {
		at := slices.IndexFunc(list, func(o opening) bool { return taken(ctx, o) })
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if at < 0 {
			return nil
		}
		o := list[at]
		holder := s.holder(ctx, o)
		if holder == "" {
			held = time.Time{}
		} else if held.IsZero() {
			held = time.Now()
		}
		switch over := time.Since(begin) >= s.n.portPatience || holder != "" && time.Since(held) >= lastBreath; {
		case over && o.needed:
			return portTaken{o.port, holder, s.n.portPatience}
		case over: // it may not even use this one
			s.say(fmt.Sprintf("Port %d (%s) is used by %s. The game starts, but has to do without it.",
				o.port, strings.ToUpper(o.protocol), cmpOr(holder, "connections that do not end")))
			list = slices.Delete(list, at, at+1)
			continue
		case holder == "" && !told:
			told = true
			s.heldBack("waiting", begin)
			defer func() { s.heldBack("waited", begin) }()
			s.say(fmt.Sprintf("Waiting for port %d to become free. After players were on, that takes about a minute.", o.port))
		}
		pause(ctx, 250*time.Millisecond)
	}
}

// holder names who has a port that is taken, or "" when it is nobody any more.
func (s *server) holder(ctx context.Context, o opening) string {
	if o.protocol == "tcp" { // over UDP there is nothing that could be left
		if open, _ := listens(ctx, o.protocol, o.port); !open {
			return ""
		}
	}
	for _, other := range s.n.list() {
		if other == s {
			continue
		}
		other.mu.Lock()
		op := other.saved.Op // which may have started before its ports were changed
		has := op != nil && slices.ContainsFunc(op.Ports, func(p api.ServerPort) bool { return p.Port == o.port }) ||
			other.sleeper != nil && other.queryPort() == o.port
		other.mu.Unlock()
		if has {
			return "another game server of this machine"
		}
	}
	return "another program"
}

// taken tries what the game is about to do: open the port on all addresses.
// Only "in use" counts. Whatever else goes wrong here may go well in the game.
func taken(ctx context.Context, o opening) bool {
	var lc net.ListenConfig // it sets SO_REUSEADDR for TCP where that is about old connections, so not on Windows
	if o.strict {
		lc.Control = withoutReuse
	}
	lc.SetMultipathTCP(false)
	address := ":" + strconv.Itoa(o.port)
	for _, network := range []string{o.protocol, o.protocol + "4"} { // IPv6 and IPv4 at once, then IPv4 alone
		var c io.Closer
		var err error
		if o.protocol == "udp" {
			c, err = lc.ListenPacket(ctx, network, address)
		} else {
			c, err = lc.Listen(ctx, network, address)
		}
		if err == nil {
			c.Close()
		} else if errors.Is(err, platform.ErrInUse) {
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
	if op.Kind != shim.KindRun {
		return
	}
	if len(want) == 0 {
		s.noteStart(func(st *nodeapi.Start) { st.Check = "nothing" })
		return
	}
	if op.ClosedPort == 0 {
		s.noteStart(func(st *nodeapi.Start) { st.Check = "unfinished" })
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
		if port == 0 {
			s.noteStart(func(st *nodeapi.Start) { st.Check = "passed" })
		} else if port == before && protocol != op.ClosedProtocol { // an older node did not note it
			op.ClosedProtocol = protocol
			s.save()
			s.publish()
		}
		return port != 0
	case port == 0:
		s.note(fmt.Sprintf("Port %d is open now, so players can join.", before))
	default:
		s.note(fmt.Sprintf("Players cannot join: the game says it is ready, but it does not listen on port %d (%s). "+
			"Restart the server. If that does not help, look for an error above.", port, strings.ToUpper(protocol)))
		s.n.log.Warn("a game does not listen on its port", "server", s.id, "port", port, "protocol", protocol)
	}
	op.ClosedPort, op.ClosedProtocol = port, protocol
	s.noteStart(func(st *nodeapi.Start) { st.Check = map[bool]string{true: "passed", false: "closed"}[port == 0] })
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
