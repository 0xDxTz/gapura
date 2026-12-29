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
		info.CPUModel = cpuModel(string(b))
	}
	total, _ := memory()
	info.MemoryMB = int(total >> 20)
	var fs syscall.Statfs_t
	if syscall.Statfs(dir, &fs) == nil {
		info.DiskMB = int(fs.Blocks * uint64(fs.Bsize) >> 20)
	}
	return info
}

// cpuModel names the processor. On ARM the kernel only gives the numbers that
// the maker of the core and the core itself have, except on small boards, where
// it names the whole board.
func cpuModel(cpuinfo string) string {
	var maker, part string
	for line := range strings.Lines(cpuinfo) {
		k, v, _ := strings.Cut(line, ":")
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "model name", "Model":
			return v
		case "CPU implementer":
			maker = v
		case "CPU part":
			part = v
		}
	}
	if part == "" {
		return ""
	}
	if name := armCores[maker+" "+part]; name != "" {
		return name
	}
	return "ARM " + maker + " " + part
}

// armCores are those of rented servers and common boards; lscpu knows them all.
var armCores = map[string]string{
	"0x41 0xd03": "ARM Cortex-A53",
	"0x41 0xd05": "ARM Cortex-A55",
	"0x41 0xd07": "ARM Cortex-A57",
	"0x41 0xd08": "ARM Cortex-A72",
	"0x41 0xd0b": "ARM Cortex-A76",
	"0x41 0xd0c": "ARM Neoverse-N1",
	"0x41 0xd40": "ARM Neoverse-V1",
	"0x41 0xd49": "ARM Neoverse-N2",
	"0x41 0xd4f": "ARM Neoverse-V2",
	"0xc0 0xac3": "Ampere-1",
	"0xc0 0xac4": "Ampere-1a",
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
