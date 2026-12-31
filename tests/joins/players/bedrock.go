package players

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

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

	conn   *minecraft.Conn
	listed bool
}

// JoinBedrock logs in and returns when the player stands in the world
// and is in the list of players.
func JoinBedrock(ctx context.Context, address, name string) (*BedrockClient, error) {
	d := minecraft.Dialer{
		IdentityData: login.IdentityData{DisplayName: name, Identity: uuid.NewString()},
		ErrorLog:     slog.New(slog.DiscardHandler),
		// The address is the one a player typed. A server that names another
		// port in its answer must not lead us there unnoticed.
		DisablePortFollowing: true,
	}
	conn, err := d.DialContextNetwork(ctx, minecraft.NetherNet{Signaling: endpoint.NewClient()}, "http://"+address)
	if err != nil {
		return nil, fmt.Errorf("login: %w", err)
	}
	if err := conn.DoSpawnContext(ctx); err != nil {
		conn.Close()
		return nil, fmt.Errorf("spawn: %w", err)
	}
	c := &BedrockClient{Name: name, conn: conn}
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
