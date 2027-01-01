package joins

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/tests/joins/players"
)

const (
	beforeMove = "1.21.11" // the last release with DIM-1 and DIM1
	afterMove  = "26.3"    // folders of 26.1 and later, and there is a stable Paper
	seed       = "-4172144997902289642"
)

// What we leave in every dimension, and how the game names it.
var marks = []struct{ dimension, at, block string }{
	{"overworld", "40 100 8", "diamond_block"},
	{"the_nether", "24 100 8", "gold_block"},
	{"the_end", "104 100 8", "emerald_block"},
}

// ask types a command and waits for its answer.
func (s *server) ask(command string, want ...string) {
	s.p.t.Helper()
	from := len(s.console())
	s.command(command)
	s.says(from, 20*time.Second, want...)
}

// typed is a server with a console, here or on another panel.
type typed interface {
	command(line string)
	console() []string
	ask(command string, want ...string)
}

func leaveMarks(t testing.TB, s typed) {
	t.Helper()
	for _, m := range marks {
		xz := strings.Fields(m.at)
		s.ask(fmt.Sprintf("execute in minecraft:%s run forceload add %s %s", m.dimension, xz[0], xz[2]), "force loaded")
	}
	for _, m := range marks {
		eventually(t, time.Minute, 200*time.Millisecond, "a block in "+m.dimension, func() error {
			s.command(fmt.Sprintf("execute in minecraft:%s run setblock %s minecraft:%s", m.dimension, m.at, m.block))
			s.command(fmt.Sprintf("execute in minecraft:%s if block %s minecraft:%s run say placed in %s", m.dimension, m.at, m.block, m.dimension))
			time.Sleep(time.Second)
			if !strings.Contains(strings.Join(s.console(), "\n"), "placed in "+m.dimension) {
				return errors.New("not yet")
			}
			return nil
		})
	}
}

func findMarks(s typed) {
	for _, m := range marks {
		s.ask(fmt.Sprintf("execute in minecraft:%s if block %s minecraft:%s run say still in %s", m.dimension, m.at, m.block, m.dimension), "still in "+m.dimension)
	}
}

// world plays on a new server and returns its worlds as a zip.
func (p *panel) world(template, version, java string, port int) []byte {
	p.t.Helper()
	s := p.create(template, "game", port, map[string]string{"EULA": "true", "ONLINE_MODE": "false", "VERSION": version, "JAVA_VERSION": java}, 2048)
	if err := os.WriteFile(s.volume("server.properties"), []byte("level-seed="+seed+"\nview-distance=4\nsimulation-distance=4\n"), 0o644); err != nil {
		p.t.Fatal(err)
	}
	s.startUp()
	s.ask("seed", "Seed: [", seed)
	s.command("setworldspawn 40 90 56")
	leaveMarks(p.t, s)
	ada := enterJava(p, s, "Ada")
	s.ask("give Ada minecraft:netherite_ingot 7", "Gave 7")
	ada.Close()
	s.counts(0)
	s.shutDown()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, dir := range []string{"world", "world_nether", "world_the_end", "plugins"} {
		if _, err := os.Stat(s.volume(dir)); err != nil {
			continue
		}
		if err := filepath.WalkDir(s.volume(dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(s.volume(), path)
			if err != nil {
				return err
			}
			w, err := zw.Create("My server/" + filepath.ToSlash(rel))
			if err != nil {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(w, f)
			return err
		}); err != nil {
			p.t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		p.t.Fatal(err)
	}
	p.api("DELETE", "/servers/"+s.ID, nil, nil)
	return b.Bytes()
}

func enterJava(p *panel, s *server, name string) player {
	p.t.Helper()
	return java("", 0).enter(p.t, s, s.address(), name)
}

type uploaded struct {
	State, Step, Error string
	Revision           string
	ServerID           string `json:"server_id"`
	Preview            struct {
		Name, Version string
		Nether, End   bool
		Players       struct {
			ByName int `json:"by_name"`
		}
		DataPackCount int `json:"data_pack_count"`
		Targets       []struct{ Problem string }
	}
}

func (p *panel) upload(b []byte) (w uploaded, err error) {
	req, err := http.NewRequest("PUT", p.url+"/api/world", bytes.NewReader(b))
	if err != nil {
		return w, err
	}
	req.Header.Set("Authorization", "Bearer "+p.key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return w, err
	}
	defer res.Body.Close()
	if b, _ = io.ReadAll(res.Body); res.StatusCode != 200 {
		return w, fmt.Errorf("%s: %s", res.Status, b)
	}
	return w, json.Unmarshal(b, &w)
}

// A world from before 26.1 and one from after go to Vanilla and Paper. The
// buildings in all three dimensions, spawn, seed, things and version stay.
func TestWorlds(t *testing.T) {
	needMinecraft(t)
	p := startPanel(t)
	port := 22800
	for _, from := range []struct{ template, version, java string }{
		{"minecraft-vanilla", beforeMove, "21"}, {"minecraft-vanilla", afterMove, "25"},
		{"minecraft-paper", beforeMove, "21"}, {"minecraft-paper", afterMove, "25"},
	} {
		var world []byte
		p.step("play on "+from.template+" "+from.version, func(t testing.TB) {
			world = p.world(from.template, from.version, from.java, port)
			t.Logf("%d KB as zip", len(world)>>10)
		})
		port += 2
		for _, to := range []string{"minecraft-vanilla", "minecraft-paper"} {
			if world == nil {
				break
			}
			p.step(fmt.Sprintf("bring %s from %s to %s", from.version, from.template, to), func(t testing.TB) {
				w, err := p.upload(world)
				if err != nil {
					t.Fatal(err)
				}
				if v := w.Preview; v.Version != from.version || !v.Nether || !v.End || v.Players.ByName != 1 || v.DataPackCount != 0 {
					t.Errorf("the preview says %+v", v)
				}
				p.api("POST", "/world/server", map[string]any{"revision": w.Revision, "server": map[string]any{
					"name": "Brought", "template_id": to, "node_id": p.node, "ports": map[string]int{"game": port}, "limits": map[string]int{"memory_mb": 2048},
					"variables": map[string]string{"EULA": "true", "ONLINE_MODE": "false"},
				}}, nil)
				p.eventually(5*time.Minute, "the world is there", func() error {
					p.api("GET", "/world", nil, &w)
					if w.State == "ready" {
						t.Fatal(w.Error)
					}
					if w.State != "done" {
						return errors.New(w.Step)
					}
					return nil
				})
				s := &server{p: p, ID: w.ServerID}
				s.reach("offline", time.Minute)
				if _, err := os.Stat(s.volume("plugins")); err == nil {
					t.Error("plugins came along")
				}
				s.startUp()
				s.ask("seed", "Seed: [", seed)
				findMarks(s)
				st, err := players.AskJava(soon(t, 10*time.Second), s.address())
				if err != nil || st.Release() != from.version {
					t.Errorf("it runs %+v, %v", st, err)
				}
				ada := enterJava(p, s, "Ada")
				s.ask("data get entity Ada Inventory", "netherite_ingot", "7")
				ada.Close()
				// Somebody new starts where the world says.
				bob := enterJava(p, s, "Bob")
				from := len(s.console())
				s.command("execute as Bob in minecraft:overworld positioned 40 90 56 if entity @s[distance=..60] run say Bob is at the spawn")
				s.says(from, 20*time.Second, "Bob is at the spawn")
				bob.Close()
				s.shutDown()
				p.api("DELETE", "/servers/"+s.ID, nil, nil)
			})
			port += 2
		}
	}
}
