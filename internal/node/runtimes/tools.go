package runtimes

import (
	"os"
	"path/filepath"

	"github.com/0xDxTz/gapura/internal/platform"
)

// checksums are the programs that install scripts check downloads with. macOS
// got them late and without a way to check anything; it always had shasum,
// which takes the usual options.
var checksums = map[string]string{"sha1sum": "shasum -a 1", "sha256sum": "shasum -a 256", "sha512sum": "shasum -a 512"}

// md5sum has no such twin. This knows what "md5sum -c" is used for.
const md5Script = `#!/bin/sh
check=0
for arg; do
  case $arg in
    -c | --check) check=1; shift ;;
    -*) shift ;;
  esac
done
if [ "$check" = 0 ]; then exec /sbin/md5 -r "$@"; fi
cat "$@" | {
  bad=0
  while read -r want file; do
    file=${file#\*}
    [ "$(/sbin/md5 -q "$file")" = "$want" ] || { echo "$file: FAILED"; bad=1; }
  done
  exit $bad
}
`

// Tools puts what install scripts may rely on and macOS does not have into one
// directory and returns it.
func (s *Store) Tools() (string, error) {
	dir := filepath.Join(s.dir, "tools")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	scripts := map[string]string{"md5sum": md5Script}
	for name, command := range checksums {
		scripts[name] = "#!/bin/sh\nexec /usr/bin/" + command + ` "$@"` + "\n"
	}
	for name, script := range scripts {
		path := filepath.Join(dir, name)
		if old, err := os.ReadFile(path); err == nil && string(old) == script {
			continue
		}
		if err := os.WriteFile(path+".new", []byte(script), 0o755); err != nil {
			return "", err
		}
		if err := platform.Rename(path+".new", path); err != nil {
			return "", err
		}
	}
	return dir, nil
}
