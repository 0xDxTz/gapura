package shim_test

import (
	"testing"

	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/template"
)

func TestMemoryLimit(t *testing.T) {
	r := launch(t, "hungry", shim.Config{MemoryMB: 64, CPUPercent: 50, Stop: template.Stop{Command: "stop"}})
	if e := r.exit(); !e.OutOfMemory || e.Code == 0 || e.Reason != shim.ByItself {
		t.Errorf("%+v", e)
	}
	r.reads("sys: Killed by the system: it needed more than its memory limit of 64 MB.")
}
