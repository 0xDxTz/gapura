package node

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/node/driver"
	"github.com/0xDxTz/game-panel/internal/version"
)

func hostInfo(dir string, d *driver.Driver) api.NodeInfo {
	info := api.NodeInfo{
		Version: version.Version, Arch: runtime.GOARCH, CPUCores: runtime.NumCPU(), OS: "Linux",
		Driver: d.Name, Isolation: d.Isolation, Warnings: append([]string{}, d.Warnings...),
	}
	info.Hostname, _ = os.Hostname()
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for line := range strings.Lines(string(b)) {
			if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
				info.OS = strings.Trim(strings.TrimSpace(v), `"'`)
			}
		}
	}
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		info.Kernel = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for line := range strings.Lines(string(b)) {
			if k, v, _ := strings.Cut(line, ":"); strings.TrimSpace(k) == "model name" || strings.TrimSpace(k) == "Model" {
				info.CPUModel = strings.TrimSpace(v)
				break
			}
		}
	}
	total, _ := memory()
	info.MemoryMB = int(total >> 20)
	var fs syscall.Statfs_t
	if syscall.Statfs(dir, &fs) == nil {
		info.DiskMB = int(fs.Blocks * uint64(fs.Bsize) >> 20)
	}
	return info
}

// memory returns total and used bytes; caches count as free.
func memory() (total, used int64) {
	b, _ := os.ReadFile("/proc/meminfo")
	kb := func(name string) int64 {
		for line := range strings.Lines(string(b)) {
			if v, ok := strings.CutPrefix(line, name+":"); ok {
				n, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
				return n << 10
			}
		}
		return 0
	}
	total = kb("MemTotal")
	return total, total - kb("MemAvailable")
}

type hostMeter struct{ busy, total int64 }

func (m *hostMeter) sample(dir string) api.NodeStats {
	st := api.NodeStats{At: time.Now().UTC()}
	if b, err := os.ReadFile("/proc/stat"); err == nil {
		line, _, _ := strings.Cut(string(b), "\n")
		var total, idle int64
		for i, f := range strings.Fields(line) {
			// user nice system idle iowait irq softirq steal; guest is part of user
			if v, err := strconv.ParseInt(f, 10, 64); err == nil && i <= 8 {
				total += v
				if i == 4 || i == 5 {
					idle += v
				}
			}
		}
		busy := total - idle
		if dt := total - m.total; m.total > 0 && dt > 0 {
			st.CPUPercent = round1(100 * float64(busy-m.busy) / float64(dt))
		}
		m.busy, m.total = busy, total
	}
	_, used := memory()
	st.MemoryUsedMB = int(used >> 20)
	var fs syscall.Statfs_t
	if syscall.Statfs(dir, &fs) == nil {
		st.DiskUsedMB = int((fs.Blocks - fs.Bfree) * uint64(fs.Bsize) >> 20)
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		first, _, _ := strings.Cut(string(b), " ")
		st.Load1, _ = strconv.ParseFloat(first, 64)
	}
	var si unix.Sysinfo_t
	if unix.Sysinfo(&si) == nil {
		st.UptimeSeconds = int64(si.Uptime)
	}
	return st
}
