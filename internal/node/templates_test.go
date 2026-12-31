package node

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node/driver"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/template"
)

// Installs, starts and stops every template that says it runs on this system,
// macOS or Windows. On Linux the workflow "Verify templates" does more.
func TestRealTemplates(t *testing.T) {
	if os.Getenv("GAPURA_TEST_TEMPLATES") == "" || os.Getenv("GAPURA_TEST_MINECRAFT_EULA") != "true" {
		t.Skip("set GAPURA_TEST_TEMPLATES=1 and GAPURA_TEST_MINECRAFT_EULA=true to download and run many real servers")
	}
	catalog, err := template.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	h := start(t, t.TempDir(), driver.Process)
	defer h.finish()
	for i, tpl := range catalog {
		if !tpl.RunsOn(platform.Name) {
			continue
		}
		t.Run(tpl.ID, func(t *testing.T) {
			h.t = t
			id := newID(fmt.Sprint("tpl", i))
			sp := spec(id, tpl.Start)
			sp.Template, sp.Name, sp.CrashRestart = tpl, "Tëst "+tpl.ID, false
			sp.Ports = nil
			for j, p := range tpl.Ports {
				sp.Ports = append(sp.Ports, api.ServerPort{Name: p.Name, Protocol: p.Protocol, Port: 21100 + 10*i + j})
			}
			sp.Limits = template.Limits{MemoryMB: 2560}
			sp.Variables = map[string]string{}
			for _, v := range tpl.Variables {
				if v.Key == "EULA" {
					sp.Variables[v.Key] = "true"
				}
			}
			h.must("PUT", "/v1/servers/"+id, sp)
			h.must("POST", "/v1/servers/"+id+"/install", nodeapi.InstallRequest{StartAfter: true})
			s, _ := h.n.server(id)
			reach := func(want string, patience time.Duration) {
				t.Helper()
				for begin := time.Now(); s.status().State != want; time.Sleep(200 * time.Millisecond) {
					if st := s.status().State; time.Since(begin) > patience || st == crashed || st == installFailed {
						log := h.log(id)
						t.Fatalf("%s instead of %s:\n%s", st, want, strings.Join(log[max(0, len(log)-40):], "\n"))
					}
				}
			}
			reach(running, 6*time.Minute)
			h.power(id, "stop")
			reach(offline, 2*time.Minute)
			if log := h.log(id); slices.ContainsFunc(log, func(l string) bool { return strings.Contains(l, "killing it") }) {
				t.Errorf("it had to be killed:\n%s", strings.Join(log[max(0, len(log)-20):], "\n"))
			}
			h.must("DELETE", "/v1/servers/"+id, nil)
		})
	}
	h.t = t
}
