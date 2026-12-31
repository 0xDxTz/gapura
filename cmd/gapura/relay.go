package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/0xDxTz/gapura/internal/netguard"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/relay"
)

// runRelay is a way in for people whose home cannot be reached: it runs on a
// machine with a public address and needs nothing else of Gapura there.
func runRelay(args []string) error {
	cmd := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	f := newFlags(strings.TrimSpace("relay " + cmd))
	f.Lookup("data").DefValue = defaultData() + "-relay"
	f.data = defaultData() + "-relay"
	switch cmd {
	case "":
		return serveRelay(f, args)
	case "add":
		if err := f.parse(args, 1); err != nil {
			return err
		}
		name, msg := httpx.CleanName(f.Arg(0))
		if msg != "" {
			return usageError("the name for the home: " + msg)
		}
		code, err := relay.AddToken(f.data, name)
		if err != nil {
			return err
		}
		fmt.Printf("The relay code for %q. It is a secret, and shown only now:\n\n  %s\n\nEnter it in the panel on the page of the node.\n", name, code)
		if a, err := netip.ParseAddr(code.Host); err == nil && netguard.IsPrivate(a) {
			fmt.Fprintf(os.Stderr, "\nNote: %s is not a public address. Start the relay with --public-host and its public name or address, then make a new code.\n", a)
		}
		return nil
	case "list":
		if err := f.parse(args, 0); err != nil {
			return err
		}
		list, err := relay.Tokens(f.data)
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "NAME\tID\tCREATED")
		for _, t := range list {
			fmt.Fprintf(w, "%s\t%s\t%s\n", t.Name, t.ID, t.Created.Format("2006-01-02"))
		}
		return w.Flush()
	case "revoke":
		if err := f.parse(args, 1); err != nil {
			return err
		}
		if err := relay.RevokeToken(f.data, f.Arg(0)); err != nil {
			return err
		}
		fmt.Println("Revoked. A running relay ends its connections within seconds.")
		return nil
	}
	return usageError(fmt.Sprintf("unknown command relay %q; use add, list or revoke, or nothing to run it", cmd))
}

func serveRelay(f *flags, args []string) error {
	listen := f.String("listen", ":8421", "`address` where the machines at home call")
	host := f.String("public-host", "", "`host` name or IP address of this machine, for them and for players (default: detected)")
	ports := f.String("ports", "25565-25664", "public `ports` to give out, first-last")
	domain := f.String("domain", "", "`domain` for names such as survival.budi.play.example; needs the DNS record *.play.example\npointing to this machine")
	java := f.String("java-listen", ":25565", "with --domain, `address` where players of all Minecraft: Java Edition servers connect;\nthe name they typed tells which one they want")
	limits := relay.DefaultLimits
	f.IntVar(&limits.Ports, "max-ports", limits.Ports, "`ports` for each home")
	f.IntVar(&limits.Conns, "max-connections", limits.Conns, "`players` at a time for each home")
	f.IntVar(&limits.PerIP, "max-per-address", limits.PerIP, "`connections` at a time from one address")
	f.IntVar(&limits.Mbit, "mbit", limits.Mbit, "`megabits` per second for each home, both directions together; 0 = no limit")
	if err := f.parse(args, 0); err != nil {
		return err
	}
	a, b, _ := strings.Cut(*ports, "-")
	first, err1 := strconv.Atoi(strings.TrimSpace(a))
	last, err2 := strconv.Atoi(strings.TrimSpace(b))
	if err1 != nil || err2 != nil || first < 1024 || last < first || last > 65535 {
		return usageError("--ports must look like 25565-25664, from 1024 on")
	}
	if limits.Ports < 1 || limits.Conns < 1 || limits.PerIP < 1 || limits.Mbit < 0 {
		return usageError("limits must be at least 1; only --mbit can be 0")
	}
	if *host == "" {
		*host = detectHost()
	}
	if !relay.ValidHost(*host) {
		return usageError("--public-host must be a host name or IP address without a port")
	}
	if ip, err := netip.ParseAddr(*host); err == nil && netguard.IsPrivate(ip) {
		slog.Warn("this machine only knows a private address; set --public-host to the public one, or nobody outside finds it", "address", ip)
	}
	if *domain != "" && (!relay.ValidHost(*domain) || !strings.Contains(*domain, ".")) {
		return usageError("--domain must look like play.example.com")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return relay.RunServer(ctx, relay.ServerOptions{Dir: f.data, Listen: *listen, Host: *host, First: first, Last: last, Limits: limits, Domain: *domain, Java: *java, Log: slog.Default(),
		Ready: func(a net.Addr) {
			fmt.Printf("\n  The relay is running at %s, with ports %d to %d for players.\n  Let a home use it: gapura relay add NAME\n\n", relay.Describe(*host, a), first, last)
		}})
}
