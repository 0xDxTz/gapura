package archive

import (
	"context"
	"io"

	"github.com/klauspost/compress/gzip"

	"github.com/0xDxTz/game-panel/internal/node/volume"
)

// ExtractStream unpacks a tar.gz while it arrives into the empty directory
// stage and returns the names of the symlinks it made, which may point
// anywhere. An archive that ends too early is an error.
func ExtractStream(ctx context.Context, r io.Reader, stage *volume.FS) ([]string, error) {
	x := newExtractor(ctx, stage, false)
	zr, err := gzip.NewReader(volume.Reader(ctx, r))
	if err != nil {
		if err == gzip.ErrHeader {
			err = errFormat
		}
		return nil, explain(err)
	}
	if err = x.tar(zr); err == nil {
		// The tar may end before the gzip does; its checksum comes last.
		_, err = io.Copy(io.Discard, zr)
	}
	if err == nil {
		err = x.finish()
	}
	if err != nil {
		return nil, explain(err)
	}
	names := make([]string, len(x.links))
	for i, l := range x.links {
		names[i] = l.name
	}
	return names, nil
}
