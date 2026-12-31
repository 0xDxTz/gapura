package joins

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/tests/joins/players"
)

var bedrock = game{
	template: "minecraft-bedrock", memory: 2048, port: 22700,
	variables: map[string]string{"EULA": "true", "ONLINE_MODE": "false"},
	lingers: &flaw{
		what: "Bedrock runs without its TCP port when old connections linger there; being fixed on the branch fix-bedrock-port",
		is: func(message string) bool {
			return strings.Contains(message, "connection refused") && strings.Contains(message, "Server started.") && !strings.Contains(message, "Accepting clients on")
		},
	},
	list: "There are %d/",
	// Every server also wants UDP 7551, for the list of worlds in the network.
	// At home that port may belong to the games of whoever runs this. Without
	// it the server does not tell how many are on.
	uncounted: os.Getenv("CI") == "",
	installed: func(t testing.TB, s *server) {
		if os.Getenv("CI") != "" {
			return
		}
		file := s.volume("server.properties")
		b, err := os.ReadFile(file)
		if err == nil {
			err = os.WriteFile(file, []byte(strings.Replace(string(b), "enable-lan-visibility=true", "enable-lan-visibility=false", 1)), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	},
	join: func(t testing.TB, s *server, address, name string) (player, error) {
		c, err := players.JoinBedrock(soon(t, 40*time.Second), address, name)
		if err != nil {
			return nil, err // not c, which would be a player that is nil
		}
		return c, nil
	},
}

func TestBedrock(t *testing.T) {
	needMinecraft(t)
	everyday(t, startPanel(t), bedrock)
}
