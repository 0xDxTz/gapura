package node

import (
	"encoding/json"
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

// guests knows whom a sleeping Minecraft server would let in, so that a
// stranger does not wake it only to be turned away. Names are not verified
// while it sleeps; the real check is the server's own, after it started.
//
// When in doubt it says yes: a server that nobody can wake is worse than one
// that starts for nothing. It has its own lock and never takes the server's,
// because it is asked by connections that closing the listener waits for.
type guests struct {
	mu     sync.Mutex
	vol    volume.Volume
	forced map[string]string // what the next start writes into server.properties
	fill   map[string]string // and what it writes only when the file says nothing
	seen   [3]stamp
	names  map[string]bool // nil = everybody
}

type stamp struct {
	size     int64
	modified time.Time
}

const (
	maxProperties = 256 << 10
	maxGuestList  = 1 << 20
)

func (g *guests) set(vol volume.Volume, forced, fill map[string]string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.vol, g.forced, g.fill = vol, forced, fill
	g.seen = [3]stamp{} // read again at the next visit
}

// mayWake reports whether a player of this name is worth starting for. The
// files are only read again when they changed.
func (g *guests) mayWake(name string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	dir, err := volume.Open(g.vol)
	if err != nil {
		return true
	}
	defer dir.Close()

	var files [3]*os.File
	var now [3]stamp
	for i, file := range []string{"server.properties", "whitelist.json", "ops.json"} {
		f, info, err := dir.OpenFile(file, os.O_RDONLY)
		if err != nil {
			continue // its stamp stays zero, its content missing
		}
		defer f.Close()
		files[i], now[i] = f, stamp{info.Size(), info.ModTime()}
	}
	if now != g.seen || now == ([3]stamp{}) {
		g.seen, g.names = now, g.read(files)
	}
	return g.names == nil || g.names[strings.ToLower(name)]
}

func (g *guests) read(files [3]*os.File) map[string]bool {
	props := readProperties(files[0])
	on := func(key string) bool { return strings.EqualFold(setting(key, g.forced, props, g.fill), "true") }
	if !on("white-list") && !on("enforce-whitelist") {
		return nil
	}
	names := map[string]bool{}
	for _, f := range files[1:] {
		var list []struct {
			Name string `json:"name"`
		}
		b, ok := readSmall(f, maxGuestList)
		if !ok || json.Unmarshal(b, &list) != nil {
			return nil
		}
		for _, p := range list {
			names[strings.ToLower(p.Name)] = true
		}
	}
	return names
}

func readProperties(f *os.File) map[string]string {
	props := map[string]string{}
	if b, ok := readSmall(f, maxProperties); ok {
		for line := range strings.Lines(string(b)) {
			if key, value, ok := strings.Cut(line, "="); ok {
				props[strings.TrimSpace(key)] = strings.TrimSpace(value)
			}
		}
	}
	return props
}

// setting is the first value that one of them has for key.
func setting(key string, from ...map[string]string) string {
	for _, m := range from {
		if value, ok := m[key]; ok {
			return value
		}
	}
	return ""
}

func readSmall(f *os.File, limit int64) ([]byte, bool) {
	if f == nil {
		return nil, false
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	return b, err == nil && int64(len(b)) <= limit
}

// nextProperties is what a start would write into server.properties, always
// and only where nothing is. A setting changed while the server sleeps is
// there before it is in the file. Called with s.mu held.
func (s *server) nextProperties() (forced, fill map[string]string) {
	for _, f := range s.spec.Template.Files {
		if path.Clean("/"+f.Path) == "/server.properties" {
			forced, fill = f.Pending(variables(s.spec), lastWritten(s.saved.Written, f))
		}
	}
	return forced, fill
}

// allowList tells whether the server was last set to let in only listed players.
// While the game runs that is in its file: Java Edition writes "whitelist on" into
// it at once. Bedrock Edition does not, so for it this is what it started with.
// Before the next start, what that start would write counts too.
func (s *server) allowList() (out nodeapi.AllowList) {
	s.mu.Lock()
	key := s.spec.Template.AllowListKey()
	vol := volume.Volume{Dir: s.volumeDir(), Chown: s.saved.UID != 0, UID: s.saved.UID, GID: s.saved.UID}
	var forced, fill map[string]string
	if op := s.saved.Op; op == nil || op.Kind != shim.KindRun {
		forced, fill = s.nextProperties()
	}
	s.mu.Unlock()
	if key == "" {
		return out
	}
	props := map[string]string{}
	if dir, err := volume.Open(vol); err == nil {
		defer dir.Close()
		if f, _, err := dir.OpenFile("server.properties", os.O_RDONLY); err == nil {
			defer f.Close()
			props = readProperties(f)
		}
	}
	switch strings.ToLower(setting(key, forced, props, fill)) {
	case "true":
		out.State = "on"
	case "false":
		if !strings.EqualFold(setting("enforce-whitelist", forced, props, fill), "true") { // what that means alone is not clear
			out.State = "off"
		}
	}
	return out
}
