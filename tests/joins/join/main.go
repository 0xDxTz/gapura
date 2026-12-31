// Command join tries to get into a server that runs, the way a player does, and
// says how far that went. The workflow "Verify templates" uses it.
//
//	join -template valheim -host 192.0.2.7 -port game=2456 -port query=2457
//
// It prints one line for each proof. "JOINED" means that a client was in the
// game and talked, "ANSWERED" that the game itself answered what its real client
// sends first. It fails when a server does less than that game is known for.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/0xDxTz/gapura/tests/joins/players"
)

type ports map[string]string

func (p ports) String() string { return "" }
func (p ports) Set(s string) error {
	name, port, ok := strings.Cut(s, "=")
	if !ok {
		return errors.New("must look like game=25565")
	}
	p[name] = port
	return nil
}

type player interface {
	Say(message string) error
	Hear(ctx context.Context, message string) error
	Close() error
}

type tour struct {
	host, password, java, cache string
	ports                       ports
}

func (t tour) at(port string) string { return t.host + ":" + t.ports[port] }

func main() {
	t := tour{ports: ports{}}
	template := flag.String("template", "", "the template of the server")
	flag.StringVar(&t.host, "host", "127.0.0.1", "where it runs")
	flag.Var(t.ports, "port", "`name=number`, as the template calls its ports; can be repeated")
	flag.StringVar(&t.password, "password", "", "of the server")
	flag.StringVar(&t.java, "java", "java", "a Java that is new enough for the version of Minecraft")
	flag.StringVar(&t.cache, "cache", os.TempDir(), "where downloads stay")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	proof, err := t.visit(ctx, *template)
	for _, p := range proof {
		fmt.Println(p)
	}
	if err != nil {
		fmt.Println("FAILED:", err)
		os.Exit(1)
	}
}

func (t tour) visit(ctx context.Context, template string) ([]string, error) {
	switch template {
	case "minecraft-paper", "minecraft-vanilla", "minecraft-fabric", "minecraft-forge", "minecraft-neoforge", "minecraft-purpur":
		st, err := players.AskJava(ctx, t.at("game"))
		if err != nil {
			return nil, err
		}
		v, err := players.LoadJavaVersion(ctx, st.Release(), t.java, t.cache)
		if err != nil {
			return nil, err
		}
		return meet(ctx, "version "+st.Version.Name, func(ctx context.Context, name string) (player, error) {
			return players.JoinJava(ctx, t.at("game"), name, v)
		})
	case "minecraft-velocity": // nobody gets in without servers behind it; TestVelocity has one
		st, err := players.AskJava(ctx, t.at("game"))
		if err != nil {
			return nil, err
		}
		return []string{"ANSWERED: the server list shows " + st.Version.Name}, nil
	case "minecraft-bedrock":
		st, err := players.AskBedrock(ctx, t.at("game"))
		if err != nil {
			return nil, err
		}
		return meet(ctx, st, func(ctx context.Context, name string) (player, error) {
			return players.JoinBedrock(ctx, t.at("game"), name)
		})
	case "terraria", "terraria-tshock":
		return meet(ctx, "its own protocol", func(ctx context.Context, name string) (player, error) {
			return players.JoinTerraria(ctx, t.at("game"), name, t.password)
		})
	case "mumble":
		on, slots, err := players.PingMumble(ctx, t.at("voice"))
		if err != nil {
			return nil, err
		}
		return meet(ctx, fmt.Sprintf("%d of %d on, says the answer over UDP; voice was not tried", on, slots), func(ctx context.Context, name string) (player, error) {
			return players.JoinMumble(ctx, t.at("voice"), name, t.password)
		})
	case "luanti":
		return meet(ctx, "its own protocol", func(ctx context.Context, name string) (player, error) {
			return players.JoinLuanti(ctx, t.at("game"), fmt.Sprint(name, time.Now().Unix()%1e6))
		})
	case "factorio":
		return t.knock(ctx, "game", players.FactorioInfo)
	case "satisfactory":
		return t.knock(ctx, "game", players.SatisfactoryState)
	case "valheim":
		return t.knock(ctx, "game", players.SteamSockets, "query")
	case "rust":
		return t.knock(ctx, "game", players.RakNet, "query")
	case "palworld":
		return t.knock(ctx, "game", players.Unreal)
	case "ark-survival-evolved":
		// Its old Unreal Engine has no such first packet, so the port of the
		// players stays without proof.
		return t.knock(ctx, "", players.FirstPacket{}, "query")
	case "garrys-mod", "counter-strike-2", "project-zomboid", "seven-days-to-die": // one port for players and the server list
		return t.knock(ctx, "", players.FirstPacket{}, "game")
	}
	return nil, fmt.Errorf("nobody knows how to get into %q", template)
}

// meet has two people come in and talk to each other.
func meet(ctx context.Context, what string, join func(ctx context.Context, name string) (player, error)) ([]string, error) {
	enter := func(name string) (player, error) {
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		p, err := join(ctx, name)
		if err != nil && strings.Contains(err.Error(), "Connection throttled") {
			time.Sleep(5 * time.Second) // Paper's rule for two people from one address
			p, err = join(ctx, name)
		}
		if err != nil {
			return nil, fmt.Errorf("%s did not get in: %w", name, err)
		}
		return p, nil
	}
	ada, err := enter("Ada")
	if err != nil {
		return nil, err
	}
	defer ada.Close()
	bob, err := enter("Bob")
	if err != nil {
		return nil, err
	}
	defer bob.Close()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := ada.Say("hello from Ada"); err != nil {
		return nil, err
	}
	if err := bob.Hear(ctx, "hello from Ada"); err != nil {
		return nil, err
	}
	return []string{"JOINED: two clients got in and one heard the other (" + what + ")"}, nil
}

// knock sends the first packet of a connection to one port, and asks others
// what the list of servers on Steam asks.
func (t tour) knock(ctx context.Context, port string, first players.FirstPacket, queries ...string) ([]string, error) {
	var proof []string
	var errs []error
	if port != "" {
		begin := time.Now()
		b, err := first.Knock(ctx, t.at(port))
		// Satisfactory says that it is ready before it has loaded its world.
		for err != nil && time.Since(begin) < 2*time.Minute {
			b, err = first.Knock(ctx, t.at(port))
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("port %s, %s: %w", port, first.Name, err))
		} else {
			proof = append(proof, fmt.Sprintf("ANSWERED: port %s, %s, with %d bytes, after %s", port, first.Name, len(b), time.Since(begin).Round(time.Second)))
		}
	}
	for _, port := range queries {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		st, err := players.AskSource(ctx, t.at(port))
		cancel()
		if err != nil {
			errs = append(errs, fmt.Errorf("port %s, the question of the server list: %w", port, err))
			continue
		}
		proof = append(proof, "ANSWERED: port "+port+", the question of the server list: "+st)
	}
	return proof, errors.Join(errs...)
}
