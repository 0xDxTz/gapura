package node

import (
	"os"
	"strconv"
	"strings"
	"time"
)

func cgroupUsage(dir string) (u usage, ok bool) {
	cpu, err := os.ReadFile(dir + "/cpu.stat")
	if err != nil {
		return u, false
	}
	u.cpu = time.Duration(field(cpu, "usage_usec")) * time.Microsecond
	if b, err := os.ReadFile(dir + "/memory.current"); err == nil {
		u.memory, _ = strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		if st, err := os.ReadFile(dir + "/memory.stat"); err == nil {
			u.memory -= field(st, "inactive_file") // cache the kernel drops when needed
		}
	}
	b, _ := os.ReadFile(dir + "/cgroup.procs")
	u.processes = max(0, strings.Count(string(b), "\n")-1) // the shim is ours
	return u, true
}

func field(b []byte, name string) int64 {
	for line := range strings.Lines(string(b)) {
		if v, ok := strings.CutPrefix(line, name+" "); ok {
			n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return n
		}
	}
	return 0
}

const clockTick = time.Second / 100 // USER_HZ, fixed in the kernel's ABI

func readProcTable() *procTable {
	t := &procTable{children: map[int][]int{}, byPID: map[int]usage{}}
	entries, _ := os.ReadDir("/proc")
	page := int64(os.Getpagesize())
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue
		}
		f := strings.Fields(string(b[strings.LastIndexByte(string(b), ')')+1:]))
		if len(f) < 22 {
			continue
		}
		num := func(i int) int64 { v, _ := strconv.ParseInt(f[i], 10, 64); return v }
		t.children[int(num(1))] = append(t.children[int(num(1))], pid)
		// utime, stime and those of children already waited for
		t.byPID[pid] = usage{cpu: time.Duration(num(11)+num(12)+num(13)+num(14)) * clockTick, memory: num(21) * page, processes: 1}
	}
	return t
}
