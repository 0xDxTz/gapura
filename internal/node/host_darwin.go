package node

import (
	"encoding/binary"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/0xDxTz/gapura/internal/api"
)

func describeSystem(info *api.NodeInfo) {
	version, _ := unix.Sysctl("kern.osproductversion")
	info.OS = strings.TrimSpace("macOS " + version)
	info.Kernel, _ = unix.Sysctl("kern.osrelease")
	info.CPUModel, _ = unix.Sysctl("machdep.cpu.brand_string")
}

// bootID changes with every start of the machine.
func bootID() (string, error) { return unix.Sysctl("kern.bootsessionuuid") }

// memory returns total and used bytes; caches count as free.
func memory() (total, used int64) {
	size, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return 0, 0
	}
	pages := int64(0)
	for _, name := range []string{"vm.page_free_count", "vm.page_purgeable_count", "vm.page_pageable_external_count"} {
		n, _ := unix.SysctlUint32(name)
		pages += int64(n)
	}
	return int64(size), max(0, int64(size)-pages*int64(unix.Getpagesize()))
}

// cpu is how busy the machine is right now, in percent. The counters behind it
// can only be read through a C library, so this adds up what ps shows.
func (m *hostMeter) cpu() float64 {
	out, err := exec.Command("/bin/ps", "-Ao", "%cpu=").Output()
	if err != nil {
		return 0
	}
	sum := 0.0
	for f := range strings.FieldsSeq(string(out)) {
		v, _ := strconv.ParseFloat(strings.Replace(f, ",", ".", 1), 64)
		sum += v
	}
	return min(sum/float64(runtime.NumCPU()), 100)
}

func load1() float64 {
	b, err := unix.SysctlRaw("vm.loadavg") // struct { uint32 load[3]; long scale }
	if err != nil || len(b) < 24 {
		return 0
	}
	return float64(binary.LittleEndian.Uint32(b)) / float64(max(binary.LittleEndian.Uint64(b[16:]), 1))
}

func uptime() time.Duration {
	boot, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return 0
	}
	return time.Since(time.Unix(boot.Unix()))
}
