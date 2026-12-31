package template

import (
	"slices"
	"strings"
)

// adminNames are parts of port names that stand for running a server. Imported
// eggs and servers that are older than Port.Internal only have the name.
var adminNames = []string{"rest", "api", "http", "https", "dashboard", "panel", "ftp", "mysql", "db", "metrics"}

// adminWords say the same anywhere in a name: txadmin, webrcon.
var adminWords = []string{"admin", "console", "rcon", "sftp", "ssh", "telnet", "web"}

// PlayerProtocol is what of a port people who play need: its protocol, one of
// the two, or "".
func (t Template) PlayerProtocol(name, protocol string) string {
	if !t.ForPlayers(name, protocol) {
		return ""
	}
	if name == "query" && protocol == "both" && (len(t.Ports) == 0 || t.Ports[0].Name != name) {
		return "udp"
	}
	return protocol
}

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
	return !slices.ContainsFunc(adminWords, func(word string) bool { return strings.Contains(name, word) }) &&
		!slices.ContainsFunc(strings.Split(name, "_"), func(part string) bool { return slices.Contains(adminNames, part) })
}

// WithPortsOf returns a copy that knows about its ports what a newer version of
// the same template says about how the game opens them.
func (t Template) WithPortsOf(newer Template) Template {
	t.Ports = slices.Clone(t.Ports)
	for i, p := range t.Ports {
		for _, n := range newer.Ports {
			if n.Name == p.Name && n.Protocol == p.Protocol {
				t.Ports[i].Listens, t.Ports[i].MustBeFree = n.Listens, n.MustBeFree
			}
		}
	}
	return t
}

// Follows tells whether the port keeps a fixed distance to the first one.
func (t Template) Follows(name string) bool {
	return slices.ContainsFunc(t.Ports, func(p Port) bool { return p.Name == name && p.Offset != 0 })
}
