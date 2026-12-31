//go:build !linux

package sftpd

import (
	"github.com/pkg/sftp"

	"github.com/0xDxTz/gapura/internal/node/volume"
)

func statVFS(dir string) (*sftp.StatVFS, error) {
	st, err := volume.DiskSpace(dir)
	if err != nil {
		return nil, err
	}
	const block = 4096
	return &sftp.StatVFS{
		Bsize: block, Frsize: block, Blocks: uint64(st.Total) / block, Bfree: uint64(st.Free) / block, Bavail: uint64(st.Available) / block,
		Files: uint64(st.Files), Ffree: uint64(st.FreeFiles), Favail: uint64(st.FreeFiles), Namemax: 255,
	}, nil
}
