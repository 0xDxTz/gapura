package node

import (
	"os"
	"runtime"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node/driver"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/version"
)

func hostInfo(dir string, d *driver.Driver) api.NodeInfo {
	info := api.NodeInfo{
		Version: version.Version, System: platform.Name, Arch: runtime.GOARCH, CPUCores: runtime.NumCPU(),
		Driver: d.Name, Isolation: d.Isolation, Worlds: true, Warnings: append([]string{}, d.Warnings...),
	}
	info.Hostname, _ = os.Hostname()
	describeSystem(&info)
	total, _ := memory()
	info.MemoryMB = int(total >> 20)
	if disk, err := volume.DiskSpace(dir); err == nil {
		info.DiskMB = int(disk.Total >> 20)
	}
	return info
}

type hostMeter struct{ busy, total int64 }

func (m *hostMeter) sample(dir string) api.NodeStats {
	st := api.NodeStats{At: time.Now().UTC(), CPUPercent: round1(m.cpu()), Load1: load1(), UptimeSeconds: int64(uptime().Seconds())}
	_, used := memory()
	st.MemoryUsedMB = int(used >> 20)
	if disk, err := volume.DiskSpace(dir); err == nil {
		st.DiskUsedMB = int((disk.Total - disk.Free) >> 20)
	}
	return st
}

// since turns counters of busy and passed time into percent since the last call.
func (m *hostMeter) since(busy, total int64) (percent float64) {
	if dt := total - m.total; m.total > 0 && dt > 0 {
		percent = 100 * float64(busy-m.busy) / float64(dt)
	}
	m.busy, m.total = busy, total
	return percent
}
