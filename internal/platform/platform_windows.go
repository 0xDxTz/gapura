package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Name is the system this program was built for.
const Name = Windows

// Rename is os.Rename with patience.
func Rename(from, to string) error {
	return Patiently(func() error { return os.Rename(from, to) })
}

// Patiently repeats a change to a file or directory for up to two seconds:
// virus scanners, the search index or our own readers have it open for a
// moment, and Windows then refuses to move or replace it.
func Patiently(change func() error) error {
	for wait := time.Millisecond; ; wait *= 2 {
		err := change()
		if err == nil || wait > time.Second || !InUse(err) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return err
		}
		time.Sleep(wait)
	}
}

// InUse tells that another program has the file open and does not share it.
func InUse(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(err, windows.ERROR_USER_MAPPED_FILE)
}

// MkdirPrivate makes a directory that only its owner can look into, and the
// system and administrators, who can anyway. In a profile that is so already,
// but everything on D:\ is open to all users of the machine. The rights of a
// directory that exists are left as somebody chose them.
func MkdirPrivate(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return err
	}
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	if err := windows.CreateDirectory(path, &sa); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return &os.PathError{Op: "mkdir", Path: dir, Err: err}
	}
	return nil
}

// Detach starts a program that goes on without us: with a hidden console of its
// own, so that neither Ctrl+C nor closing our window reaches it, and out of the
// job that some programs keep what they start in. Not every job allows that,
// so command may be asked twice for the program to start.
func Detach(command func() *exec.Cmd) (*os.Process, error) {
	start := func(flags uint32) (*os.Process, error) {
		cmd := command()
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | flags}
		err := cmd.Start()
		return cmd.Process, err
	}
	p, err := start(windows.CREATE_BREAKAWAY_FROM_JOB)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return start(0)
	}
	return p, err
}

// lockAt is far beyond the content of any lock file: Windows keeps others from
// even reading a range that is locked.
const lockAt = 1 << 30

// Lock takes the lock on f, which the system gives back when the process ends,
// however it ends. With wait it waits for whoever has it, otherwise it fails.
func Lock(f *os.File, wait bool) error {
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK)
	if !wait {
		flags |= windows.LOCKFILE_FAIL_IMMEDIATELY
	}
	return windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{Offset: lockAt})
}

func Unlock(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &windows.Overlapped{Offset: lockAt})
}

// Release is what the system calls itself, and its kernel.
func Release() (name, kernel string) {
	v := windows.RtlGetVersion()
	if name = RegistryText(`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "ProductName"); name == "" {
		name = "Windows"
	}
	if v.BuildNumber >= 22000 { // the entry was never updated
		name = strings.Replace(name, "Windows 10", "Windows 11", 1)
	}
	return name, fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}

// RegistryText reads an entry about the machine, or "".
func RegistryText(path, name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	s, _, _ := k.GetStringValue(name)
	return strings.TrimSpace(s)
}
