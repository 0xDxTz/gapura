package nodes

import (
	"net/netip"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

// What a node reports is stored, shown to people and sent to every open page.
// The node may be broken or in the wrong hands, so everything is cut to a size
// that an honest report never reaches.
const (
	maxAnswer = 32 << 20 // bytes of one JSON answer; a sync names every server
	maxWord   = 128      // characters of a name, version or id
	maxText   = 2000     // characters of a message
	maxList   = 100
)

var (
	// Every state of api.ServerState that a node can report; others become "unknown".
	states      = []api.ServerState{"installing", "install_failed", "offline", "starting", "running", "stopping", "crashed", "sleeping"}
	portStates  = []string{"off", "searching", "open", "direct", "none", "offline", "cgnat", "double_nat", "refused", "conflict"}
	relayStates = []string{"", "idle", "connecting", "open", "down", "token", "key", "disabled", "full", "missing"}
	gameVersion = regexp.MustCompile(`^[0-9][0-9A-Za-z.+_-]{0,31}$`)

	hexSum = regexp.MustCompile(`^[0-9a-f]{1,64}$`)
)

// tidy cleans whatever a node sent. Unknown servers stay complete: files that
// wait for their deletion are looked up in that list.
func tidy(v any) {
	switch v := v.(type) {
	case *nodeapi.Info:
		tidyInfo(&v.Info)
	case *nodeapi.SyncResponse:
		for i := range v.Servers {
			tidyStatus(&v.Servers[i])
		}
	case *nodeapi.ServerStatus:
		tidyStatus(v)
	case *nodeapi.UnpackResult:
		v.DroppedLinks = cutAll(v.DroppedLinks, maxText)
	case *nodeapi.Event:
		if v.Status != nil {
			tidyStatus(v.Status)
		}
		tidyStats(v.Stats)
		if v.Network != nil {
			tidyPorts(&v.Network.Router)
			tidyRelay(&v.Network.Relay)
		}
		if v.NodeNetwork != nil {
			tidyIP(&v.NodeNetwork.LocalIP)
			tidyPorts(&v.NodeNetwork.Router)
			if !slices.Contains(relayStates, v.NodeNetwork.Relay) {
				v.NodeNetwork.Relay = ""
			}
		}
		if b := v.Backup; b != nil {
			cut(&b.BackupID, maxWord)
			cut(&b.Error, maxText)
			b.SizeBytes, b.SHA256 = max(b.SizeBytes, 0), tidySum(b.SHA256)
		}
	}
}

func cut(s *string, limit int) {
	if len(*s) > limit && utf8.RuneCountInString(*s) > limit {
		*s = string([]rune(*s)[:limit]) + "…"
	}
}

func cutAll(list []string, limit int) []string {
	list = list[:min(len(list), maxList)]
	for i := range list {
		cut(&list[i], limit)
	}
	return list
}

func tidyInfo(i *api.NodeInfo) {
	for _, s := range []*string{&i.Version, &i.Hostname, &i.System, &i.OS, &i.Kernel, &i.Arch, &i.CPUModel, &i.Driver, &i.Isolation} {
		cut(s, maxWord)
	}
	i.Warnings = cutAll(i.Warnings, maxText)
}

func tidyStatus(s *nodeapi.ServerStatus) {
	if !slices.Contains(states, s.State) {
		s.State = "unknown"
	}
	cut(&s.InstallError, maxText)
	cut(&s.Busy, maxWord)
	if s.State != "running" || s.ClosedPort < 0 || s.ClosedPort > 65535 {
		s.ClosedPort = 0
	}
	if s.ClosedPort == 0 || s.ClosedProtocol != "tcp" && s.ClosedProtocol != "udp" {
		s.ClosedProtocol = ""
	}
	if !gameVersion.MatchString(s.GameVersion) {
		s.GameVersion = ""
	}
	tidyStats(s.Stats)
}

// tidyIP leaves nothing but an address: people are told to send it to friends.
func tidyIP(s *string) {
	if a, err := netip.ParseAddr(*s); err == nil {
		*s = a.WithZone("").String()
	} else {
		*s = ""
	}
}

func tidyRelay(r *nodeapi.RelayPort) {
	if !slices.Contains(relayStates, r.State) {
		r.State = "down"
	}
	if !ValidHost(r.Host) || r.Port < 0 || r.Port > 65535 {
		r.Host, r.Port = "", 0
	}
}

func tidyPorts(p *api.PortStatus) {
	if !slices.Contains(portStates, p.State) {
		p.State = "searching"
	}
	tidyIP(&p.ExternalIP)
	cut(&p.Method, maxWord)
	cut(&p.Detail, maxText)
	if p.Port < 0 || p.Port > 65535 {
		p.Port = 0
	}
}

func tidyStats(s *api.ServerStats) {
	if s != nil && s.Players != nil {
		s.Players.Names = cutAll(s.Players.Names, maxWord)
	}
}

func tidySum(s string) string {
	if !hexSum.MatchString(s) {
		return ""
	}
	return s
}
