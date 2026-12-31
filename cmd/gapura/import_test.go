//go:build linux

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/imports/importtest"
)

const importAddr = "127.0.0.1:22600"

// TestImport brings a server over from an imitated old panel into the real
// program and starts it there. GAPURA_BIN names another binary to run, and
// GAPURA_DRIVER how it runs games.
func TestImport(t *testing.T) {
	if testing.Short() {
		t.Skip("runs processes")
	}
	l, err := net.Listen("tcp", importAddr)
	if err != nil {
		t.Skip("port in use: ", err)
	}
	l.Close()
	old := importtest.New(t, importtest.Pterodactyl2)
	old.Link(old.Echo, "greeting.txt", "/home/container/memory.txt")
	old.Link(old.Echo, "outside", "/etc/passwd")

	bin, driver := os.Args[0], "process"
	if b := os.Getenv("GAPURA_BIN"); b != "" {
		bin = b
	}
	if d := os.Getenv("GAPURA_DRIVER"); d != "" {
		driver = d
	}
	cmd := exec.Command(bin, "serve", "--listen", importAddr, "--sftp-listen", "", "--data", filepath.Join(t.TempDir(), "data"), "--driver", driver)
	cmd.Env = append(os.Environ(), "GAPURA_TEST_RUN=1")
	var log bytes.Buffer
	cmd.Stderr = &log
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			cmd.Process.Signal(syscall.SIGTERM)
			cmd.Wait()
		}
	}
	t.Cleanup(stop)
	code := make(chan string, 1)
	go func() {
		setup := regexp.MustCompile(`Setup code: (\S+)`)
		for lines := bufio.NewScanner(out); lines.Scan(); {
			if m := setup.FindStringSubmatch(lines.Text()); m != nil {
				code <- m[1]
			}
		}
	}()
	jar, _ := cookiejar.New(nil)
	client := http.Client{Jar: jar, Timeout: time.Minute}
	must := func(status int, method, path string, body, out any) string {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, "http://"+importAddr+path, bytes.NewReader(b))
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ = io.ReadAll(res.Body)
		if res.StatusCode != status {
			t.Fatalf("%s %s = %d %s, want %d", method, path, res.StatusCode, b, status)
		}
		if out != nil {
			if err := json.Unmarshal(b, out); err != nil {
				t.Fatal(err)
			}
		}
		return string(b)
	}
	eventually := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(50 * time.Second); time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
			if ok() {
				return
			}
		}
		t.Fatalf("timed out waiting: %s", what)
	}
	select {
	case c := <-code:
		must(201, "POST", "/api/setup", api.SetupRequest{Token: c, Username: "root", Email: "root@example.com", Password: "only for this test"}, nil)
	case <-time.After(30 * time.Second):
		t.Fatal("no setup code: ", log.String())
	}
	eventually("the node is online", func() bool {
		var nodes []api.Node
		must(200, "GET", "/api/nodes", nil, &nodes)
		return len(nodes) == 1 && nodes[0].Online
	})

	var imp api.Import
	must(201, "POST", "/api/imports", api.CreateImportRequest{URL: old.URL, ApplicationKey: old.ApplicationKey, ClientKey: old.ClientKey}, &imp)
	if len(imp.Servers) != 4 || len(old.Changes()) > 0 {
		t.Fatalf("%+v, changes there: %v", imp, old.Changes())
	}
	must(202, "POST", "/api/imports/"+imp.ID+"/run", api.RunImportRequest{Users: []string{"2"}, Servers: []api.ImportServerChoice{{SourceID: "4", Files: true}}}, nil)
	eventually("the import ends", func() bool {
		must(200, "GET", "/api/imports/"+imp.ID, nil, &imp)
		return imp.State != "running"
	})
	echo := imp.Servers[3]
	if imp.State != "done" || echo.State != "done" {
		t.Fatalf("%s %s %+v", imp.State, imp.Error, echo)
	}
	if !slices.ContainsFunc(echo.Warnings, func(w string) bool { return strings.Contains(w, "/outside") }) {
		t.Errorf("no word about the dropped link: %q", echo.Warnings)
	}

	path := "/api/servers/" + echo.ServerID
	var d api.ServerDetail
	must(200, "GET", path, nil, &d)
	if d.OwnerName != "owner" || d.State != "offline" || d.Suspended || d.Ports[0].Port != 22690 || d.Limits.DiskMB != 100 || d.Variables["API_TOKEN"] != "tok-very-secret" {
		t.Errorf("%+v", d)
	}
	if got := must(200, "GET", path+"/files/content?path=/greeting.txt", nil, nil); got != "it remembers\n" {
		t.Errorf("greeting.txt = %q", got)
	}
	must(202, "POST", path+"/power", api.PowerRequest{Action: "start"}, nil)
	state := func(want string) func() bool {
		return func() bool { must(200, "GET", path, nil, &d); return d.State == want }
	}
	eventually("it runs", state("running")) // its egg's "done" line was seen, on the port from there
	must(202, "POST", path+"/command", api.CommandRequest{Command: "good morning"}, nil)
	must(202, "POST", path+"/command", api.CommandRequest{Command: "stop"}, nil)
	eventually("it stops", state("offline"))
	if got := must(200, "GET", path+"/files/content?path=/bot.json", nil, nil); !strings.Contains(got, `"port": 22690`) || !strings.Contains(got, `"hello"`) {
		t.Errorf("bot.json = %s", got)
	}

	data := cmd.Args[slices.Index(cmd.Args, "--data")+1]
	console, _ := os.ReadFile(filepath.Join(data, "node", "run", echo.ServerID, "console.log"))
	for _, want := range []string{"Listening on 22690 and 22691 as it's Echo", "echo: good morning", "it remembers"} {
		if !bytes.Contains(console, []byte(want)) {
			t.Errorf("not on the console: %s\n%s", want, console)
		}
	}
	if left := old.Names(old.Echo); slices.ContainsFunc(left, func(n string) bool { return strings.HasSuffix(n, ".tar.gz") }) {
		t.Errorf("left on the old panel: %v", left)
	}
	must(204, "DELETE", path, nil, nil)
	stop()
	for _, secret := range []string{old.ApplicationKey, old.ClientKey, "token=", "tok-very-secret"} {
		if strings.Contains(log.String(), secret) {
			t.Errorf("the log contains %q", secret)
		}
	}
	if t.Failed() {
		t.Log(log.String())
	}
}
