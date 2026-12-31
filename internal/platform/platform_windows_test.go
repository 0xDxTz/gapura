package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMkdirPrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "data")
	if err := MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	if err := MkdirPrivate(dir); err != nil { // the second start
		t.Fatal(err)
	}
	below := filepath.Join(dir, "panel", "x")
	if err := os.MkdirAll(below, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(below, "key")
	if err := os.WriteFile(file, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "secret" {
		t.Fatalf("%q %v", b, err)
	}
	for _, path := range []string{dir, file} {
		out, err := exec.Command("icacls", path).CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, out)
		}
		for _, everybody := range []string{`BUILTIN\Users`, "Everyone", "Authenticated Users"} {
			if strings.Contains(string(out), everybody) {
				t.Errorf("open to others: %s", out)
			}
		}
	}
}

func TestLockEndsWithItsOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	open := func() *os.File {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	a, b := open(), open()
	if err := Lock(a, false); err != nil {
		t.Fatal(err)
	}
	if Lock(b, false) == nil {
		t.Fatal("locked twice")
	}
	if _, err := a.WriteAt([]byte("42"), 0); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); string(got) != "42" { // what the lock says is for others to read
		t.Errorf("%q %v", got, err)
	}
	a.Close()
	if err := Lock(b, false); err != nil {
		t.Error(err)
	}
}

func TestRenameWaitsForReaders(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "new"), filepath.Join(dir, "old")
	for _, p := range []string{from, to} {
		if err := os.WriteFile(p, []byte(filepath.Base(p)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reader, err := os.Open(to)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() { reader.Close() })
	if err := Rename(from, to); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(to); string(b) != "new" {
		t.Errorf("%q", b)
	}
}
