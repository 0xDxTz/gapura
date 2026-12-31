package node

import (
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/0xDxTz/gapura/internal/api"
)

func describeSystem(info *api.NodeInfo) {
	info.OS = "Linux"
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
}

// bootID changes with every start of the machine.
func bootID() (string, error) {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(b)), err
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

// cpu is how busy the machine was since the last call, in percent.
func (m *hostMeter) cpu() float64 {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0
	}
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
	return m.since(total-idle, total)
}

func load1() float64 {
	b, _ := os.ReadFile("/proc/loadavg")
	first, _, _ := strings.Cut(string(b), " ")
	load, _ := strconv.ParseFloat(first, 64)
	return load
}

func uptime() time.Duration {
	var si unix.Sysinfo_t
	if unix.Sysinfo(&si) != nil {
		return 0
	}
	return time.Duration(si.Uptime) * time.Second
}
