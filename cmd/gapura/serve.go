package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/0xDxTz/gapura/internal/brand"
	"github.com/0xDxTz/gapura/internal/node"
	"github.com/0xDxTz/gapura/internal/panel"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/tunnel"
	"github.com/0xDxTz/gapura/internal/version"
)

func serve(args []string) error {
	f := newFlags("serve")
	listen := f.String("listen", ":8420", "`address` of the web interface and API, or unix:/path for a reverse proxy on this machine")
	publicURL := f.String("public-url", "", "`URL` people use to open the panel, e.g. https://panel.example.com")
	publicHost := f.String("public-host", "", "`host` name or IP address players connect to on this machine (default: detected)")
	sftp := f.String("sftp-listen", ":2022", "`address` of the SFTP server; empty turns it off")
	noNode := f.Bool("no-local-node", false, "do not run game servers on this machine")
	driver := f.String("driver", "", "how to run games: systemd-system, systemd-user or process (default: the best that works)")
	cert := f.String("tls-cert", "", "certificate `file` (PEM); without one, put a proxy in front for https")
	key := f.String("tls-key", "", "private key `file` (PEM)")
	proxies := f.String("trusted-proxy", "", "comma-separated `networks` whose X-Forwarded headers are believed; naming 127.0.0.1 also trusts\nevery game on this machine, which --listen unix:/path avoids")
	metricsToken := f.String("metrics-token", "", "`token` for reading /metrics; without one there are no metrics")
	webhookPrivate := f.Bool("webhook-allow-private", false, "allow webhooks to private and loopback addresses")
	dev := f.Bool("dev", false, "serve the UI from Vite on localhost:5173")
	osFlags(f)
	if err := f.parse(args, 0); err != nil {
		return err
	}
	trusted, err := parseProxies(*proxies)
	if err != nil {
		return err
	}
	if *publicURL != "" {
		u, err := url.Parse(*publicURL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return usageError("--public-url must look like https://panel.example.com")
		}
	}
	if *publicHost != "" && !nodes.ValidHost(*publicHost) {
		return usageError("--public-host must be a host name or IP address without a port")
	}
	if (*cert == "") != (*key == "") {
		return usageError("--tls-cert and --tls-key belong together")
	}
	if err := platform.MkdirPrivate(f.data); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ln, err := listenOn(*listen)
	if err != nil {
		return err
	}
	defer ln.Close()
	scheme := "http"
	if *cert != "" {
		if _, err := tls.LoadX509KeyPair(*cert, *key); err != nil {
			return err // before anything has started
		}
		scheme = "https"
	}

	host := detectHost()
	opts := panel.Options{DataDir: f.data, PublicURL: *publicURL, PublicHost: *publicHost, DetectedHost: host, SFTPListen: *sftp,
		TrustedProxies: trusted, MetricsToken: *metricsToken, WebhookAllowPrivate: *webhookPrivate, Dev: *dev}

	// Things stop in the reverse order: requests, the panel's jobs, the node.
	// None of it touches a running game.
	var wg sync.WaitGroup
	defer wg.Wait()
	nodeCtx, stopNode := context.WithCancel(context.Background())
	defer stopNode()
	if !*noNode {
		n, err := node.New(node.Options{DataDir: f.data, Log: slog.Default(), Driver: *driver, Reserved: portsOf(ln.Addr().String(), *sftp)})
		if err != nil {
			return fmt.Errorf("local node: %w", err)
		}
		wg.Go(func() {
			if err := n.Run(nodeCtx); err != nil {
				slog.Error("local node failed", "err", err)
				stop()
			}
			if err := n.Close(); err != nil {
				slog.Error("closing the local node failed", "err", err)
			}
		})
		opts.LocalNode = n.Handler()
	}
	p, err := panel.New(ctx, opts)
	if err != nil {
		return err
	}
	defer p.Close() //nolint:errcheck // nothing left to do about it

	jobs := make(chan error, 1)
	jobCtx, stopJobs := context.WithCancel(context.Background())
	defer stopJobs()
	go func() {
		jobs <- p.Run(jobCtx)
		stop()
	}()

	// Event streams never end by themselves, so shutting down cancels them.
	reqCtx, endRequests := context.WithCancel(context.Background())
	defer endRequests()
	srv := &http.Server{
		Handler:           p.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		BaseContext:       func(net.Listener) context.Context { return reqCtx },
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelDebug),
	}
	served := make(chan error, 1)
	go func() {
		if scheme == "https" {
			served <- srv.ServeTLS(ln, *cert, *key)
		} else {
			served <- srv.Serve(ln)
		}
		stop()
	}()

	started(f, welcome(scheme, host, *publicURL, ln.Addr(), p.SetupCode()), p.SetupCode(), stop)
	<-ctx.Done()
	stop() // a second Ctrl+C ends the process at once
	slog.Info("stopping; games keep running")
	endRequests()
	timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(timeout); err != nil {
		srv.Close()
	}
	stopJobs()
	err = <-jobs
	if e := <-served; !errors.Is(e, http.ErrServerClosed) {
		err = errors.Join(err, e)
	}
	return err
}

func listenOn(address string) (net.Listener, error) {
	path, ok := strings.CutPrefix(address, "unix:")
	if !ok {
		return net.Listen("tcp", address)
	}
	if c, err := net.Dial("unix", path); err == nil {
		c.Close()
		return nil, fmt.Errorf("%s is in use by another process", path)
	}
	// A socket left over from a crash would block the address for good.
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
		os.Remove(path) //nolint:errcheck // Listen reports what is wrong
	}
	defer limitSocket()()
	return net.Listen("unix", path)
}

// portsOf leaves out what has none, such as a Unix socket.
func portsOf(addresses ...string) (ports []int) {
	for _, a := range addresses {
		if _, port, err := net.SplitHostPort(a); err == nil {
			if n, err := net.LookupPort("tcp", port); err == nil {
				ports = append(ports, n)
			}
		}
	}
	return ports
}

// welcome prints where the panel is and returns that.
func welcome(scheme, host, publicURL string, addr net.Addr, code string) string {
	if tcp, ok := addr.(*net.TCPAddr); publicURL == "" && ok {
		if !tcp.IP.IsUnspecified() {
			host = tcp.IP.String()
		}
		publicURL = scheme + "://" + net.JoinHostPort(host, strconv.Itoa(tcp.Port))
	} else if publicURL == "" {
		publicURL = "unix:" + addr.String()
	}
	fmt.Printf("\n  %s %s is running at %s\n", brand.Name, version.Version, publicURL)
	if code != "" {
		fmt.Printf("\n  Open it to create the first admin account.\n  Setup code: %s\n", code)
	}
	fmt.Println()
	return publicURL
}

// detectHost returns the address other machines most likely reach us at: the
// source address of the default route. Nothing is sent. Behind a cloud
// provider's NAT it is a private one, which --public-host or the node's
// settings correct.
func detectHost() string {
	for _, target := range []string{"1.1.1.1:53", "[2606:4700:4700::1111]:53"} {
		if c, err := net.Dial("udp", target); err == nil {
			ip := c.LocalAddr().(*net.UDPAddr).IP.String()
			c.Close()
			return ip
		}
	}
	return "127.0.0.1"
}

func parseProxies(list string) (out httpx.Proxies, err error) {
	for _, s := range strings.Split(list, ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, e := netip.ParseAddr(s)
			if e != nil {
				return nil, usageError(fmt.Sprintf("--trusted-proxy: %q is not a network like 10.0.0.0/8", s))
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

func runNode(args []string) error {
	f := newFlags("node")
	panelURL := f.String("panel", "", "`URL` of the panel, e.g. https://panel.example.com (required)")
	token := f.String("token", "", "`token` shown when the node was created (required)")
	insecure := f.Bool("insecure", false, "allow plain http to a public address; others on the way can read the token")
	driver := f.String("driver", "", "how to run games: systemd-system, systemd-user or process (default: the best that works)")
	if err := f.parse(args, 0); err != nil {
		return err
	}
	if *panelURL == "" || *token == "" {
		return usageError("--panel and --token are required; the panel shows both when you add a node")
	}
	if err := platform.MkdirPrivate(f.data); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	tun := tunnel.Options{Panel: *panelURL, Token: *token, Insecure: *insecure, Log: slog.Default(), UserAgent: brand.Slug + "/" + version.Version}
	n, err := node.New(node.Options{DataDir: f.data, Log: slog.Default(), Driver: *driver, Panel: &tun})
	if err != nil {
		return err
	}
	defer n.Close() //nolint:errcheck // nothing left to do about it
	ran := make(chan error, 1)
	go func() {
		ran <- n.Run(ctx)
		stop()
	}()
	tun.Handler = n.Handler()
	err = tunnel.Run(ctx, tun)
	stop()
	slog.Info("stopping; games keep running")
	return errors.Join(err, <-ran)
}
