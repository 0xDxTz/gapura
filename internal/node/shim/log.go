package shim

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/platform"
)

// LogFile is the console history in a server's run directory: one JSON
// api.ConsoleLine per row. The shim writes it while it lives, the node
// otherwise, so there is one ordered history whatever restarts.
const LogFile = "console.log"

const (
	maxLogBytes  = 4 << 20 // then rotated once, so at most twice this on disk
	maxTailBytes = 1 << 20
)

// Cursor is a position in the console history.
type Cursor struct {
	Run int64 `json:"run"`
	Seq int64 `json:"seq"`
}

func CursorOf(l api.ConsoleLine) Cursor { return Cursor{l.Run, l.Seq} }

func (c Cursor) Less(o Cursor) bool {
	return c.Run < o.Run || (c.Run == o.Run && c.Seq < o.Seq)
}

// Log appends to the console history and numbers the lines.
type Log struct {
	path string
	f    *os.File
	size int64
	last Cursor
}

// OpenLog continues the history: numbering goes on where it stopped when run
// is the run of the last line, and restarts at 1 when it is newer.
func OpenLog(path string, run int64) (*Log, error) {
	l := &Log{path: path, last: Cursor{Run: run}}
	if tail := Tail(path, Cursor{}, 1); len(tail) == 1 && tail[0].Run == run {
		l.last = CursorOf(tail[0])
	}
	return l, l.open()
}

func (l *Log) open() error {
	f, err := os.OpenFile(l.path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.f, l.size = f, info.Size()
	if l.size > 0 { // finish a row cut short by a power loss
		var end [1]byte
		if _, err := f.ReadAt(end[:], l.size-1); err == nil && end[0] != '\n' {
			n, _ := f.Write([]byte("\n"))
			l.size += int64(n)
		}
	}
	return nil
}

// Append numbers the lines in place and writes them. A full disk loses
// history, never the server, so callers may ignore the error.
func (l *Log) Append(lines []api.ConsoleLine) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for i := range lines {
		l.last.Seq++
		lines[i].Run, lines[i].Seq = l.last.Run, l.last.Seq
		if err := enc.Encode(lines[i]); err != nil {
			return err
		}
	}
	if l.f == nil {
		return os.ErrClosed
	}
	n, err := l.f.Write(buf.Bytes())
	if l.size += int64(n); l.size > maxLogBytes {
		l.f.Close()
		l.f = nil
		// When it cannot be moved, it goes on growing until the next try.
		return errors.Join(platform.Rename(l.path, l.path+".1"), l.open())
	}
	return err
}

func (l *Log) Close() error {
	if l.f == nil {
		return nil
	}
	return l.f.Close()
}

// Tail returns at most limit lines that come after the cursor, oldest first.
func Tail(path string, after Cursor, limit int) []api.ConsoleLine {
	var out []api.ConsoleLine // newest first
	var seen os.FileInfo
	for _, p := range []string{path, path + ".1"} {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		info, err := f.Stat()
		if err != nil || (seen != nil && os.SameFile(seen, info)) { // rotated under us
			f.Close()
			continue
		}
		seen = info
		skip := max(0, info.Size()-maxTailBytes)
		data, _ := io.ReadAll(io.NewSectionReader(f, skip, info.Size()-skip))
		f.Close()
		rows := bytes.Split(data, []byte("\n"))
		for _, row := range slices.Backward(rows) {
			var l api.ConsoleLine
			if len(row) == 0 || json.Unmarshal(row, &l) != nil {
				continue
			}
			if len(out) == limit || !after.Less(CursorOf(l)) {
				slices.Reverse(out)
				return out
			}
			out = append(out, l)
		}
		if skip > 0 {
			break // older rows exist but are out of reach
		}
	}
	slices.Reverse(out)
	return out
}
