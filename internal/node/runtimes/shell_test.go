package runtimes

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWhatIsTakenForTheShell(t *testing.T) {
	for name, want := range map[string]string{
		"msys64/usr/bin/bash.exe": "usr/bin/bash.exe", "msys64/usr/bin/[.exe": "usr/bin/[.exe", "msys64/usr/bin/msys-2.0.dll": "usr/bin/msys-2.0.dll",
		"msys64/usr/bin/pacman.exe": "", "msys64/usr/bin/ssh.exe": "", "msys64/usr/share/doc/bash": "", "msys64/etc/profile": "",
		"msys64/usr/ssl/certs/ca-bundle.crt": "usr/ssl/certs/ca-bundle.crt",
	} {
		if got := inShell(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// Our stand-in for unzip, with the calls that templates make.
func TestUnzip(t *testing.T) {
	for _, program := range []string{"bsdtar", "zip"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Skip("needs ", program)
		}
	}
	dir := t.TempDir()
	sh := func(script string) string {
		t.Helper()
		cmd := exec.Command("sh", "-ec", script)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v %s", script, err, out)
		}
		return string(out)
	}
	if err := os.WriteFile(filepath.Join(dir, "unzip"), []byte(unzipScript), 0o755); err != nil {
		t.Fatal(err)
	}
	sh(`mkdir -p in/a && echo 1 >"in/a/one 1" && echo 2 >in/two && echo 3 >in/three && cd in && zip -qr ../x.zip .`)
	if got := sh(`./unzip -p x.zip two`); got != "2\n" {
		t.Errorf("-p: %q", got)
	}
	sh(`echo mine >two; ./unzip -qo x.zip -x two "three"`)
	if got := sh(`cat two "a/one 1"; ls`); got != "mine\n1\na\nin\ntwo\nunzip\nx.zip\n" {
		t.Errorf("-x: %q", got)
	}
	sh(`./unzip -q x.zip "a/*" -d "to here"`)
	if got := sh(`cd "to here"; find . -type f`); got != "./a/one 1\n" {
		t.Errorf("-d: %q", got)
	}
}
