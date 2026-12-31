// Package node installs, runs, watches and stops game servers on one machine.
// It works from its own files alone: the panel tells it what should exist, and
// servers keep running and restarting while the panel is away.
package node

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/netguard"
	"github.com/0xDxTz/gapura/internal/node/backup"
	"github.com/0xDxTz/gapura/internal/node/driver"
	"github.com/0xDxTz/gapura/internal/node/portmap"
	"github.com/0xDxTz/gapura/internal/node/runtimes"
	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/tunnel"
)

type Options struct {
	DataDir string // the whole data directory; the node uses <DataDir>/node
	Log     *slog.Logger
	// Driver forces systemd-system, systemd-user or process; empty picks the
	// best one that works here.
	Driver string
	// Router changes how the home router is found; tests bring their own.
	Router portmap.Options
	// Panel is how a remote node calls its panel. The relay of the panel is
	// reached the same way.
	Panel *tunnel.Options
	// Reserved ports belong to the panel in the same process. They are never
	// opened to the internet, whatever a server says.
	Reserved []int
}

type Node struct {
	log      *slog.Logger
	dir      string // <DataDir>/node
	drv      *driver.Driver
	runtimes *runtimes.Store
	backups  *backup.Service
	events   *eventHub
	info     api.NodeInfo
	bootID   string
	crash    crashPolicy
	// Shortened by tests.
	sleepMinute, queryEvery time.Duration
	portPatience            time.Duration         // see awaitPorts
	listenPatience          time.Duration         // see checkPorts
	private                 func(netip.Addr) bool // not on the internet
	reserved                []int
	handler                 http.Handler
	lock                    *os.File

	// ctx ends with the node, not with any game.
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup // every goroutine started by spawn
	spawnMu  sync.Mutex
	runOnce  sync.Once
	attached chan struct{} // closed when every surviving server is known again

	diskWalk chan struct{} // one directory walk at a time
	router   *portmap.Manager
	atPanel  *relayLink // the relay of the panel
	atRelay  *relayLink // the one of NodeSettings.RelayCode

	mu       sync.Mutex
	servers  map[string]*server
	nextUID  int
	settings nodeapi.NodeSettings
	localIP  netip.Addr
}

// New loads the servers this node knows. Nothing is started or re-attached
// before Run.
func New(o Options) (*Node, error) {
	if o.Log == nil {
		o.Log = slog.Default()
	}
	data, err := filepath.Abs(o.DataDir)
	if err != nil {
		return nil, err
	}
	n := &Node{
		log: o.Log, dir: filepath.Join(data, "node"), events: newEventHub(), crash: defaultCrashPolicy, sleepMinute: time.Minute, queryEvery: queryEvery, portPatience: portPatience, listenPatience: listenPatience, private: netguard.IsPrivate, reserved: o.Reserved,
		attached: make(chan struct{}), diskWalk: make(chan struct{}, 1), servers: map[string]*server{},
	}
	// Games of a root node run under their own uids and must be able to walk
	// to their volume; what they may not see has mode 0700.
	if err := os.MkdirAll(n.dir, 0o711); err != nil {
		return nil, err
	}
	for name, mode := range map[string]os.FileMode{"servers": 0o700, "run": 0o700, "backups": 0o700, "volumes": 0o711, "runtimes": 0o755} {
		if err := os.MkdirAll(n.path(name), mode); err != nil {
			return nil, err
		}
		if mode == 0o700 { // also after somebody copied the data here without its modes
			if err := os.Chmod(n.path(name), mode); err != nil {
				return nil, err
			}
		}
	}
	if err := shim.CheckRunDir(n.path("run", strings.Repeat("x", 12))); err != nil { // as long as the ids of the panel
		return nil, err
	}
	if n.lock, err = lockFile(n.path("lock")); err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			unlockFile(n.lock)
		}
	}()

	n.ctx, n.cancel = context.WithCancel(context.Background())
	n.drv, err = driver.Detect(n.ctx, driver.Options{DataDir: data, Runtimes: n.path("runtimes"), Force: o.Driver})
	if err != nil {
		return nil, err
	}
	if n.drv.BaseUID != 0 && n.drv.Name == driver.Process {
		// No unit maps the volume into view here, so the server's uid must be
		// able to pass through. The panel's own directory has mode 0700.
		if err := os.Chmod(data, 0o711); err != nil {
			return nil, err
		}
	}
	if n.runtimes, err = runtimes.New(n.path("runtimes")); err != nil {
		return nil, err
	}
	if n.bootID, err = bootID(); err != nil {
		return nil, err
	}
	n.info = hostInfo(n.dir, n.drv)
	if err := n.load(); err != nil {
		return nil, err
	}
	if err := n.loadSettings(); err != nil {
		return nil, err
	}
	o.Router.Log, o.Router.File, o.Router.Changed = o.Log, n.path("router.json"), n.tellNetwork
	n.router = portmap.New(o.Router)
	n.atPanel, n.atRelay = n.newRelayLink(), n.newRelayLink()
	if o.Panel != nil {
		n.atPanel.call = panelRelay(*o.Panel)
	}
	if err := n.useRelay(n.settings.RelayCode); err != nil {
		o.Log.Error("the saved relay code is not valid", "err", err)
	}
	n.router.Enable(n.settings.OpenPorts)
	n.backups = backup.New(n.path("backups"), n, n.events.emit)
	n.handler = n.routes()
	ok = true
	return n, nil
}

func (n *Node) path(elem ...string) string { return filepath.Join(append([]string{n.dir}, elem...)...) }

func (n *Node) load() error {
	entries, err := os.ReadDir(n.path("servers"))
	if err != nil {
		return err
	}
	for _, e := range entries {
		if driver.CheckID(e.Name()) != nil {
			continue
		}
		s, err := n.loadServer(e.Name())
		if errors.Is(err, os.ErrNotExist) {
			continue // created but never completely saved
		}
		if err != nil {
			return fmt.Errorf("server %s: %w", e.Name(), err)
		}
		n.servers[s.id] = s
	}
	return n.loadNextUID()
}

func (n *Node) Handler() http.Handler { return n.handler }

// Run re-attaches to servers that kept running, starts those that should run
// after a boot, and collects statistics until ctx ends. Games are left alone.
func (n *Node) Run(ctx context.Context) error {
	first := false
	n.runOnce.Do(func() { first = true })
	if !first {
		return errors.New("the node was already run")
	}
	defer context.AfterFunc(ctx, n.cancel)()
	n.log.Info("node started", "driver", n.drv.Name, "isolation", n.drv.Isolation, "servers", len(n.servers))

	var boot []*server
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, s := range n.list() {
		wg.Go(func() {
			if s.recover() {
				mu.Lock()
				boot = append(boot, s)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	for _, s := range n.list() {
		s.mu.Lock()
		s.expose()
		s.mu.Unlock()
	}
	close(n.attached)
	n.spawn(func() { n.router.Run(n.ctx) })
	n.spawn(func() { n.atPanel.run(n.ctx) })
	n.spawn(func() { n.atRelay.run(n.ctx) })

	n.spawn(func() { // one after the other: a booting machine is busy enough
		for i, s := range boot {
			if i > 0 && !pause(n.ctx, time.Second) {
				return
			}
			if err := s.power("start"); err != nil {
				n.log.Warn("autostart failed", "server", s.id, "err", err)
			}
		}
	})
	n.statsLoop()
	n.settle()
	return nil
}

// spawn runs fn in the background unless the node is shutting down.
func (n *Node) spawn(fn func()) bool {
	n.spawnMu.Lock()
	defer n.spawnMu.Unlock()
	if n.ctx.Err() != nil {
		return false
	}
	n.wg.Go(fn)
	return true
}

func (n *Node) settle() {
	n.cancel()
	n.spawnMu.Lock() // after this nothing new can start
	n.spawnMu.Unlock()
	n.wg.Wait()
	for _, s := range n.list() { // sleeping servers stay so, but their ports are ours
		s.mu.Lock()
		s.attend()
		s.mu.Unlock()
	}
}

// Close detaches from everything and releases the data directory. Games keep
// running.
func (n *Node) Close() error {
	n.settle()
	return unlockFile(n.lock)
}

func (n *Node) list() []*server {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]*server, 0, len(n.servers))
	for _, s := range n.servers {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b *server) int { return strings.Compare(a.id, b.id) })
	return out
}

func (n *Node) server(id string) (*server, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if s := n.servers[id]; s != nil {
		return s, nil
	}
	return nil, volume.ErrNotFound
}

// put creates a server or updates its settings. A running game keeps the
// settings it was started with until the next start.
func (n *Node) put(spec nodeapi.ServerSpec) (*server, error) {
	if err := driver.CheckID(spec.ID); err != nil {
		return nil, volume.Invalid("%s", err)
	}
	if err := spec.Template.Validate(); err != nil {
		return nil, volume.Invalid("The template is not valid: %s", err)
	}
	if err := checkSpec(spec); err != nil {
		return nil, err
	}
	n.mu.Lock()
	s := n.servers[spec.ID]
	if s == nil {
		var err error
		if s, err = n.createServer(spec); err != nil {
			n.mu.Unlock()
			return nil, err
		}
		n.servers[spec.ID] = s
	}
	n.mu.Unlock()
	was := s.status().Busy == "transfer"
	if err := s.update(spec); err != nil {
		return nil, err
	}
	if spec.Moving {
		if err := s.freeze(); err != nil {
			return s, err
		}
		if !was {
			s.settle()
		}
		return s, nil
	}
	if was {
		n.backups.EndMove(s.id)
	}
	return s, nil
}

var (
	variableKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	portName    = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
)

// checkSpec looks at what becomes an environment variable, a port to connect
// to or a limit. The panel checks it too, but a limit that is negative or
// overflows would mean "unlimited" here.
func checkSpec(spec nodeapi.ServerSpec) error {
	if len(spec.Ports) == 0 {
		return volume.Invalid("A server needs at least one port.")
	}
	for _, p := range spec.Ports {
		if !portName.MatchString(p.Name) || p.Port < 1 || p.Port > 65535 {
			return volume.Invalid("Port %q with number %d is not valid.", p.Name, p.Port)
		}
	}
	for key := range spec.Variables {
		if !variableKey.MatchString(key) {
			return volume.Invalid("%q cannot be the name of a variable.", key)
		}
	}
	const most = 1 << 30 // in MB, a petabyte
	for _, l := range []int{spec.Limits.MemoryMB, spec.Limits.CPUPercent, spec.Limits.DiskMB} {
		if l < 0 || l > most {
			return volume.Invalid("A limit of %d is not valid.", l)
		}
	}
	return nil
}

func (n *Node) remove(ctx context.Context, id string) error {
	s, err := n.server(id)
	if err != nil {
		return err
	}
	if err := s.retire(ctx); err != nil {
		return err
	}
	root, err := os.OpenRoot(n.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	err = n.backups.DeleteServer(id)
	// The second and third are what an interrupted restore can leave behind.
	for _, dir := range []string{"volumes/" + id, "volumes/.restore-" + id, "volumes/.restore-" + id + "-old", "run/" + id} {
		err = errors.Join(err, volume.RemoveAll(ctx, root, dir))
	}
	if err != nil {
		return fmt.Errorf("deleting the files of %s: %w", id, err)
	}
	// Last, so that a failed or interrupted deletion can be repeated.
	if err := os.RemoveAll(n.path("servers", id)); err != nil {
		return err
	}
	n.mu.Lock()
	delete(n.servers, id)
	n.mu.Unlock()
	return nil
}

func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}
