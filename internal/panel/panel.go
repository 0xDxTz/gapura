// Package panel wires the feature packages into one HTTP handler.
package panel

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/activity"
	"github.com/0xDxTz/gapura/internal/panel/addons"
	"github.com/0xDxTz/gapura/internal/panel/auth"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/databases"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/imports"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/schedules"
	"github.com/0xDxTz/gapura/internal/panel/servers"
	"github.com/0xDxTz/gapura/internal/panel/sftpgw"
	"github.com/0xDxTz/gapura/internal/panel/sshkeys"
	"github.com/0xDxTz/gapura/internal/panel/status"
	"github.com/0xDxTz/gapura/internal/panel/storage"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/panel/templates"
	"github.com/0xDxTz/gapura/internal/panel/webhooks"
	"github.com/0xDxTz/gapura/internal/panel/worlds"
	"github.com/0xDxTz/gapura/web"
)

type Options struct {
	DataDir             string // the whole data directory; the panel uses <DataDir>/panel
	PublicURL           string // "" = whatever address the browser used
	PublicHost          string // "" = keep what is saved, or DetectedHost at first
	DetectedHost        string
	SFTPListen          string // "" = off
	TrustedProxies      httpx.Proxies
	MetricsToken        string
	WebhookAllowPrivate bool
	Dev                 bool
	LocalNode           http.Handler // nil = no local node
}

type Panel struct {
	opts    Options
	handler http.Handler

	// ctx ends in Close; node connections and browser consoles hang on it.
	ctx    context.Context
	cancel context.CancelFunc

	st        *store.Store
	auth      *auth.Service
	nodes     *nodes.Service
	servers   *servers.Service
	activity  *activity.Log
	webhooks  *webhooks.Service
	schedules *schedules.Service
	databases *databases.Service
	imports   *imports.Service
	worlds    *worlds.Service
	sftp      *sftpgw.Server
	storage   *storage.Service
	localID   string
}

// Dir is where the panel keeps its files inside the data directory.
func Dir(dataDir string) string { return filepath.Join(dataDir, "panel") }

// OpenStore opens the database, creating it and its directory when missing.
func OpenStore(ctx context.Context, dataDir string) (*store.Store, error) {
	if err := os.MkdirAll(Dir(dataDir), 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(Dir(dataDir), "gapura.db")
	// SQLite gives its files the mode of the database, which it would create
	// readable by everyone.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()
	return store.Open(ctx, path)
}

func New(ctx context.Context, o Options) (_ *Panel, err error) {
	p := &Panel{opts: o}
	p.ctx, p.cancel = context.WithCancel(context.WithoutCancel(ctx))
	if p.st, err = OpenStore(ctx, o.DataDir); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			p.Close()
		}
	}()
	sealer, err := auth.LoadSealer(filepath.Join(Dir(o.DataDir), "instance.key"))
	if err != nil {
		return nil, err
	}
	p.webhooks = webhooks.New(p.st, sealer, o.WebhookAllowPrivate)
	p.activity = activity.New(p.st, p.webhooks.Deliver)
	p.nodes = nodes.New(p.ctx, p.st, sealer, p.activity, o.PublicURL)
	p.auth, err = auth.New(ctx, auth.Options{Store: p.st, Sealer: sealer, Recorder: p.activity, PublicURL: o.PublicURL,
		OnChange: func(userID string) { p.servers.Recheck(userID) }})
	if err != nil {
		return nil, err
	}
	tmpl := templates.New(p.st, p.activity)
	sftpPort := 0
	if o.SFTPListen != "" {
		_, port, err := net.SplitHostPort(o.SFTPListen)
		if err != nil {
			return nil, err
		}
		if sftpPort, err = strconv.Atoi(port); err != nil {
			return nil, err
		}
	}
	p.storage = storage.New(p.st, sealer, p.activity)
	p.servers = servers.New(p.ctx, servers.Options{Store: p.st, Nodes: p.nodes, Recorder: p.activity, Templates: tmpl,
		Auth: p.auth, PublicURL: o.PublicURL, SFTPPort: sftpPort, Storage: p.storage,
		Deleted: func(string) { p.databases.Wake(); p.storage.Sweep() }})
	p.schedules = schedules.New(p.st, p.servers, p.activity)
	p.databases = databases.New(p.st, sealer, p.servers, p.activity)
	p.imports = imports.New(p.ctx, imports.Options{Store: p.st, Sealer: sealer, Recorder: p.activity, Templates: tmpl, Servers: p.servers})
	p.worlds = worlds.New(p.ctx, worlds.Options{Dir: filepath.Join(Dir(o.DataDir), "worlds"), Store: p.st, Recorder: p.activity, Servers: p.servers, Accounts: p.auth})
	sshKeys := sshkeys.New(p.st, p.activity)
	if o.SFTPListen != "" {
		if p.sftp, err = sftpgw.New(p.auth, sshKeys, p.servers, p.activity, filepath.Join(Dir(o.DataDir), "ssh_host_ed25519")); err != nil {
			return nil, err
		}
	}
	if o.LocalNode != nil {
		n, err := p.nodes.EnsureLocal(ctx, o.DetectedHost, o.PublicHost)
		if err != nil {
			return nil, err
		}
		p.localID = n.ID
	}
	if err := p.nodes.StartRelay(ctx); err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	public := router(func(pattern string, h http.Handler) { mux.Handle(pattern, p.auth.Authenticate(h)) })
	private := router(func(pattern string, h http.Handler) { mux.Handle(pattern, p.auth.Authenticate(auth.Require(h))) })
	publicStatus := status.New(p.st, p.servers)
	publicStatus.PublicRoutes(mux) // for other sites too, so it never looks at cookies
	p.auth.PublicRoutes(public)
	p.nodes.PublicRoutes(public)
	p.auth.Routes(private)
	p.nodes.Routes(private)
	p.servers.Routes(private)
	p.activity.Routes(private, p.servers)
	p.webhooks.Routes(private, p.activity)
	p.storage.Routes(private)
	sshKeys.Routes(private)
	p.schedules.Routes(private)
	p.databases.Routes(private)
	p.imports.Routes(private)
	p.worlds.Routes(private)
	tmpl.Routes(private)
	addons.New(addons.Options{Store: p.st, Servers: p.servers, Recorder: p.activity, Templates: tmpl, Publish: p.servers.Publish,
		Node: func(id, name string) (addons.Node, error) { return p.nodes.Client(id, name) }, Started: p.servers.Started}).Routes(private)
	private.Handle("GET /api/overview", httpx.Handle(p.overview))
	mux.Handle("/api/", httpx.Handle(func(http.ResponseWriter, *http.Request) error { return httpx.NotFound("This address") }))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) }) //nolint:errcheck
	mux.Handle("GET /metrics", httpx.Handle(p.metrics))
	ui, err := newUI(web.Dist, o.Dev, publicStatus.Preview)
	if err != nil {
		return nil, err
	}
	mux.Handle("/", ui)
	p.handler = o.TrustedProxies.Resolve(guard(mux))
	return p, nil
}

type router func(pattern string, h http.Handler)

func (r router) Handle(pattern string, h http.Handler) { r(pattern, h) }

func (p *Panel) Handler() http.Handler { return p.handler }

// SetupCode is needed to create the first account; empty when there is one.
func (p *Panel) SetupCode() string { return p.auth.SetupCode() }

// Run does the background work until ctx ends or something essential fails.
func (p *Panel) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := []func(context.Context) error{
		func(ctx context.Context) error { p.auth.Run(ctx); return nil },
		p.webhooks.Run,
		p.schedules.Run,
		p.databases.Run,
		p.servers.Run,
		p.imports.Run,
		p.worlds.Run,
		func(ctx context.Context) error { p.storage.Run(ctx); return nil },
	}
	if p.sftp != nil {
		jobs = append(jobs, func(ctx context.Context) error { return p.sftp.Serve(ctx, p.opts.SFTPListen) })
	}
	if p.opts.LocalNode != nil {
		jobs = append(jobs, func(ctx context.Context) error { p.nodes.RunLocal(ctx, p.localID, p.opts.LocalNode); return nil })
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed error
	for _, job := range jobs {
		wg.Go(func() {
			if err := job(ctx); err != nil {
				mu.Lock()
				failed = errors.Join(failed, err)
				mu.Unlock()
				cancel()
			}
		})
	}
	<-ctx.Done()
	p.cancel() // RunLocal and open consoles end with it
	wg.Wait()
	return failed
}

// Close is called after the HTTP server and Run have ended.
func (p *Panel) Close() error {
	p.cancel()
	if p.activity != nil {
		p.activity.Close()
	}
	return p.st.Close()
}

// guard adds the headers every answer needs and limits how long a client may
// take to send a body. Uploads of files lift that limit once they are allowed.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		// For everything but the UI, which sets its own: files of game servers
		// are served from this origin and must never run as pages.
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
		h.Set("Cache-Control", "no-store")
		if r.ContentLength != 0 {
			rc := http.NewResponseController(w)
			if rc.SetReadDeadline(time.Now().Add(30*time.Second)) == nil {
				r.Body = timedBody{r.Body, rc}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// timedBody lifts the deadline once the body was read, so that it does not hit
// a handler that works for longer.
type timedBody struct {
	io.ReadCloser
	rc *http.ResponseController
}

func (b timedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil {
		b.rc.SetReadDeadline(time.Time{}) //nolint:errcheck // it was accepted before
	}
	return n, err
}

func (p *Panel) overview(w http.ResponseWriter, r *http.Request) error {
	a, _ := core.ActorFrom(r.Context())
	list, err := p.servers.Visible(r.Context(), a, true)
	if err != nil {
		return err
	}
	o := api.Overview{Servers: len(list)}
	for _, s := range list {
		if s.State == "running" {
			o.Running++
		}
		if s.Stats != nil {
			if !a.Admin {
				o.MemoryUsedMB += s.Stats.MemoryMB
			}
			if s.Stats.Players != nil {
				o.PlayersOnline += s.Stats.Players.Online
			}
		}
		if !a.Admin {
			o.MemoryTotalMB += s.Limits.MemoryMB
		}
	}
	if a.Admin { // the whole fleet; others see what their servers may use
		nodes, err := p.nodes.List(r.Context())
		if err != nil {
			return err
		}
		o.Nodes = len(nodes)
		for _, n := range nodes {
			if n.Online {
				o.NodesOnline++
				o.MemoryUsedMB += n.Stats.MemoryUsedMB
				o.MemoryTotalMB += n.Info.MemoryMB
			}
		}
	}
	if o.Recent, err = p.activity.Recent(r.Context(), a, 10); err != nil {
		return err
	}
	return httpx.OK(w, o)
}
