package shim_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/node/driver"
	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/platform/platformtest"
	"github.com/0xDxTz/gapura/internal/template"
)

// These tests run real shims with real games on every system. Both are this
// program.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 {
		switch os.Args[1] {
		case "shim":
			os.Exit(shim.Main(os.Args[2:]))
		case "game":
			game(os.Args[2])
		}
	}
	os.Exit(m.Run())
}

func game(kind string) {
	ctrlC := make(chan os.Signal, 1)
	signal.Notify(ctrlC, os.Interrupt)
	switch kind {
	case "polite":
		go func() {
			<-ctrlC
			fmt.Println("saving")
			os.Exit(0)
		}()
	case "stubborn", "child":
	case "hungry":
		var all [][]byte
		for {
			b := make([]byte, 16<<20)
			for i := 0; i < len(b); i += 4096 {
				b[i] = 1
			}
			all = append(all, b)
			fmt.Println("holding", len(all)*16, "MB")
			if len(all) == 64 { // a gigabyte: nobody stops us
				os.Exit(3)
			}
		}
	}
	if kind != "child" {
		child := exec.Command(os.Args[0], "game", "child")
		child.Stdout = os.Stdout
		if err := child.Start(); err != nil {
			fmt.Println(err)
		}
		fmt.Println("pids", os.Getpid(), child.Process.Pid)
		fmt.Printf("Done — höflich\nname> ")
		in := bufio.NewScanner(os.Stdin)
		for in.Scan() {
			if in.Text() == "stop" {
				os.Exit(0)
			}
			if code, err := strconv.Atoi(in.Text()); err == nil {
				os.Exit(code)
			}
			fmt.Println("you said", in.Text())
		}
	}
	time.Sleep(time.Hour)
}

type run struct {
	*testing.T
	drv *driver.Driver
	dir string
}

func launch(t *testing.T, kind string, c shim.Config) *run {
	t.Helper()
	dir := t.TempDir()
	if shim.CheckRunDir(dir) != nil { // the temporary directories of macOS have long names
		short, err := os.MkdirTemp("/tmp", "shim")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(short) })
		dir = short
	}
	drv, err := driver.Detect(t.Context(), driver.Options{DataDir: dir, Force: driver.Process})
	if err != nil {
		t.Fatal(err)
	}
	c.Kind, c.Run, c.Dir, c.Env = shim.KindRun, 1, dir, os.Environ()
	c.Argv = []string{os.Args[0], "game", kind}
	c.Ready = "^Done"
	if c.Stop.TimeoutSeconds == 0 {
		c.Stop.TimeoutSeconds = 20
	}
	if err := shim.WriteConfig(dir, c); err != nil {
		t.Fatal(err)
	}
	if err := drv.Launch(t.Context(), driver.Unit{RunDir: dir, Volume: dir}); err != nil {
		t.Fatal(err)
	}
	r := &run{t, drv, dir}
	t.Cleanup(func() {
		drv.Kill(context.Background(), "", dir) //nolint:errcheck // mostly it is gone already
		r.until("the shim to be gone", func() bool { return shim.PID(dir) == 0 })
	})
	return r
}

func (r *run) until(what string, ok func() bool) {
	r.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			r.Fatalf("waited too long for %s; the console says\n%s", what, strings.Join(r.console(), "\n"))
		}
	}
}

func (r *run) console() (out []string) {
	for _, l := range shim.Tail(filepath.Join(r.dir, shim.LogFile), shim.Cursor{}, 1000) {
		out = append(out, l.Stream+": "+l.Text)
	}
	return out
}

func (r *run) reads(line string) {
	r.Helper()
	r.until(line, func() bool { return slices.Contains(r.console(), line) })
}

func (r *run) do(op, text string) {
	r.Helper()
	if err := shim.Do(r.Context(), r.dir, shim.Request{Op: op, Text: text}); err != nil {
		r.Fatal(err)
	}
}

func (r *run) exit() shim.Exit {
	r.Helper()
	var e *shim.Exit
	r.until("the end", func() bool { e = shim.ReadExit(r.dir, 1); return e != nil })
	return *e
}

// pids are those of the game and its child.
func (r *run) pids() (out []int) {
	r.Helper()
	r.reads("out: name> ") // a prompt, which has no line break
	for _, l := range r.console() {
		if list, ok := strings.CutPrefix(l, "out: pids "); ok {
			for f := range strings.FieldsSeq(list) {
				pid, _ := strconv.Atoi(f)
				out = append(out, pid)
			}
		}
	}
	if len(out) != 2 || !platformtest.Alive(out[0]) || !platformtest.Alive(out[1]) {
		r.Fatalf("the processes are %v", out)
	}
	return out
}

func (r *run) gone(pids []int) {
	r.Helper()
	r.until(fmt.Sprintf("the end of %v", pids), func() bool { return !slices.ContainsFunc(pids, platformtest.Alive) })
}

func TestGameIsHeardAndObeys(t *testing.T) {
	r := launch(t, "polite", shim.Config{Stop: template.Stop{Command: "stop"}})
	pids := r.pids()
	r.reads("out: Done — höflich")
	r.do("command", "grüße")
	r.reads("out: you said grüße")
	r.do("stop", "")
	if e := r.exit(); e.Code != 0 || e.Reason != shim.ByStop || !e.Ready || e.Error != "" {
		t.Errorf("%+v", e)
	}
	r.gone(pids) // the child was not asked, but nothing may stay behind
}

func TestExitCodeIsKept(t *testing.T) {
	r := launch(t, "polite", shim.Config{Stop: template.Stop{Command: "stop"}})
	r.pids()
	r.do("command", "7")
	if e := r.exit(); e.Code != 7 || e.Reason != shim.ByItself || e.OutOfMemory {
		t.Errorf("%+v", e)
	}
}

func TestStopWithoutACommand(t *testing.T) {
	r := launch(t, "polite", shim.Config{Stop: template.Stop{Signal: "SIGINT"}})
	pids := r.pids()
	r.do("stop", "")
	if e := r.exit(); e.Code != 0 || e.Reason != shim.ByStop {
		t.Errorf("%+v", e)
	}
	r.reads("out: saving")
	r.gone(pids)
}

func TestStubbornGameIsKilledWithItsChildren(t *testing.T) {
	r := launch(t, "stubborn", shim.Config{Stop: template.Stop{Signal: "SIGINT", TimeoutSeconds: 1}})
	pids := r.pids()
	r.do("stop", "")
	r.reads("sys: Did not stop within 1s, killing it.")
	if e := r.exit(); e.Reason != shim.ByStop || e.Signal != "SIGKILL" {
		t.Errorf("%+v", e)
	}
	r.gone(pids)
}

// When a shim dies, its game holds the port and nobody can stop it any more.
func TestNothingOutlivesTheShim(t *testing.T) {
	r := launch(t, "stubborn", shim.Config{Stop: template.Stop{Command: "stop"}})
	pids := r.pids()
	t.Cleanup(func() { // without a service manager, what the game started lives on
		for _, pid := range pids[1:] {
			if p, err := os.FindProcess(pid); err == nil {
				p.Kill() //nolint:errcheck // it may be gone
			}
		}
	})
	p, err := os.FindProcess(shim.PID(r.dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Kill(); err != nil {
		t.Fatal(err)
	}
	r.until("the shim to be gone", func() bool { return shim.PID(r.dir) == 0 })
	if err := r.drv.Kill(t.Context(), "", r.dir); err != nil {
		t.Fatal(err)
	}
	r.gone(pids[:1])
}

func TestKillEndsShimAndGame(t *testing.T) {
	r := launch(t, "stubborn", shim.Config{Stop: template.Stop{Command: "stop"}})
	pids := r.pids()
	if err := r.drv.Kill(t.Context(), "", r.dir); err != nil {
		t.Fatal(err)
	}
	r.until("the shim to be gone", func() bool { return shim.PID(r.dir) == 0 })
	r.gone(pids)
}

func TestProgramThatDoesNotExist(t *testing.T) {
	r := launch(t, "polite", shim.Config{Argv: nil})
	r.pids()
	r.do("kill", "")
	r.exit()
	c := shim.Config{Kind: shim.KindRun, Run: 2, Dir: r.dir, Argv: []string{filepath.Join(r.dir, "nothing")}}
	r.until("the shim to be gone", func() bool { return shim.PID(r.dir) == 0 })
	if err := shim.WriteConfig(r.dir, c); err != nil {
		t.Fatal(err)
	}
	if err := r.drv.Launch(t.Context(), driver.Unit{RunDir: r.dir, Volume: r.dir}); err != nil {
		t.Fatal(err)
	}
	var e *shim.Exit
	r.until("the end", func() bool { e = shim.ReadExit(r.dir, 2); return e != nil })
	if e.Code != 127 || !strings.Contains(e.Error, "could not start nothing") {
		t.Errorf("%+v", e)
	}
}
