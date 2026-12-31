package portmap

import (
	"context"
	"log/slog"
	"net/netip"
	"os"
	"testing"
	"time"
)

// TestRealRouter talks to the router of this machine, so it only runs when asked:
//
//	GAPURA_TEST_ROUTER=1 go test -run TestRealRouter -v ./internal/node/portmap
//
// It opens port 22099 for a moment and closes it again.
func TestRealRouter(t *testing.T) {
	if os.Getenv("GAPURA_TEST_ROUTER") == "" {
		t.Skip("GAPURA_TEST_ROUTER is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	m := New(Options{File: t.TempDir() + "/ports.json", Log: slog.New(slog.NewTextHandler(t.Output(), nil))})
	run, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { m.Run(run); close(done) }()
	m.Enable(true)
	m.Set("test", []Port{{"tcp", 22099}, {"udp", 22099}})
	for s := m.Router(); s.State == Searching || s.State == Off; s = m.Router() {
		time.Sleep(100 * time.Millisecond)
		if ctx.Err() != nil {
			t.Fatal("no verdict")
		}
	}
	time.Sleep(time.Second)
	t.Logf("router: %+v", m.Router())
	t.Logf("server: %+v", m.Server("test"))
	stop()
	<-done

	r, err := DefaultRoute()
	if err != nil {
		t.Fatal(err)
	}
	g, external, err := findIGD(ctx, r, netip.MustParseAddrPort("239.255.255.250:1900"), 1900, "Gapura test")
	if err != nil {
		t.Fatal("UPnP: ", err)
	}
	t.Logf("UPnP reports %v", external)
	for _, p := range []Port{{"tcp", 22099}, {"udp", 22099}} {
		limited, err := g.open(ctx, p, 10*time.Minute)
		if err != nil {
			t.Errorf("open %v: %v", p, err)
			continue
		}
		held, err := g.holds(ctx, p)
		t.Logf("open %v: limited=%v holder=%v %v", p, limited, held, err)
	}
	if hold, err := time.ParseDuration(os.Getenv("GAPURA_TEST_HOLD")); err == nil {
		time.Sleep(hold)
	}
	for _, p := range []Port{{"tcp", 22099}, {"udp", 22099}} {
		if err := g.close(ctx, p); err != nil {
			t.Errorf("close %v: %v", p, err)
		}
	}
}
