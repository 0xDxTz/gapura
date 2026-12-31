package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/brand"
	"github.com/0xDxTz/gapura/internal/platform"
)

const osUsage = `
On Windows also, and what a double click on gapura.exe does is the first without
the background:

  start                    run the panel in the background and open it in the browser
  stop                     stop that panel; games keep running

Both read their settings from gapura.env in the data directory.
`

const (
	settingsFile = "gapura.env"
	logFile      = "gapura.log"
	codeFile     = "setup-code"
)

func defaultData() string {
	if dir, err := os.UserCacheDir(); err == nil { // %LocalAppData%: never synchronised to other machines
		return filepath.Join(dir, brand.Name)
	}
	return filepath.Join(`C:\ProgramData`, brand.Name)
}

func checkOwner(string, fs.FileInfo) error { return nil }

func limitSocket() (restore func()) { return func() {} }

// osCommand runs a command that only this system has.
func osCommand(args []string) (known bool, err error) {
	if len(args) == 0 {
		if !ownsConsole() {
			return false, nil
		}
		// Somebody double-clicked the program. Without this pause the window
		// would take the reason with it.
		if err = doubleClicked(); err != nil {
			fmt.Fprintf(os.Stderr, "\n  %v\n\n  Press Enter to close this window.", err)
			bufio.NewReader(os.Stdin).ReadString('\n') //nolint:errcheck // any answer will do
		}
		return true, nil
	}
	switch args[0] {
	case "start":
		return true, start(args[1:])
	case "stop":
		return true, stop(args[1:])
	}
	return false, nil
}

// ownsConsole tells whether the window was opened for us alone, which is the
// case after a double click and not in a terminal.
func ownsConsole() bool {
	var pids [4]uint32
	n, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&pids)), uintptr(len(pids)))
	return n == 1
}

func doubleClicked() error {
	f := newFlags("serve")
	if err := desktopSettings(f.data); err != nil {
		return err
	}
	if address, setup := running(); address != "" {
		return open(address, f.data, setup)
	}
	fmt.Printf("\n  Starting %s. The panel runs as long as this window is open; games go on without it.\n", brand.Name)
	return serve([]string{"--open"})
}

// desktopSettings reads the settings into the environment, where the flags
// look. On a computer at home the panel is for that computer until somebody
// decides otherwise; games are reachable in any case.
func desktopSettings(data string) error {
	file := filepath.Join(data, settingsFile)
	b, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	lines := strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n")
	for i, line := range append(lines, "GAPURA_LISTEN=127.0.0.1:8420", "GAPURA_SFTP_LISTEN=127.0.0.1:2022") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || !strings.HasPrefix(key, strings.ToUpper(brand.Slug)+"_") {
			return fmt.Errorf("%s, line %d: expected something like GAPURA_LISTEN=127.0.0.1:8420", file, i+1)
		}
		if _, set := os.LookupEnv(key); !set {
			os.Setenv(key, strings.Trim(strings.TrimSpace(value), `"`))
		}
	}
	return nil
}

// running asks whether a panel answers at the address of the settings.
func running() (address string, needsSetup bool) {
	port := os.Getenv("GAPURA_LISTEN")
	port = port[strings.LastIndexByte(port, ':')+1:]
	scheme := "http"
	if os.Getenv("GAPURA_TLS_CERT") != "" {
		scheme = "https" // its certificate is for another name, so this only finds out for http
	}
	address = scheme + "://127.0.0.1:" + port
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get(address + "/api/bootstrap")
	if err != nil {
		return "", false
	}
	defer res.Body.Close()
	var b api.Bootstrap
	if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&b) != nil || b.Name != brand.Name {
		return "", false
	}
	return address, b.NeedsSetup
}

// open shows the panel in the browser, with the setup code filled in when
// there is no account yet.
func open(address, data string, setup bool) error {
	if code, err := os.ReadFile(filepath.Join(data, codeFile)); setup && err == nil {
		address += "/?token=" + url.QueryEscape(strings.TrimSpace(string(code)))
	}
	target, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, nil, target, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		fmt.Printf("\n  Open %s in your browser.\n", address)
	}
	return nil
}

func osFlags(f *flags) { f.Bool("open", false, "open the panel in the browser when it is ready") }

// started is told when the panel is ready, and prepares for being stopped.
func started(f *flags, address, code string, quit func()) {
	file := filepath.Join(f.data, codeFile)
	if code == "" {
		os.Remove(file) //nolint:errcheck // it is worthless now
	} else if err := os.WriteFile(file, []byte(code), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "gapura:", err)
	}
	if f.Lookup("open").Value.String() == "true" {
		open(address, f.data, code != "") //nolint:errcheck // the address is in the window as well
	}
	name, err := stopEvent(f.data)
	if err != nil {
		return
	}
	event, err := windows.CreateEvent(nil, 1, 0, name)
	if err != nil && event == 0 {
		return
	}
	windows.ResetEvent(event) //nolint:errcheck // left over from a "stop" that found nobody
	go func() {
		if r, _ := windows.WaitForSingleObject(event, windows.INFINITE); r == windows.WAIT_OBJECT_0 {
			quit()
		}
	}()
}

// stopEvent names what "gapura stop" rings, one for each data directory.
func stopEvent(data string) (*uint16, error) {
	sum := sha256.Sum256([]byte(strings.ToLower(data)))
	return windows.UTF16PtrFromString(fmt.Sprintf(`Global\%s-stop-%x`, brand.Slug, sum[:8]))
}

func start(args []string) error {
	f := newFlags("start")
	quiet := f.Bool("no-browser", false, "do not open the panel in the browser")
	if err := f.parse(args, 0); err != nil {
		return err
	}
	if err := desktopSettings(f.data); err != nil {
		return err
	}
	address, setup := running()
	if address == "" {
		if err := platform.MkdirPrivate(f.data); err != nil {
			return err
		}
		log := filepath.Join(f.data, logFile)
		if info, err := os.Stat(log); err == nil && info.Size() > 5<<20 {
			platform.Rename(log, log+".1") //nolint:errcheck // then it goes on growing
		}
		out, err := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
		defer out.Close()
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		child, err := platform.Detach(func() *exec.Cmd {
			cmd := exec.Command(exe, "serve", "--data", f.data)
			cmd.Stdout, cmd.Stderr = out, out
			return cmd
		})
		if err != nil {
			return err
		}
		go func() { child.Wait(); cancel() }()
		for deadline := time.Now().Add(time.Minute); address == ""; address, setup = running() {
			select {
			case <-ctx.Done():
				return fmt.Errorf("the panel did not start; the reason is at the end of %s", log)
			case <-time.After(200 * time.Millisecond):
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("the panel does not answer yet; its log is %s", log)
			}
		}
	}
	fmt.Printf("%s runs at %s\n", brand.Name, address)
	if code, err := os.ReadFile(filepath.Join(f.data, codeFile)); setup && err == nil {
		fmt.Printf("Setup code: %s\n", code)
	}
	if *quiet {
		return nil
	}
	return open(address, f.data, setup)
}

func stop(args []string) error {
	f := newFlags("stop")
	if err := f.parse(args, 0); err != nil {
		return err
	}
	name, err := stopEvent(f.data)
	if err != nil {
		return err
	}
	event, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		fmt.Println("The panel is not running.")
		return nil
	}
	if err != nil {
		return err
	}
	if err := windows.SetEvent(event); err != nil {
		return err
	}
	windows.CloseHandle(event)
	// The event is gone when the process that waited for it is.
	for deadline := time.Now().Add(40 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		event, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
		if err != nil {
			fmt.Println("The panel is stopped. Games keep running.")
			return nil
		}
		windows.CloseHandle(event)
	}
	return errors.New("the panel did not stop within 40 seconds")
}
