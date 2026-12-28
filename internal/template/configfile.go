package template

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"
)

const maxConfigBytes = 8 << 20

// edit is one key to change. forceString is set when the template wrote the
// value in double quotes, so that a password of digits stays text in JSON/YAML.
type edit struct {
	key, value  string
	forceString bool
}

// ApplyFile changes the keys of one config file and leaves everything else in
// it (comments, order, unknown keys) as it was. The file is replaced
// atomically and only when something changed. A missing file is skipped unless
// f.Create is set. Because the game controls the directory, all access goes
// through root and only regular files are opened.
func ApplyFile(root *os.Root, f ConfigFile, vars map[string]string) error {
	if err := applyFile(root, f, vars); err != nil {
		return fmt.Errorf("%s: %w", f.Path, err)
	}
	return nil
}

func applyFile(root *os.Root, f ConfigFile, vars map[string]string) error {
	old, info, err := readConfig(root, f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		if !f.Create {
			return nil
		}
		err = nil
	} else if err != nil {
		return err
	}

	edits := make([]edit, 0, len(f.Set))
	for _, key := range slices.Sorted(maps.Keys(f.Set)) {
		e := edit{key: key, value: f.Set[key]}
		if n := len(e.value); (f.Format == "json" || f.Format == "yaml") && n >= 2 && e.value[0] == '"' && e.value[n-1] == '"' {
			e.value, e.forceString = e.value[1:n-1], true
		}
		e.value = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\x00", "").Replace(Expand(e.value, vars))
		edits = append(edits, e)
	}

	var patched []byte
	switch f.Format {
	case "properties":
		patched = patchProperties(old, edits)
	case "ini":
		patched = patchINI(old, edits)
	case "text":
		patched = patchText(old, edits)
	case "json":
		patched, err = patchJSON(old, edits)
	case "yaml":
		patched, err = patchYAML(old, edits)
	default:
		err = fmt.Errorf("unknown format %q", f.Format)
	}
	if err != nil {
		return err
	}
	if info != nil && bytes.Equal(old, patched) {
		return nil
	}
	return replaceFile(root, f.Path, patched, info)
}

func readConfig(root *os.Root, name string) ([]byte, os.FileInfo, error) {
	// O_NONBLOCK: a game could leave a FIFO here and hang us forever.
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errors.New("is not a regular file")
	}
	b, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(b) > maxConfigBytes {
		return nil, nil, errors.New("is too large to edit")
	}
	return b, info, nil
}

// replaceFile writes next to the target and renames over it. old is nil for a
// new file, which then belongs to whoever owns its directory: a root node runs
// every game as its own user.
func replaceFile(root *os.Root, name string, content []byte, old os.FileInfo) error {
	dir := path.Dir(name)
	if err := makeDirs(root, dir); err != nil {
		return err
	}
	owner, mode := old, fs.FileMode(0o644)
	if old == nil {
		var err error
		if owner, err = root.Stat(dir); err != nil {
			return err
		}
	} else {
		mode = old.Mode().Perm()
	}
	tmp := path.Join(dir, ".gapura-"+rand.Text())
	file, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	if err == nil {
		err = file.Chmod(mode)
	}
	if err == nil {
		err = chownLike(file.Chown, owner)
	}
	if err == nil {
		err = file.Sync()
	}
	if cerr := file.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = root.Rename(tmp, name)
	}
	if err != nil {
		_ = root.Remove(tmp)
	}
	return err
}

func makeDirs(root *os.Root, dir string) error {
	if dir == "." {
		return nil
	}
	if info, err := root.Stat(dir); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", dir)
		}
		return nil
	}
	parent := path.Dir(dir)
	if err := makeDirs(root, parent); err != nil {
		return err
	}
	if err := root.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	info, err := root.Stat(parent)
	if err != nil {
		return err
	}
	return chownLike(func(uid, gid int) error { return root.Lchown(dir, uid, gid) }, info)
}

func chownLike(chown func(uid, gid int) error, like os.FileInfo) error {
	st, ok := like.Sys().(*syscall.Stat_t)
	if !ok || os.Geteuid() != 0 {
		return nil // only root can give files away, and only root needs to
	}
	return chown(int(st.Uid), int(st.Gid))
}

// textFile is a line-based config that remembers its byte order mark and line endings.
type textFile struct {
	bom   bool
	eol   string
	lines []string
}

var utf8BOM = []byte("\xef\xbb\xbf")

func splitText(b []byte) textFile {
	rest, bom := bytes.CutPrefix(b, utf8BOM)
	t := textFile{bom: bom, eol: "\n"}
	if bytes.Contains(rest, []byte("\r\n")) {
		t.eol = "\r\n"
	}
	if text := strings.TrimSuffix(string(rest), "\n"); len(rest) > 0 {
		t.lines = strings.Split(text, "\n")
		for i := range t.lines {
			t.lines[i] = strings.TrimSuffix(t.lines[i], "\r")
		}
	}
	return t
}

func (t textFile) bytes() []byte {
	var b bytes.Buffer
	if t.bom {
		b.Write(utf8BOM)
	}
	for _, l := range t.lines {
		b.WriteString(l)
		b.WriteString(t.eol)
	}
	return b.Bytes()
}

// patchText replaces whole lines but keeps their indentation. A line that is not there is only added to an
// empty file: we do not know the format, so anywhere else could be wrong.
func patchText(old []byte, edits []edit) []byte {
	t := splitText(old)
	empty := len(t.lines) == 0
	for _, e := range edits {
		if empty {
			t.lines = append(t.lines, e.value)
			continue
		}
		for i, l := range t.lines {
			if text := strings.TrimLeft(l, " \t"); strings.HasPrefix(text, e.key) {
				t.lines[i] = l[:len(l)-len(text)] + e.value
			}
		}
	}
	return t.bytes()
}

// patchINI edits "section.key" entries. The key is what follows the last dot,
// because sections may contain dots ("/Script/Engine.GameSession").
func patchINI(old []byte, edits []edit) []byte {
	t := splitText(old)
	for _, e := range edits {
		section, key := "", e.key
		if i := strings.LastIndexByte(e.key, '.'); i >= 0 {
			section, key = e.key[:i], e.key[i+1:]
		}
		t.setINI(section, key, strings.TrimSpace(e.value))
	}
	return t.bytes()
}

func (t *textFile) setINI(section, key, value string) {
	in := section == "" // lines before the first header belong to no section
	found := false
	insert := -1 // where a new key goes: after the last non-blank line of the section
	if in {
		insert = 0
	}
	for i, l := range t.lines {
		s := strings.TrimSpace(l)
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			in = section != "" && strings.EqualFold(strings.TrimSpace(s[1:len(s)-1]), section)
			if in {
				insert = i + 1
			}
			continue
		}
		if !in || s == "" {
			continue
		}
		insert = i + 1
		if s[0] == ';' || s[0] == '#' {
			continue
		}
		name, rest, ok := strings.Cut(l, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(name), key) {
			continue
		}
		space := rest[:len(rest)-len(strings.TrimLeft(rest, " \t"))]
		t.lines[i] = name + "=" + space + value
		found = true
	}
	if found {
		return
	}
	line := key + "=" + value
	if insert < 0 {
		if len(t.lines) > 0 {
			t.lines = append(t.lines, "")
		}
		t.lines = append(t.lines, "["+section+"]", line)
		return
	}
	t.lines = slices.Insert(t.lines, insert, line)
}

// patchProperties edits Java .properties files.
func patchProperties(old []byte, edits []edit) []byte {
	t := splitText(old)
	for _, e := range edits {
		line := escapeProperty(e.key, true) + "=" + escapeProperty(e.value, false)
		found := false
		var out []string
		for i := 0; i < len(t.lines); i++ {
			start := i
			first := strings.TrimLeft(t.lines[i], " \t\f")
			if first == "" || first[0] == '#' || first[0] == '!' {
				out = append(out, t.lines[i])
				continue
			}
			for continues(t.lines[i]) && i+1 < len(t.lines) {
				i++
			}
			if propertyKey(first) != e.key {
				out = append(out, t.lines[start:i+1]...)
			} else if !found { // later duplicates would win over ours, so they go
				out, found = append(out, line), true
			}
		}
		if !found {
			if n := len(out); n > 0 && continues(out[n-1]) {
				out = append(out, "") // or our line would become part of that one
			}
			out = append(out, line)
		}
		t.lines = out
	}
	return t.bytes()
}

// continues reports whether a line ends in an odd number of backslashes.
func continues(line string) bool {
	return (len(line)-len(strings.TrimRight(line, `\`)))%2 == 1
}

func propertyKey(line string) string {
	var key strings.Builder
	for i := 0; i < len(line); i++ {
		switch c := line[i]; c {
		case '=', ':', ' ', '\t', '\f':
			return key.String()
		case '\\':
			if i++; i < len(line) {
				key.WriteByte(line[i])
			}
		default:
			key.WriteByte(c)
		}
	}
	return key.String()
}

// escapeProperty writes non-ASCII as \uXXXX, which every Java version reads
// correctly; older ones assume Latin-1 rather than UTF-8.
func escapeProperty(s string, key bool) string {
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == ' ' && (key || i == 0):
			b.WriteString(`\ `)
		case (key || i == 0) && strings.ContainsRune("=:#!", r):
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r > 0x7e:
			if r > 0xffff {
				r -= 0x10000
				fmt.Fprintf(&b, `\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))
			} else {
				fmt.Fprintf(&b, `\u%04x`, r)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
