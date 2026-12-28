package panel

import (
	"crypto/subtle"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"

	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/version"
)

// metrics writes the Prometheus text format, to those with the token only.
func (p *Panel) metrics(w http.ResponseWriter, r *http.Request) error {
	if p.opts.MetricsToken == "" {
		return httpx.NotFound("This address (metrics are off; --metrics-token turns them on)")
	}
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if subtle.ConstantTimeCompare([]byte(got), []byte(p.opts.MetricsToken)) != 1 {
		return httpx.Unauthorized()
	}
	nodes, err := p.nodes.List(r.Context())
	if err != nil {
		return err
	}
	servers, err := p.servers.Visible(r.Context(), core.Actor{Admin: true}, true)
	if err != nil {
		return err
	}
	var m metricSet
	m.add("gapura_info", "Version of the panel.", 1, "version", version.Version)
	states := map[string]int{}
	for _, s := range servers {
		states[s.State]++
	}
	for _, state := range []string{"installing", "install_failed", "offline", "starting", "running", "stopping", "crashed", "sleeping", "unknown"} {
		m.add("gapura_servers", "Servers by state.", float64(states[state]), "state", state)
	}
	for _, n := range nodes {
		up := 0.0
		if n.Online {
			up = 1
		}
		m.add("gapura_node_up", "Whether the node is connected.", up, "node", n.Name)
		if n.Stats != nil {
			m.add("gapura_node_cpu_percent", "CPU use of the whole machine, 0 to 100.", n.Stats.CPUPercent, "node", n.Name)
			m.add("gapura_node_memory_used_bytes", "Memory in use on the machine.", mb(n.Stats.MemoryUsedMB), "node", n.Name)
			m.add("gapura_node_memory_total_bytes", "Memory of the machine.", mb(n.Info.MemoryMB), "node", n.Name)
			m.add("gapura_node_disk_used_bytes", "Disk space in use where servers live.", mb(n.Stats.DiskUsedMB), "node", n.Name)
			m.add("gapura_node_load1", "Load average over one minute.", n.Stats.Load1, "node", n.Name)
		}
	}
	for _, s := range servers {
		if s.Stats == nil {
			continue
		}
		l := []string{"server", s.ID, "name", s.Name, "node", s.NodeName}
		m.add("gapura_server_cpu_percent", "CPU use of the server; 100 is one core.", s.Stats.CPUPercent, l...)
		m.add("gapura_server_memory_bytes", "Memory in use by the server.", mb(s.Stats.MemoryMB), l...)
		m.add("gapura_server_disk_bytes", "Disk space in use by the server.", mb(s.Stats.DiskMB), l...)
		if s.Stats.Players != nil {
			m.add("gapura_server_players", "Players online.", float64(s.Stats.Players.Online), l...)
		}
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	m.add("go_goroutines", "Goroutines of the panel process.", float64(runtime.NumGoroutine()))
	m.add("go_memstats_heap_inuse_bytes", "Heap in use by the panel process.", float64(mem.HeapInuse))
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	return m.write(w)
}

func mb(n int) float64 { return float64(n) * (1 << 20) }

// metricSet groups samples by name, as the format demands.
type metricSet struct {
	names   []string
	samples map[string]*strings.Builder
}

var labelValue = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

func (m *metricSet) add(name, help string, value float64, labels ...string) {
	b := m.samples[name]
	if b == nil {
		if m.samples == nil {
			m.samples = map[string]*strings.Builder{}
		}
		b = &strings.Builder{}
		fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name)
		m.names, m.samples[name] = append(m.names, name), b
	}
	b.WriteString(name)
	for i := 0; i < len(labels); i += 2 {
		sep := ","
		if i == 0 {
			sep = "{"
		}
		fmt.Fprintf(b, `%s%s="%s"`, sep, labels[i], labelValue.Replace(labels[i+1]))
	}
	if len(labels) > 0 {
		b.WriteString("}")
	}
	fmt.Fprintf(b, " %g\n", value)
}

func (m *metricSet) write(w io.Writer) error {
	for _, n := range m.names {
		if _, err := io.WriteString(w, m.samples[n].String()); err != nil {
			return err
		}
	}
	return nil
}
