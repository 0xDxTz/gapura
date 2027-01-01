//go:build unix

package platform

import "golang.org/x/sys/unix"

// FreeDisk is how many bytes a normal user can still write under dir.
func FreeDisk(dir string) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}
