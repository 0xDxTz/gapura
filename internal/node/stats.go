package node

import (
	"context"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/node/query"
	"github.com/0xDxTz/game-panel/internal/node/shim"
	"github.com/0xDxTz/game-panel/internal/node/volume"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
)

const (
	statsEvery     = 2 * time.Second
	nodeStatsEvery = 6 * time.Second
	queryEvery     = 15 * time.Second
	diskEvery      = 2 * time.Minute
	// Measuring disk usage walks the whole directory. It may take at most this
	// fraction of the time, however many files there are.
	diskShare = 100
)

// meter turns counters into rates and remembers when to look again.
type meter struct {
	cpu        time.Duration
	at         time.Time
	query      *query.Query // of this run
	nextQuery  time.Time
	players    *api.Players
	quiet      int       // queries without an answer since the last one
	emptySince time.Time // the first of the answers in a row that nobody is on
	visited    bool      // somebody was on in this run
	warned     bool
}

// statsLoop measures while somebody is interested, which costs a few small
// reads per running server, and otherwise only keeps an eye on the disk.
func (n *Node) statsLoop() {
	host := hostMeter{}
	tick := time.NewTicker(statsEvery)
	defer tick.Stop()
	for i := 0; ; i++ {
		select {
		case <-n.ctx.Done():
			return
		case now := <-tick.C:
			watched := n.events.watched()
			var procs *procTable
			for _, s := range n.list() {
				s.mu.Lock()
				up := s.up
				s.mu.Unlock()
				if up == nil {
					s.refreshStoppedDisk(now)
					continue
				}
				if watched {
					if up.Cgroup == "" && procs == nil {
						procs = readProcTable()
					}
					s.sample(now, up, procs)
				} else {
					s.watchForSleep(now, up)
				}
				s.refreshDisk(now)
			}
			if watched && i%int(nodeStatsEvery/statsEvery) == 0 {
				st := host.sample(n.dir)
				n.events.emit(nodeapi.Event{Type: "node", NodeStats: &st})
			}
		}
	}
}

// sample publishes the current numbers of a running server.
func (s *server) sample(now time.Time, up *shim.Status, procs *procTable) {
	var u usage
	var ok bool
	if up.Cgroup != "" {
		u, ok = cgroupUsage(up.Cgroup)
	} else {
		u, ok = procs.usage(up.PID)
	}
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.up != up && (s.up == nil || s.up.Run != up.Run) {
		return
	}
	m := &s.meter
	if m.at.IsZero() { // the first reading, also after a node restart: average since the start
		m.at = up.StartedAt
	}
	dt := now.Sub(m.at)
	if dt < statsEvery/4 { // too short to mean anything
		return
	}
	st := &api.ServerStats{
		MemoryMB: int(u.memory >> 20), Processes: u.processes, DiskMB: int(s.disk.bytes >> 20),
		UptimeSeconds: int64(now.Sub(up.StartedAt).Seconds()), At: now.UTC(),
		CPUPercent: round1(max(0, 100*float64(u.cpu-m.cpu)/float64(dt))),
	}
	m.cpu, m.at = u.cpu, now
	if s.saved.State == running {
		s.queryPlayers(now, up.Run)
		st.Players = m.players
	}
	s.stats = st
	s.n.events.emit(nodeapi.Event{Type: "stats", ServerID: s.id, Stats: st})
}

// watchForSleep keeps counting players while no panel is connected.
func (s *server) watchForSleep(now time.Time, up *shim.Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.canSleep() && s.up != nil && s.up.Run == up.Run && s.saved.State == running {
		s.queryPlayers(now, up.Run)
	}
}

// queryPlayers asks the game in the background when it is time to.
func (s *server) queryPlayers(now time.Time, run int64) {
	q := s.spec.Template.Query
	if q == nil || len(s.spec.Ports) == 0 || now.Before(s.meter.nextQuery) {
		return
	}
	s.meter.nextQuery = now.Add(s.n.queryEvery)
	if s.meter.query == nil {
		var err error
		if s.meter.query, err = query.New(q.Type, s.queryPort()); err != nil {
			return
		}
	}
	ask := s.meter.query // at most seconds long, so two never overlap
	s.n.spawn(func() {
		players, err := ask.Players(s.n.ctx)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.up == nil || s.up.Run != run {
			return
		}
		if err == nil {
			s.meter.players, s.meter.quiet = players, 0
			s.seen(&players.Online)
			return
		}
		if s.meter.quiet++; s.meter.quiet >= 3 { // a lag spike is no reason to show nobody
			s.meter.players = nil
		}
		s.seen(nil)
	})
}

// ---------- disk usage ----------

type diskUsage struct {
	bytes   int64
	next    time.Time // when it is worth measuring again
	stale   bool      // known to have changed: worth a look even while the server is stopped
	running bool
}

func (d *diskUsage) expire() { d.next, d.stale = time.Time{}, true }

// atRest is what there is to say about a server that does not run.
func (s *server) atRest() *api.ServerStats {
	if s.disk.bytes == 0 {
		return nil
	}
	return &api.ServerStats{DiskMB: int(s.disk.bytes >> 20), At: time.Now().UTC()}
}

func (s *server) refreshStoppedDisk(now time.Time) {
	s.mu.Lock()
	stale := s.disk.stale && s.saved.Op == nil && s.lock == ""
	s.mu.Unlock()
	if stale {
		s.refreshDisk(now)
	}
}

// measureDisk walks the volume; only one walk runs on the node at a time.
func (s *server) measureDisk(ctx context.Context) (int64, error) {
	select {
	case s.n.diskWalk <- struct{}{}:
		defer func() { <-s.n.diskWalk }()
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	start := time.Now()
	bytes, err := volume.Usage(ctx, s.volumeDir())
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.disk.bytes, s.disk.stale = bytes, false
	s.saved.DiskBytes = bytes // reaches the disk with the next change of state
	s.disk.next = time.Now().Add(max(diskEvery, diskShare*time.Since(start)))
	return bytes, nil
}

func (s *server) refreshDisk(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.disk.running || now.Before(s.disk.next) {
		return
	}
	s.disk.running = s.n.spawn(func() {
		bytes, err := s.measureDisk(s.n.ctx)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.disk.running = false
		if err != nil {
			s.disk.next = time.Now().Add(diskEvery)
			return
		}
		limit := int64(s.spec.Limits.DiskMB) << 20
		full := limit > 0 && bytes >= limit*9/10
		if full && !s.meter.warned && s.up != nil {
			s.note(fmt.Sprintf("Disk almost full: %d of %d MB used. At the limit the server cannot be started again.", bytes>>20, limit>>20))
		}
		s.meter.warned = full
		if s.saved.Op == nil && !s.retired {
			s.save()
			if s.stats = s.atRest(); s.stats != nil {
				s.n.events.emit(nodeapi.Event{Type: "stats", ServerID: s.id, Stats: s.stats})
			}
		}
	})
}

func (s *server) checkDisk(ctx context.Context, limitMB int) error {
	bytes, err := s.measureDisk(ctx)
	if limitMB <= 0 {
		return nil
	}
	if err != nil { // or a locked folder would be a way around the limit
		return fmt.Errorf("the disk usage could not be measured: %w", err)
	}
	if bytes > int64(limitMB)<<20 {
		return fmt.Errorf("the disk limit is reached: %d of %d MB used. Delete files or raise the limit, then start again", bytes>>20, limitMB)
	}
	return nil
}

// ---------- processes ----------

type usage struct {
	cpu       time.Duration
	memory    int64
	processes int
}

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

// procTable is one reading of /proc, for nodes without cgroups.
type procTable struct {
	children map[int][]int
	byPID    map[int]usage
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

func (t *procTable) usage(pid int) (usage, bool) {
	total, ok := t.byPID[pid]
	total.processes = 0
	for queue := t.children[pid]; len(queue) > 0; queue = queue[1:] {
		u := t.byPID[queue[0]]
		total.cpu += u.cpu
		total.memory += u.memory
		total.processes++
		queue = append(queue, t.children[queue[0]]...)
	}
	return total, ok
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }
