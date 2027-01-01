package volume

import "golang.org/x/sys/unix"

// FlushesAll says that Flush does its work for everything at once. Elsewhere
// each file has to be flushed when it is written.
const FlushesAll = true

// Flush returns when everything written to the volume is on the disk.
func (f *FS) Flush() error {
	d, err := f.Root.Open(".")
	if err != nil {
		return err
	}
	defer d.Close()
	return unix.Syncfs(int(d.Fd()))
}
