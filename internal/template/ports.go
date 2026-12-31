package template

import (
	"slices"
	"strings"
)

// adminNames are parts of port names that stand for running a server. Imported
// eggs and servers that are older than Port.Internal only have the name.
var adminNames = []string{"rcon", "telnet", "rest", "api", "admin", "web", "http", "https", "console", "dashboard", "panel", "ssh", "sftp", "ftp", "mysql", "db", "metrics"}

// ForPlayers tells whether people who play need this port. When in doubt it
// says no: a game that misses a port shows it, an open rcon port does not.
func (t Template) ForPlayers(name, protocol string) bool {
	if len(t.Ports) > 0 && t.Ports[0].Name == name {
		return true
	}
	for _, p := range t.Ports {
		if p.Name == name && p.Internal {
			return false
		}
	}
	// TeamSpeak and others call an admin console over TCP "query"; the queries of
	// server lists use UDP.
	if name == "query" && protocol == "tcp" {
		return false
	}
	return !slices.ContainsFunc(strings.Split(name, "_"), func(part string) bool { return slices.Contains(adminNames, part) })
}

// Follows tells whether the port keeps a fixed distance to the first one.
func (t Template) Follows(name string) bool {
	return slices.ContainsFunc(t.Ports, func(p Port) bool { return p.Name == name && p.Offset != 0 })
}
