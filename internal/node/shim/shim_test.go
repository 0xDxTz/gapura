package shim

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/platform/platformtest"
)

func texts(lines []api.ConsoleLine) string {
	var out []string
	for _, l := range lines {
		out = append(out, fmt.Sprintf("%d.%d %s", l.Run, l.Seq, l.Text))
	}
	return strings.Join(out, "|")
}

func appendText(t *testing.T, path string, run int64, lines ...string) {
	t.Helper()
	l, err := OpenLog(path, run)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, s := range lines {
		if err := l.Append([]api.ConsoleLine{{Text: s}}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLogContinuesNumbering(t *testing.T) {
	path := filepath.Join(t.TempDir(), LogFile)
	appendText(t, path, 5, "a", "b")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"seq":3,"run":5,"te`) // power loss
	f.Close()
	appendText(t, path, 5, "c")
	appendText(t, path, 6, "d")
	if got := texts(Tail(path, Cursor{}, 10)); got != "5.1 a|5.2 b|5.3 c|6.1 d" {
		t.Error(got)
	}
	if got := texts(Tail(path, Cursor{5, 2}, 10)); got != "5.3 c|6.1 d" {
		t.Error(got)
	}
	if got := texts(Tail(path, Cursor{}, 2)); got != "5.3 c|6.1 d" {
		t.Error(got)
	}
}

func TestLogRotates(t *testing.T) {
	path := filepath.Join(t.TempDir(), LogFile)
	l, err := OpenLog(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	big := strings.Repeat("x", 4000)
	for range 5 * maxLogBytes / 4000 {
		l.Append([]api.ConsoleLine{{Text: big}})
	}
	last := l.last
	l.Close()
	var total int64
	files, _ := os.ReadDir(filepath.Dir(path))
	for _, f := range files {
		info, _ := f.Info()
		total += info.Size()
	}
	if len(files) != 2 || total > 2*maxLogBytes+10_000 {
		t.Errorf("%d files with %d bytes", len(files), total)
	}
	tail := Tail(path, Cursor{}, 100)
	if len(tail) != 100 || CursorOf(tail[99]) != last {
		t.Errorf("tail has %d lines", len(tail))
	}
	for i := range tail[1:] { // also across the two files
		if tail[i+1].Seq != tail[i].Seq+1 {
			t.Fatal("gap in the tail")
		}
	}
}

func testHub(t *testing.T, ready string) *hub {
	log, err := OpenLog(filepath.Join(t.TempDir(), LogFile), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	var re *regexp.Regexp
	if ready != "" {
		re = regexp.MustCompile(ready)
	}
	return newHub(log, re, Status{Run: 1})
}

func TestSlowWatcherSkipsButNeverBlocks(t *testing.T) {
	h := testHub(t, "")
	w := &watcher{lines: true, gen: -1}
	for i := range 3 * ringLines {
		h.add("out", fmt.Sprint(i))
	}
	h.update(func(s *Status) { s.Exit = &Exit{Code: 9} })
	next := int64(2*ringLines + 1) // the oldest line still there
	for {
		ev, wait := h.poll(w)
		if wait != nil {
			t.Fatal("the end was not delivered")
		}
		for _, l := range ev.Lines {
			if l.Seq != next || l.Text != fmt.Sprint(next-1) {
				t.Fatalf("got line %d %q, want %d", l.Seq, l.Text, next)
			}
			next++
		}
		if ev.Status != nil {
			if next != 3*ringLines+1 || ev.Status.Exit.Code != 9 {
				t.Errorf("exit after line %d", next)
			}
			return
		}
	}
}

func TestRingIsBoundedInBytes(t *testing.T) {
	h := testHub(t, "")
	for range 1000 {
		h.add("out", strings.Repeat("x", 4000))
	}
	sum := 0
	for _, l := range h.ring {
		sum += len(l.Text)
	}
	if sum > ringBytes || sum != h.bytes || h.next-h.first != int64(sum/4000) {
		t.Errorf("%d bytes in the ring, counted %d, lines %d", sum, h.bytes, h.next-h.first)
	}
}

func TestReadyIgnoresColour(t *testing.T) {
	h := testHub(t, `^\[INFO\] Done`)
	if h.saysReady("not Done") {
		t.Error("too early")
	}
	if !h.saysReady("\x1b[1m[INFO]\x1b[0m Done (3s)!") {
		t.Error("not recognised")
	}
	h.markReady()
	if !h.snapshot().Ready || h.saysReady("[INFO] Done") {
		t.Error("ready once is enough")
	}
}

func TestConfigReplacesOldRun(t *testing.T) {
	dir := t.TempDir()
	if err := writeJSON(filepath.Join(dir, exitFile), Exit{Run: 1}); err != nil {
		t.Fatal(err)
	}
	if ReadExit(dir, 1) == nil || ReadExit(dir, 2) != nil {
		t.Error("exit records must be matched by run")
	}
	if err := WriteConfig(dir, Config{Run: 2}); err != nil {
		t.Fatal(err)
	}
	if ReadExit(dir, 1) != nil {
		t.Error("the old record is still there")
	}
	if info, _ := os.Stat(filepath.Join(dir, configFile)); info.Mode().Perm() != platformtest.Mode(0o600) {
		t.Error("the config holds secrets and is", info.Mode())
	}
}
