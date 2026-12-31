package runtimes

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Install and start scripts of templates are written for bash and the usual
// small programs around it. Windows has none of them, so they come from MSYS2:
// one archive of a certain day, pinned by its checksum, of which only what the
// scripts may rely on is unpacked. See "Install scripts" in docs/templates.md.
const (
	shellDate = "20261216"
	shellURL  = "https://github.com/msys2/msys2-installer/releases/download/2026-12-16/msys2-base-x86_64-" + shellDate + ".tar.zst"
	shellSHA  = "141780c768fa7eaa8c31a50edd48cbcf3190380248423379694d7c0a445dba43"

	shellName = "shell-" + shellDate
)

const shellPrograms = ` [ awk base64 basename bash bsdtar bunzip2 bzip2 cat chmod cksum comm cp curl cut cygpath cygwin-console-helper date dd
 df dirname du echo env expand expr false file find flock fmt fold gawk getopt grep gunzip gzip head hostname id install join
 kill ldd link ln ls md5sum mkdir mkfifo mktemp mv nice nl nohup nproc od openssl paste pathchk printenv printf ps pwd readlink
 realpath rm rmdir sed seq sh sha1sum sha224sum sha256sum sha384sum sha512sum shuf sleep sort split stat stdbuf stty sum sync
 tac tail tar tee test timeout touch tr true truncate tsort tty uname unexpand uniq unlink unxz unzstd wc wget which whoami
 xargs xz xzcat yes zcat zstd zstdcat egrep fgrep `

// Shell mounts nothing but what is there, leaves access rights to Windows, and
// uses the user's own directory for temporary files.
const shellMounts = "none / cygdrive binary,posix=0,noacl,user 0 0\nnone /tmp usertemp binary,posix=0,noacl 0 0\n"

// unzip is not part of the archive, bsdtar is.
const unzipScript = `#!/bin/sh
# The options of unzip that install scripts use, done by bsdtar.
file='' dir=. print=0 skip=0 only='' without=''
nl='
'
while [ $# -gt 0 ]; do
  case $1 in
    -d) dir=$2 skip=0; shift ;;
    -x) skip=1 ;;
    -*p*) print=1 ;;
    -*) ;; # quiet, and overwriting without questions
    *)
      if [ -z "$file" ]; then file=$1
      elif [ "$skip" = 1 ]; then without="$without$nl--exclude=$1"
      else only="$only$nl$1"
      fi ;;
  esac
  shift
done
[ -n "$file" ] || { echo "usage: unzip [-q] [-o] [-p] FILE [NAME...] [-x NAME...] [-d DIRECTORY]" >&2; exit 2; }
set -f
IFS=$nl
if [ "$print" = 1 ]; then exec bsdtar -xOf "$file" $without $only; fi
mkdir -p "$dir"
exec bsdtar -xf "$file" -C "$dir" $without $only
`

// inShell picks what we want from the archive.
func inShell(name string) string {
	name = strings.TrimPrefix(name, "msys64/")
	switch dir, file := path.Split(name); dir {
	case "usr/bin/":
		if strings.HasPrefix(file, "msys-") || strings.Contains(shellPrograms, " "+strings.TrimSuffix(file, ".exe")+" ") ||
			strings.HasPrefix(file, "gawk-") {
			return name
		}
	case "usr/ssl/certs/":
		if file == "ca-bundle.crt" {
			return name
		}
	case "etc/":
		if file == "nsswitch.conf" {
			return name
		}
	}
	return ""
}

// Shell makes bash and its companions available and returns the directory they are in.
func (s *Store) Shell(ctx context.Context, say func(string)) (string, error) {
	err := s.ensure(ctx, shellName, say, func(dir string) error {
		if err := s.fetch(ctx, "the tools for install scripts (MSYS2)", s.shellURL, shellSHA, inShell, dir, say); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(dir, "tmp"), 0o755); err != nil {
			return err
		}
		for name, content := range map[string]string{"etc/fstab": shellMounts, "usr/bin/unzip": unzipScript} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(content), 0o755); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("the tools for install scripts could not be installed: %w", err)
	}
	return s.ShellDir(), nil
}

// ShellDir is where the programs of Shell are once it was called.
func (s *Store) ShellDir() string { return filepath.Join(s.dir, shellName, "usr", "bin") }
