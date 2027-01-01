//go:build !linux

package volume

// FlushesAll and Flush: see flush_linux.go.
const FlushesAll = false

func (f *FS) Flush() error { return nil }
