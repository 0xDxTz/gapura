package node

import (
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func readProcTable() *procTable {
	out, _ := exec.Command("/bin/ps", "-Ao", "pid=,ppid=,rss=,time=").Output()
	return parseProcTable(string(out))
}

func parseProcTable(ps string) *procTable {
	t := &procTable{children: map[int][]int{}, byPID: map[int]usage{}}
	for line := range strings.Lines(ps) {
		f := strings.Fields(line)
		if len(f) != 4 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		parent, err2 := strconv.Atoi(f[1])
		kb, _ := strconv.ParseInt(f[2], 10, 64)
		if err != nil || err2 != nil {
			continue
		}
		t.children[parent] = append(t.children[parent], pid)
		t.byPID[pid] = usage{cpu: cpuTime(f[3]), memory: kb << 10, processes: 1}
	}
	return t
}

// cpuTime reads minutes and seconds, "12:34.56", with hours before them in some versions.
func cpuTime(s string) time.Duration {
	total := 0.0
	for part := range strings.SplitSeq(strings.Replace(s, ",", ".", 1), ":") {
		v, _ := strconv.ParseFloat(part, 64)
		total = total*60 + v
	}
	return time.Duration(total * float64(time.Second))
}
