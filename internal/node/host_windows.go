package node

import (
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/0xDxTz/gapura/internal/api"
)

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")

func describeSystem(info *api.NodeInfo) {
	v := windows.RtlGetVersion()
	info.OS = "Windows"
	info.Kernel = fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
	if name := registryText(`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "ProductName"); name != "" {
		if v.BuildNumber >= 22000 { // the entry was never updated
			name = strings.Replace(name, "Windows 10", "Windows 11", 1)
		}
		info.OS = name
	}
	info.CPUModel = registryText(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")
}

func registryText(path, name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	s, _, _ := k.GetStringValue(name)
	return strings.TrimSpace(s)
}

// bootID changes with every start of the machine and every time the user signs
// in, because signing out ends all programs. Turning the computer off is often
// only that: Windows then keeps its kernel for a faster start.
func bootID() (string, error) {
	var boot uint64
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management\PrefetchParameters`, registry.QUERY_VALUE); err == nil {
		boot, _, _ = k.GetIntegerValue("BootId")
		k.Close()
	}
	var stats struct { // TOKEN_STATISTICS
		id, session windows.LUID
		_           [40]byte
	}
	var n uint32
	err := windows.GetTokenInformation(windows.GetCurrentProcessToken(), windows.TokenStatistics,
		(*byte)(unsafe.Pointer(&stats)), uint32(unsafe.Sizeof(stats)), &n)
	return fmt.Sprintf("%d-%x-%x", boot, uint32(stats.session.HighPart), stats.session.LowPart), err
}

// memory returns total and used bytes; caches count as free.
func memory() (total, used int64) {
	var st struct { // MEMORYSTATUSEX
		length, load     uint32
		total, available uint64
		_                [5]uint64
	}
	st.length = uint32(unsafe.Sizeof(st))
	if ok, _, _ := kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&st))); ok == 0 {
		return 0, 0
	}
	return int64(st.total), int64(st.total - st.available)
}

// cpu is how busy the machine was since the last call, in percent.
func (m *hostMeter) cpu() float64 {
	var idle, kernel, user uint64 // in units of 100 ns; kernel includes idle
	ok, _, _ := kernel32.NewProc("GetSystemTimes").Call(
		uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if ok == 0 {
		return 0
	}
	return m.since(int64(kernel+user-idle), int64(kernel+user))
}

func load1() float64 { return 0 } // there is no such number

func uptime() time.Duration { return windows.DurationSinceBoot() }
