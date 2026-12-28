package node

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/0xDxTz/game-panel/internal/node/volume"
	"github.com/0xDxTz/game-panel/internal/template"
)

func TestGuests(t *testing.T) {
	const (
		on     = "#Minecraft server properties\nmotd=a=b\nwhite-list=true\n"
		listed = `[{"uuid":"0-0","name":"Dxtz"}]`
		ops    = `[{"uuid":"0-1","name":"Admin","level":4}]`
	)
	for name, tc := range map[string]struct {
		props, whitelist, ops string // "" = no such file
		forced                map[string]string
		yes, no               string
	}{
		"listed, any case":          {on, listed, ops, nil, "dXTZ Admin", "Stranger"},
		"enforced only":             {"enforce-whitelist = TRUE\r\n", listed, "[]", nil, "Dxtz", "Admin"},
		"empty list":                {on, "[]", ops, nil, "Admin", "Dxtz"},
		"off":                       {"white-list=false\n", listed, ops, nil, "Stranger", ""},
		"no properties":             {"", listed, ops, nil, "Stranger", ""},
		"no whitelist":              {on, "", ops, nil, "Stranger", ""},
		"no operators":              {on, listed, "", nil, "Stranger", ""},
		"broken whitelist":          {on, `[{"name":`, ops, nil, "Stranger", ""},
		"huge whitelist":            {on, listed + strings.Repeat(" ", maxGuestList), ops, nil, "Stranger", ""},
		"turned on in the settings": {"white-list=false\n", listed, ops, map[string]string{"white-list": "true"}, "Dxtz", "Stranger"},
		"turned off there":          {on, listed, ops, map[string]string{"white-list": "false"}, "Stranger", ""},
	} {
		dir := t.TempDir()
		for file, text := range map[string]string{"server.properties": tc.props, "whitelist.json": tc.whitelist, "ops.json": tc.ops} {
			if text != "" {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
		var g guests
		g.set(volume.Volume{Dir: dir}, tc.forced)
		for range 2 { // fresh, and from memory
			for _, player := range strings.Fields(tc.yes) {
				if !g.mayWake(player) {
					t.Errorf("%s: %s may not wake it", name, player)
				}
			}
			for _, player := range strings.Fields(tc.no) {
				if g.mayWake(player) {
					t.Errorf("%s: %s may wake it", name, player)
				}
			}
		}
	}
}

// A game controls these files. They can neither block the node nor lead it out.
func TestGuestsHostileFiles(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "whitelist.json")
	os.WriteFile(outside, []byte(`[]`), 0o600)
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("white-list=true"), 0o600)
	os.WriteFile(filepath.Join(dir, "ops.json"), []byte(`[]`), 0o600)
	list := filepath.Join(dir, "whitelist.json")
	var g guests
	g.set(volume.Volume{Dir: dir}, nil)
	answer := func() bool {
		t.Helper()
		done := make(chan bool, 1)
		go func() { done <- g.mayWake("dxtz") }()
		select {
		case yes := <-done:
			return yes
		case <-time.After(5 * time.Second):
			t.Fatal("blocked")
			return false
		}
	}
	if err := unix.Mkfifo(list, 0o600); err != nil {
		t.Fatal(err)
	}
	if !answer() {
		t.Error("a pipe counts as unreadable")
	}
	os.Remove(list)
	os.Symlink(outside, list)
	if !answer() {
		t.Error("a link that leads out was followed")
	}
	os.Remove(list)
	os.WriteFile(list, []byte(`[]`), 0o600)
	if answer() {
		t.Error("the new list was not read")
	}
	os.WriteFile(list, []byte(`[{"name":"dxtz"}]`), 0o600)
	if !answer() {
		t.Error("the change was not noticed")
	}
}

func TestOnlyInvitedPlayersWake(t *testing.T) {
	const port = 22408
	h := start(t, t.TempDir(), "")
	defer h.finish()
	id := newID("invited")
	sp := javaSpec(t, id, port)
	sp.Template.Files = []template.ConfigFile{{Path: "server.properties", Format: "properties", Create: true, Set: map[string]string{"white-list": "{{WHITELIST}}"}}}
	sp.Template.Variables = []template.Variable{{Key: "WHITELIST", Name: "Only invited players", Type: "bool", Default: "false"}}
	sp.Variables = map[string]string{"WHITELIST": "true"}
	h.create(sp)
	h.power(id, "start") // writes server.properties
	h.waitState(id, running)
	h.power(id, "stop")
	h.waitState(id, offline)
	list := h.n.path("volumes", id, "whitelist.json")
	os.WriteFile(list, []byte(`[]`), 0o600)
	os.WriteFile(h.n.path("volumes", id, "ops.json"), []byte(`[]`), 0o600)
	h.doze(id)
	const no = "You are not white-listed on this server!"
	if got := join(t, port, "dxtz"); got != no {
		t.Errorf("told %q", got)
	}
	os.WriteFile(list, []byte(`[{"name":"DXTZ"}]`), 0o600) // edited in the file manager
	if got := join(t, port, "dxtz"); !strings.Contains(got, "Join once more") {
		t.Errorf("told %q", got)
	}
	if got := join(t, port, "Stranger"); got != no {
		t.Errorf("told %q", got)
	}
	h.waitState(id, sleeping)
	sp.Variables = map[string]string{"WHITELIST": "false"} // in the settings, not yet in the file
	h.must("PUT", "/v1/servers/"+id, sp)
	join(t, port, "Stranger")
	join(t, port, "Stranger")
	h.waitState(id, running)
}
