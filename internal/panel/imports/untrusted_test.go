package imports

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/imports/importtest"
	"github.com/0xDxTz/game-panel/internal/template"
)

// A panel on the internet names its nodes itself. That must not be enough to
// have this panel fetch something from its own network.
func TestAPublicPanelCannotNamePrivateNodes(t *testing.T) {
	serve := func(answer string) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(answer)) }))
		t.Cleanup(s.Close)
		return s
	}
	panel, inside := serve("{}"), serve("secret")
	base, err := url.Parse(panel.URL) // http://127.0.0.1:…
	if err != nil {
		t.Fatal(err)
	}
	link := strings.Replace(inside.URL, "127.0.0.1", "localhost", 1) + "/admin?token=x"
	for _, public := range []bool{false, true} {
		isPrivate = func(netip.Addr) bool { return !public }
		r := newRemote(base, keys{}, time.Millisecond)
		r.trust("localhost") // "a node"
		if err := r.call(t.Context(), http.MethodGet, application, "nodes", nil, nil); err != nil {
			t.Fatal(err)
		}
		res, err := r.download(t.Context(), link)
		if err == nil {
			res.Body.Close()
		}
		if public != (err != nil) || (public && !strings.Contains(err.Error(), "private")) {
			t.Errorf("panel on the internet %v: %v", public, err)
		}
		r.close()
	}
	isPrivate = func(netip.Addr) bool { return true }
}

func TestAPlanIsLimitedInSize(t *testing.T) {
	e := start(t, importtest.Pterodactyl1)
	e.s.budget = 6 << 20
	page := 0
	e.old.Fault = func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.HasSuffix(r.URL.Path, "/users") {
			return false
		}
		page++ // no end, and a megabyte each
		w.Write([]byte(`{"data":[{"attributes":{"id":1,"username":"` + strings.Repeat("a", 1<<20) + `"}}],"meta":{"pagination":{"total_pages":1000000}}}`))
		return true
	}
	code, body := e.do("POST", "/api/imports", e.keys(), nil)
	if code != 400 || !strings.Contains(body, "more to tell") || page > 8 {
		t.Errorf("%d %s after %d pages", code, body, page)
	}
}

// A node that accepts the request and then says nothing must not hold the import forever.
func TestSilentNode(t *testing.T) {
	old := stallTime
	stallTime = 200 * time.Millisecond
	t.Cleanup(func() { stallTime = old }) // after the import has ended, see start
	e := start(t, importtest.Pterodactyl1)
	hold := make(chan struct{})
	defer close(hold)
	var mu sync.Mutex
	asked := 0
	e.old.Download = func(_ http.ResponseWriter, r *http.Request, _ string) bool {
		mu.Lock()
		asked++
		mu.Unlock()
		select {
		case <-r.Context().Done():
		case <-hold:
		}
		return true
	}
	imp := e.plan()
	e.run(imp.ID, api.RunImportRequest{Servers: withFiles("4")})
	s := srv(e.ended(imp.ID), "Echo")
	mu.Lock()
	defer mu.Unlock()
	if s.State != "failed" || !strings.Contains(s.Error, "did not answer in time") || asked != copyTries {
		t.Errorf("asked %d times: %+v", asked, s)
	}
}

func TestLongValuesAreNotTaken(t *testing.T) {
	tpl := template.Template{Variables: []template.Variable{{Key: "MOTD", Name: "Message", Type: "string"}, {Key: "SEED", Name: "Seed", Type: "string"}}}
	out := settle(tpl, map[string]string{"MOTD": "MOTD", "SEED": "SEED"}, &source{Env: map[string]string{"MOTD": strings.Repeat("a", 5000), "SEED": "7"}})
	if out.variables["MOTD"] != "" || out.variables["SEED"] != "7" || len(out.warnings) != 1 {
		t.Errorf("%d bytes, %v %v", len(out.variables["MOTD"]), out.variables["SEED"], out.warnings)
	}
}

// While a request to run waits, another run can come and go. Working from the
// old plan would bring the same servers over twice.
func TestRunFromAnOldPlanIsRefused(t *testing.T) {
	e := start(t, importtest.Pterodactyl1)
	imp := e.plan()
	saved, err := e.st.GetImport(t.Context(), imp.ID)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/", nil)
	r.SetPathValue("iid", imp.ID)
	if err := e.s.unchanged(r, saved); err != nil {
		t.Errorf("the present plan: %v", err)
	}
	e.run(imp.ID, api.RunImportRequest{Servers: []api.ImportServerChoice{{SourceID: "4"}}})
	e.ended(imp.ID)
	if err := e.s.unchanged(r, saved); err == nil {
		t.Error("accepted after another run")
	}
	if err := e.st.DeleteImport(t.Context(), imp.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.s.unchanged(r, saved); err == nil {
		t.Error("accepted after a delete")
	}
}
