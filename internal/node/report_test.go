package node

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/0xDxTz/gapura/internal/nodeapi"
)

// ended asks the way the panel does for a report.
func (h *harness) ended(id string) *nodeapi.Ending { h.t.Helper(); return h.told(id).Ended }

func (h *harness) started(id string) *nodeapi.Start { h.t.Helper(); return h.told(id).Started }

func (h *harness) told(id string) nodeapi.Report {
	h.t.Helper()
	status, body := h.call("GET", "/v1/report?server="+id, nil)
	var r nodeapi.Report
	if err := json.Unmarshal([]byte(body), &r); status != 200 || err != nil {
		h.t.Fatalf("%d %s %v", status, body, err)
	}
	return r
}

// What the console says about the reason becomes one word. The line itself
// stays here, and so does everything else that the game wrote.
func TestReport(t *testing.T) {
	dir := t.TempDir()
	h := start(t, dir, "")
	id := newID("report")
	h.create(spec(id, `echo "hello cAnArY"; echo "**** FAILED TO BIND TO PORT! cAnArY" >&2; exit 1`))
	h.power(id, "start")
	h.waitState(id, crashed)
	e := h.ended(id)
	if e == nil || e.Code != 1 || e.Why != "port-in-use" || e.Ready {
		t.Errorf("%+v", e)
	}
	if _, body := h.call("GET", "/v1/report?server="+id, nil); strings.Contains(body, "cAnArY") {
		t.Error(body)
	}
	if status, _ := h.call("GET", "/v1/report?server=nobody", nil); status != 404 {
		t.Error(status)
	}
	if status, _ := h.call("GET", "/v1/report", nil); status != 200 {
		t.Error(status)
	}

	// The command finds the same in the files, while the node runs and after it.
	look := func() {
		t.Helper()
		list, err := Look(dir)
		if err != nil || len(list) != 1 || list[0].State != crashed || list[0].Ended == nil || *list[0].Ended != *e || list[0].Spec.Name != "Test "+id || list[0].Broken {
			t.Errorf("%+v %v", list, err)
		}
	}
	look()
	h.leave()
	look()
	h = start(t, dir, "") // what a restart of the node must not forget
	defer h.finish()
	if now := h.ended(id); now == nil || *now != *e {
		t.Errorf("%+v", now)
	}
	if list, err := Look(t.TempDir()); list != nil || err != nil {
		t.Error(list, err)
	}
}
