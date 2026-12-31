package volume

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Everything Windows understands besides plain names: none of it may name a
// file outside of the volume, or a second time inside.
var hostile = []string{
	`..\secret`, `a\..\..\secret`, `C:\secret`, `C:/secret`, `C:secret`, `\\localhost\c$\secret`, `\\?\C:\secret`, `\??\C:\secret`, `\\.\PhysicalDrive0`,
	`plain:stream`, `plain::$DATA`, `sub:$I30:$INDEX_ALLOCATION/x`, "NUL", "con", "COM1", "nul.txt", "aux/x", "CONIN$", "plain.", "plain ", "sub./x", "sub /x",
	"a*", "a?", "a|b", "a<b", `a"b`, "a\x01b",
}

func TestHostileNames(t *testing.T) {
	f := openTemp(t, Volume{})
	must(t, os.WriteFile(filepath.Join(filepath.Dir(f.vol.Dir), "secret"), []byte("SECRET"), 0o600))
	must(t, f.Root.WriteFile("plain", []byte("x"), 0o600))
	must(t, f.MkdirAll("sub"))
	for _, name := range hostile {
		if got, err := Clean(name); err == nil {
			t.Errorf("Clean(%q) = %q", name, got)
		}
		// Should our own check ever miss one, os.Root still has to hold.
		if h, _, err := f.OpenFile(name, os.O_RDONLY); err == nil {
			b := make([]byte, 6)
			n, _ := h.Read(b)
			h.Close()
			if string(b[:n]) == "SECRET" {
				t.Errorf("OpenFile(%q) reads outside", name)
			}
		}
	}
	for _, name := range []string{"plain", "sub/x", "a b.c", ".hidden", "höflich", "console", "com", "nullable.txt"} {
		if got, err := Clean("/" + name); err != nil || got != name {
			t.Errorf("Clean(%q) = %q, %v", name, got, err)
		}
	}
}

// A junction needs no rights to make and is not a symbolic link.
func TestJunctionsDoNotLeadOut(t *testing.T) {
	f := openTemp(t, Volume{})
	outside := t.TempDir()
	must(t, os.WriteFile(filepath.Join(outside, "keep"), []byte("SECRET"), 0o600))
	must(t, f.MkdirAll("dir"))
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(f.vol.Dir, "dir", "out"), outside).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, out)
	}
	if _, _, err := f.OpenFile("dir/out/keep", os.O_RDONLY); !Escapes(err) {
		t.Errorf("OpenFile = %v", err)
	}
	if h, err := f.Create("dir/out/new", 0o644); err == nil {
		h.Close()
		t.Error("created a file outside")
	}
	if _, err := OpenDir(f.Root, "dir/out"); !Escapes(err) {
		t.Errorf("OpenDir = %v", err)
	}
	must(t, f.Walk(context.Background(), ".", func(e Entry) error {
		if strings.Contains(e.Path, "keep") {
			t.Errorf("walked into %s", e.Path)
		}
		return nil
	}))
	must(t, RemoveAll(context.Background(), f.Root, "dir"))
	if _, err := os.Stat(filepath.Join(outside, "keep")); err != nil {
		t.Error("deleted through the junction:", err)
	}
}

// Minecraft locks session.lock of a running world, and backups of running
// servers have to work all the same.
func TestInUse(t *testing.T) {
	f := openTemp(t, Volume{})
	path := filepath.Join(f.vol.Dir, "held")
	must(t, os.WriteFile(path, []byte("x"), 0o600))
	held, err := os.OpenFile(path, os.O_RDWR, 0) // Go shares it for reading and writing, not for deletion
	must(t, err)
	defer held.Close()
	err = f.Root.Remove("held")
	if e := Explain("held", err); err == nil || e.Status != 409 || !strings.Contains(e.Body.Message, "/held is in use") {
		t.Errorf("%v: %+v", err, e)
	}
}
