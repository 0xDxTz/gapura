package joins

import (
	"fmt"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/tests/joins/players"
)

func terraria(template string, port int) game {
	return game{
		template: template, memory: 1536, port: port, uncounted: true,
		variables: map[string]string{"SERVER_PASSWORD": "only for tests"},
		join: func(t testing.TB, s *server, address, name string) (player, error) {
			c, err := players.JoinTerraria(soon(t, 60*time.Second), address, name, "only for tests")
			if err != nil {
				return nil, err
			}
			t.Logf("%s came with release %d", name, c.Release)
			return c, nil
		},
	}
}

func TestTerraria(t *testing.T) {
	needPanel(t)
	everyday(t, startPanel(t), terraria("terraria", 22820))
}

func TestTShock(t *testing.T) {
	needPanel(t)
	everyday(t, startPanel(t), terraria("terraria-tshock", 22840))
}

func TestMumble(t *testing.T) {
	needPanel(t)
	everyday(t, startPanel(t), game{
		template: "mumble", portName: "voice", memory: 256, port: 22860, uncounted: true,
		variables: map[string]string{"SERVER_PASSWORD": "only for tests"},
		join: func(t testing.TB, s *server, address, name string) (player, error) {
			c, err := players.JoinMumble(soon(t, 20*time.Second), address, name, "only for tests")
			if err != nil {
				return nil, err
			}
			// Voice goes over UDP, so that has to be open too.
			on, slots, err := players.PingMumble(soon(t, 5*time.Second), address)
			if err != nil {
				c.Close()
				return nil, err
			}
			t.Logf("%d of %d are on, says the answer over UDP", on, slots)
			return c, nil
		},
	})
}

func TestLuanti(t *testing.T) {
	needPanel(t)
	visitors := 0
	everyday(t, startPanel(t), game{
		template: "luanti", memory: 768, port: 22880, uncounted: true,
		join: func(t testing.TB, s *server, address, name string) (player, error) {
			// Always somebody new: who was there before would need the password
			// exchange of the game.
			visitors++
			c, err := players.JoinLuanti(soon(t, 40*time.Second), address, fmt.Sprint(name, visitors))
			if err != nil {
				return nil, err
			}
			return c, nil
		},
	})
}
