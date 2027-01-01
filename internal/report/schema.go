package report

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// Schema is the version of the panel's database.
type Schema struct {
	Have, Known int
	Problem     string // missing|empty|not-readable|damaged
}

func (s Schema) String() string {
	switch {
	case s.Problem != "":
		return pick(s.Problem, "missing", "empty", "not-readable", "damaged")
	case s.Have > s.Known:
		return fmt.Sprintf("schema %d, newer than this program (%d)", s.Have, s.Known)
	case s.Have < s.Known:
		return fmt.Sprintf("schema %d, older than this program (%d)", s.Have, s.Known)
	}
	return fmt.Sprintf("schema %d", s.Have)
}

const (
	sqliteMagic   = "SQLite format 3\x00"
	schemaAt      = 60 // of user_version in the first page
	walHeaderSize = 32
	frameHeader   = 24
)

// ReadSchema finds out the version of the database without opening it as one.
// Every way to do that through SQLite may write: it repairs after a crash and
// puts files next to a database that has a write-ahead log. This only reads
// bytes, so it also works on a database that is locked, damaged or from a newer
// version. What other programs have not finished writing may be missed.
func ReadSchema(path string, known int) Schema {
	s := Schema{Known: known}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		s.Problem = "missing"
		return s
	}
	if err != nil {
		s.Problem = "not-readable"
		return s
	}
	defer f.Close()
	head := make([]byte, 100)
	switch n, err := io.ReadFull(f, head); {
	case n == 0 && err == io.EOF:
		s.Problem = "empty"
		return s
	case err != nil && !errors.Is(err, io.ErrUnexpectedEOF):
		s.Problem = "not-readable"
		return s
	case err != nil || string(head[:16]) != sqliteMagic:
		s.Problem = "damaged"
		return s
	}
	if newer := firstPageOfLog(path + "-wal"); newer != nil {
		head = newer
	}
	s.Have = int(binary.BigEndian.Uint32(head[schemaAt:]))
	return s
}

// firstPageOfLog returns the start of the first page as it was last committed to
// the write-ahead log, or nil. https://www.sqlite.org/fileformat2.html#walformat
func firstPageOfLog(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	head := make([]byte, walHeaderSize)
	if _, err := io.ReadFull(f, head); err != nil || binary.BigEndian.Uint32(head)&^1 != 0x377f0682 {
		return nil
	}
	size := int64(binary.BigEndian.Uint32(head[8:]))
	if size < 512 || size > 65536 {
		return nil
	}
	var page, committed []byte
	frame := make([]byte, frameHeader+100)
	for at := int64(walHeaderSize); ; at += frameHeader + size {
		// A log is used again from its start; what an earlier round left behind it has another salt.
		if _, err := f.ReadAt(frame, at); err != nil || string(frame[8:16]) != string(head[16:24]) {
			return committed
		}
		if binary.BigEndian.Uint32(frame) == 1 {
			page = append([]byte(nil), frame[frameHeader:]...)
		}
		if binary.BigEndian.Uint32(frame[4:]) != 0 { // the last frame of a transaction
			committed = page
		}
	}
}
