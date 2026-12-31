package players

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"

	"github.com/df-mc/go-nethernet"
	"github.com/df-mc/go-nethernet/endpoint"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// Since 1.26 players of Minecraft: Bedrock Edition come over NetherNet: an HTTP
// request over TCP to the port of the server exchanges what both sides need for
// WebRTC, which then runs over UDP. gophertunnel does all of that.

// AskBedrock does what the server list of the game does: over TCP, because a
// server that only answers over UDP cannot be joined.
func AskBedrock(ctx context.Context, address string) (string, error) {
	s, err := endpoint.NewClient().Status(ctx, "http://"+address)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%+v", s), nil
}

// BedrockClient is a player without an Xbox account.
type BedrockClient struct {
	presence
	Name string
	// Offered are the addresses that the server named for UDP.
	Offered []string

	conn   *minecraft.Conn
	listed bool
}

// onlyThere plays somebody far away, for whom nothing leads to the server but
// the address they were given. The two sides tell each other where they can be
// reached; on one machine that always finds a way, which would hide a port that
// is closed for everybody else.
type onlyThere struct {
	*endpoint.Client
	host, port string
	offered    *[]string // what the server said, for the error
}

func (o onlyThere) Signal(ctx context.Context, s *nethernet.Signal) error {
	hidden := *s // the server cannot call a player at home
	hidden.Data = keepCandidates(s.Data, func(_, _ string) bool { return false })
	return o.Client.Signal(ctx, &hidden)
}

func (o onlyThere) Notify(n nethernet.Notifier) (stop func()) {
	return o.Client.Notify(answers{n, o})
}

type answers struct {
	nethernet.Notifier
	to onlyThere
}

func (a answers) NotifySignal(s *nethernet.Signal) bool {
	seen := *s
	seen.Data = keepCandidates(s.Data, func(host, port string) bool {
		// A server never names 127.0.0.1, so then any address of the machine will do.
		return port == a.to.port && (host == a.to.host || a.to.host == "127.0.0.1")
	})
	for line := range strings.Lines(s.Data) {
		if f := strings.Fields(line); strings.HasPrefix(line, "a=candidate:") && len(f) > 5 {
			*a.to.offered = append(*a.to.offered, net.JoinHostPort(f[4], f[5]))
		}
	}
	return a.Notifier.NotifySignal(&seen)
}

// keepCandidates leaves out addresses: a=candidate:ID 1 udp PRIORITY HOST PORT typ host …
func keepCandidates(sdp string, keep func(host, port string) bool) string {
	var out strings.Builder
	for line := range strings.Lines(sdp) {
		if f := strings.Fields(line); strings.HasPrefix(line, "a=candidate:") && (len(f) < 6 || !keep(f[4], f[5])) {
			continue
		}
		out.WriteString(line)
	}
	return out.String()
}

// JoinBedrock logs in and returns when the player stands in the world
// and is in the list of players. It uses no port but the one in the address,
// over TCP and UDP.
func JoinBedrock(ctx context.Context, address, name string) (*BedrockClient, error) {
	d := minecraft.Dialer{
		IdentityData: login.IdentityData{DisplayName: name, Identity: uuid.NewString()},
		ErrorLog:     slog.New(slog.DiscardHandler),
		// The address is the one a player typed. A server that names another
		// port in its answer must not lead us there unnoticed.
		DisablePortFollowing: true,
	}
	var offered []string
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	conn, err := d.DialContextNetwork(ctx, minecraft.NetherNet{Signaling: onlyThere{endpoint.NewClient(), host, port, &offered}}, "http://"+address)
	if err != nil {
		return nil, fmt.Errorf("login: %w (for UDP the server named %q)", err, offered)
	}
	if err := conn.DoSpawnContext(ctx); err != nil {
		conn.Close()
		return nil, fmt.Errorf("spawn: %w", err)
	}
	c := &BedrockClient{Name: name, Offered: offered, conn: conn}
	go c.play()
	if err := c.until(ctx, "the player list", func() bool { return c.listed }); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

func (c *BedrockClient) play() {
	for c.Err() == nil {
		p, err := c.conn.ReadPacket()
		c.update(func() {
			c.ended = err
			switch p := p.(type) {
			case *packet.PlayerList:
				for _, e := range p.Entries {
					c.listed = c.listed || e.Username == c.Name
				}
			case *packet.Text:
				c.heard = append(c.heard, p.SourceName+": "+p.Message)
			case *packet.Disconnect:
				c.ended = errors.New("disconnected: " + p.Message)
			}
		})
	}
}

// Say writes in the chat.
func (c *BedrockClient) Say(message string) error {
	return c.conn.WritePacket(&packet.Text{TextType: packet.TextTypeChat, SourceName: c.Name, Message: message})
}

// Close leaves the game.
func (c *BedrockClient) Close() error { return c.conn.Close() }
