package node

import (
	"encoding/json"
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/game-panel/internal/node/volume"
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
	props := map[string]string{}
	if b, ok := readSmall(files[0], maxProperties); ok {
		for line := range strings.Lines(string(b)) {
			if key, value, ok := strings.Cut(line, "="); ok {
				props[strings.TrimSpace(key)] = strings.TrimSpace(value)
			}
		}
	}
	on := func(key string) bool {
		value, ok := g.forced[key]
		if !ok {
			value, ok = props[key]
		}
		if !ok {
			value = g.fill[key]
		}
		return strings.EqualFold(value, "true")
	}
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
