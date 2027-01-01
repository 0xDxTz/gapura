package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/node"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/report"
	"github.com/0xDxTz/gapura/internal/template"
)

const canary = "cAnArY"

// reportOn runs the command as a program of its own. The service managers of the
// machine, which may really have a Gapura, are replaced.
func reportOn(t *testing.T, dir string, args ...string) (out string) {
	t.Helper()
	fakes := t.TempDir()
	if runtime.GOOS != "windows" {
		for name, script := range map[string]string{
			"systemctl":  `case "$*" in *" show "*) [ "$1" = --user ] && printf 'Id=gapura.service\nLoadState=loaded\nActiveState=activating\nSubState=auto-restart\nExecMainStatus=1\nNRestarts=4\n\nId=gapura-node.service\nLoadState=not-found\n';; *) exit 1;; esac`,
			"journalctl": `printf 'Started cAnArY\ngapura: open database /home/cAnArY/gapura.db: file is not a database (26)\ngapura.service: cAnArY\n'`,
			"launchctl":  `printf 'x = {\n\tstate = not running\n\tlast exit code = 1\n}\n'`,
		} {
			if err := os.WriteFile(filepath.Join(fakes, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}
	cmd := exec.Command(os.Args[0], append([]string{"report", "--data", dir}, args...)...)
	cmd.Env = []string{"GAPURA_TEST_RUN=1", "PATH=" + fakes, "HOME=" + filepath.Join(fakes, canary), "GAPURA_PUBLIC_URL=https://" + canary + ".example.com",
		"SYSTEMROOT=" + os.Getenv("SYSTEMROOT"), "LOCALAPPDATA=" + filepath.Join(fakes, canary), "GAPURA_LISTEN=127.0.0.1:9"}
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	if strings.Contains(strings.ToLower(string(b)), strings.ToLower(canary)) || strings.Contains(string(b), dir) {
		t.Errorf("something private in\n%s", b)
	}
	return string(b)
}

type fingerprint struct {
	sum  [32]byte
	mode fs.FileMode
	at   time.Time
}

// snapshot has content, mode and time of everything below dir, and of dir itself.
func snapshot(t *testing.T, dir string) map[string]fingerprint {
	t.Helper()
	all := map[string]fingerprint{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Not d.Info: Windows updates the times in the list of a directory later than
		// those of what is in it.
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		f := fingerprint{mode: info.Mode(), at: info.ModTime()}
		if info.Mode().IsRegular() {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			f.sum = sha256.Sum256(b)
		}
		all[path] = f
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func unchanged(t *testing.T, dir string, fn func()) {
	t.Helper()
	before := snapshot(t, dir)
	fn()
	after := snapshot(t, dir)
	for path, f := range after {
		if before[path] != f {
			t.Errorf("%s was changed: %+v, before %+v", path, f, before[path])
		}
	}
	if len(before) != len(after) {
		t.Errorf("%d files, before %d", len(after), len(before))
	}
}

func has(t *testing.T, text string, lines ...string) {
	t.Helper()
	for _, want := range lines {
		if !strings.Contains(text, "- "+want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
}

func put(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if s, ok := v.(string); ok {
		b = []byte(s)
	}
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), 0o700)
	}
	if err == nil {
		err = os.WriteFile(path, b, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// files makes what a node with two servers leaves, one of them in trouble.
func files(t *testing.T, dir string) {
	t.Helper()
	spec := nodeapi.ServerSpec{ID: "bad", Name: canary, Template: template.Template{ID: canary, Name: canary, Variables: []template.Variable{{Key: "CANARY"}}},
		Variables: map[string]string{"CANARY": canary}, Ports: []api.ServerPort{{Name: "game", Protocol: "tcp", Port: 25565}}, Limits: template.Limits{MemoryMB: 1024}, Start: canary}
	servers := filepath.Join(dir, "node", "servers")
	put(t, filepath.Join(servers, "bad", "spec.json"), spec)
	put(t, filepath.Join(servers, "bad", "state.json"), map[string]any{"state": "install_failed", "install_error": "The install script failed (exit code 6): curl: (6) Could not resolve host: " + canary,
		"ended": nodeapi.Ending{Kind: "install", Code: 6, Why: "name-not-resolved", At: time.Now().Add(-90 * time.Minute)}})
	spec.ID = "good"
	put(t, filepath.Join(servers, "good", "spec.json"), spec)
	put(t, filepath.Join(servers, "good", "state.json"), map[string]any{"state": "offline"})
}

func TestReportWithoutData(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nothing")
	has(t, reportOn(t, dir), "Data directory: missing\n", "Database: missing\n", "Servers: not known\n")
	if _, err := os.Stat(dir); err == nil {
		t.Error("it made the directory")
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	unchanged(t, dir, func() { has(t, reportOn(t, dir), "Data directory: empty\n", "Database: missing\n") })
	file := filepath.Join(t.TempDir(), "file")
	put(t, file, "x")
	has(t, reportOn(t, file), "Data directory: not-readable\n")
}

func TestReportOfAClosedDirectory(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("nothing is closed for this user")
	}
	dir := t.TempDir()
	files(t, dir)
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700) //nolint:errcheck // it is temporary
	has(t, reportOn(t, dir), "Data directory: not-readable\n", "Database: not-readable\n", "Servers: not known\n")
}

// A panel that runs holds its lock and has the database open, with changes that
// are only in the log beside it.
func TestReportChangesNothingInTheDataDirectory(t *testing.T) {
	dir := t.TempDir()
	files(t, dir)
	st, err := panel.OpenStore(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := st.W.Begin() // somebody is writing at this very moment
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO settings (key, value) VALUES ('x', '1')"); err != nil {
		t.Fatal(err)
	}
	n, err := node.New(node.Options{DataDir: dir})
	if err != nil {
		t.Skip(err) // not on this machine
	}
	var schema int
	if err := st.R.QueryRow("PRAGMA user_version").Scan(&schema); err != nil || schema != store.Schema() {
		t.Fatal(schema, err)
	}
	path := filepath.Join(panel.Dir(dir), "gapura.db")
	if got := report.ReadSchema(path, store.Schema()); got.Have != schema || got.Problem != "" {
		t.Errorf("%+v, want %d", got, schema)
	}
	if runtime.GOOS != "windows" { // where nobody else can read a locked file, not even this test
		unchanged(t, dir, func() {
			has(t, reportOn(t, dir), "Data directory: found\n", "Servers: 2 (1 install_failed, 1 offline)\n", "Template: custom\n", "State: install_failed, for about 1 hour\n",
				"Last end: installation, exit code 6, by itself, about 1 hour ago\n", "Reason: name-not-resolved\n", "Install error: name-not-resolved\n", "Changed settings: 1 of a custom template\n")
		})
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := n.Close(); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	// And while nothing runs.
	unchanged(t, dir, func() {
		text := reportOn(t, dir, "--server", canary)
		has(t, text, "Database: schema ")
		if runtime.GOOS == "linux" {
			has(t, text, "Installation: user service\n", "Service: failed, last exit code 1, restarted 4 times, last error: database-damaged\n")
		}
		reportOn(t, dir, "--server", "good")
	})
}

func TestReportOfAnyDatabase(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(panel.Dir(dir), "gapura.db")
	version := func(n int) {
		t.Helper()
		st, err := panel.OpenStore(context.Background(), dir)
		if err == nil {
			_, err = st.W.Exec(fmt.Sprint("PRAGMA user_version = ", n))
		}
		if err != nil {
			t.Fatal(err)
		}
		// Only in the log so far.
		if got := report.ReadSchema(path, store.Schema()); got.Have != n {
			t.Errorf("%+v, want %d", got, n)
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
	}
	see := func(want string) {
		t.Helper()
		unchanged(t, dir, func() { has(t, reportOn(t, dir), "Database: "+want) })
	}
	version(900)
	see("schema 900, newer than this program")
	os.RemoveAll(panel.Dir(dir))
	version(2) // an older one must not be brought up to date
	see("schema 2, older than this program")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	put(t, path, string(b[:5000])) // the disk was full
	put(t, path+"-wal", canary)
	see("schema 2, older than this program")
	os.Remove(path + "-wal")
	put(t, path, canary)
	see("damaged")
	put(t, path, strings.Repeat(canary, 100))
	see("damaged")
	put(t, path, "")
	see("empty")
	put(t, filepath.Join(dir, "node", "servers", "x", "spec.json"), "{"+canary)
	see("empty")
}

func TestServiceManagers(t *testing.T) {
	name, s := unitOf("Id=gapura.service\nLoadState=loaded\nActiveState=inactive\nSubState=dead\nExecMainStatus=0\nNRestarts=0\n\n" +
		"Id=gapura-node.service\nLoadState=loaded\nActiveState=active\nSubState=running\nExecMainStatus=0\nNRestarts=2\n")
	if name != "gapura-node.service" || s == nil || s.State != "running" || s.Restarts != 2 {
		t.Errorf("%s %+v", name, s)
	}
	if _, s := unitOf("Id=gapura.service\nLoadState=not-found\nActiveState=inactive\n"); s != nil {
		t.Errorf("%+v", s)
	}
	if _, s := unitOf(""); s != nil {
		t.Errorf("%+v", s)
	}
	for out, want := range map[string]string{
		"gui/501/dev.dxtz.gapura = {\n\tactive count = 1\n\tstate = running\n\n\tpid = 1\n\tlast exit code = (never exited)\n\n\tspawn = {\n\t\tstate = active\n\t}\n}": "running",
		"gui/501/dev.dxtz.gapura = {\n\tstate = not running\n\tlast exit code = 1: Operation not permitted\n}":                                                          "failed",
		"gui/501/dev.dxtz.gapura = {\n\tstate = not running\n\tlast exit code = 0\n}":                                                                                   "stopped",
	} {
		if s := agentOf(out); s == nil || s.State != want {
			t.Errorf("%q: %+v, want %s", out, s, want)
		}
	}
	if s := agentOf("Could not find service"); s != nil {
		t.Errorf("%+v", s)
	}
	if got := lastError("gapura: first\nlevel=INFO msg=x\ngapura: second\nsystemd: gone\n"); got != "gapura: second" {
		t.Error(got)
	}
}
