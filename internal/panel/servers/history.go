package servers

import (
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

const historyLength = 60

// history is a ring of a running server's last measurements, so that a page
// opened now can already draw them. Kept small: about 2 kB per server.
type history struct {
	samples []sample
	next    int // the oldest one, once the ring is full
}

type sample struct {
	at, uptime                                 int64 // ms, s
	cpu                                        float32
	memory, disk, processes, online, maxOnline int32
	players                                    bool
}

func (h *history) add(s api.ServerStats) {
	v := sample{at: s.At.UnixMilli(), uptime: s.UptimeSeconds, cpu: float32(s.CPUPercent),
		memory: int32(s.MemoryMB), disk: int32(s.DiskMB), processes: int32(s.Processes)}
	if s.Players != nil {
		v.players, v.online, v.maxOnline = true, int32(s.Players.Online), int32(s.Players.Max)
	}
	if len(h.samples) < historyLength {
		h.samples = append(h.samples, v)
		return
	}
	h.samples[h.next] = v
	h.next = (h.next + 1) % historyLength
}

// past returns the measurements before the given time, oldest first.
func (s *Service) past(id string, before time.Time) []api.ServerStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status[id]
	if st == nil {
		return nil
	}
	h := &st.history
	out := make([]api.ServerStats, 0, len(h.samples))
	for i := range h.samples {
		v := h.samples[(h.next+i)%len(h.samples)]
		if v.at >= before.UnixMilli() {
			break
		}
		stats := api.ServerStats{At: time.UnixMilli(v.at).UTC(), UptimeSeconds: v.uptime, CPUPercent: float64(v.cpu),
			MemoryMB: int(v.memory), DiskMB: int(v.disk), Processes: int(v.processes)}
		if v.players {
			stats.Players = &api.Players{Online: int(v.online), Max: int(v.maxOnline)}
		}
		out = append(out, stats)
	}
	return out
}
