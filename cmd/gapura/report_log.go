//go:build !linux

package main

import (
	"io"
	"os"
)

// tailOf returns the end of a log file, "" when there is none.
func tailOf(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil {
		f.Seek(max(0, info.Size()-64<<10), io.SeekStart) //nolint:errcheck // then it is the beginning
	}
	b, _ := io.ReadAll(io.LimitReader(f, 64<<10))
	return string(b)
}
