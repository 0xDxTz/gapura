package imports

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
)

// The servers of Paper, Purpur and Mojang say which Minecraft they are:
//
//	version.json      Vanilla since 1.14, Paper and its forks since 1.18
//	patch.properties  Paper and its forks before
//
// Only their list of files and one small entry are read, and nothing of it is
// run: the jar is somebody else's.
const (
	maxJarRead    = 6 << 20 // of the jar; the lists of real ones are up to 2 MB
	maxJarVersion = 64 << 10
	jarBlock      = 256 << 10
)

var (
	errJarTooMuch = errors.New("the list of files in the jar is too long")
	plainVersion  = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,3}){1,3}$`)
)

// gameVersion returns the release of Minecraft that a server jar holds, or "".
func gameVersion(jar io.ReaderAt, size int64) string {
	zr, err := zip.NewReader(&frugal{r: jar, size: size}, size)
	if err != nil {
		return ""
	}
	var found *zip.File
	for _, f := range zr.File {
		switch {
		case f.Name != "version.json" && f.Name != "patch.properties":
		case f.UncompressedSize64 > maxJarVersion:
			return ""
		case found == nil || found.Name == "patch.properties" && f.Name == "version.json":
			found = f
		case f.Name == found.Name:
			return "" // who knows which one counts
		}
	}
	if found == nil {
		return ""
	}
	rc, err := found.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()
	in := io.LimitReader(rc, maxJarVersion)
	version := ""
	if found.Name == "version.json" {
		var v struct {
			ID string `json:"id"`
		}
		b, err := io.ReadAll(in)
		if err != nil || json.Unmarshal(b, &v) != nil {
			return ""
		}
		version = v.ID
	} else {
		lines := bufio.NewScanner(in)
		for lines.Scan() {
			if v, ok := strings.CutPrefix(lines.Text(), "version="); ok {
				version = strings.TrimSpace(v)
			}
		}
		if lines.Err() != nil {
			return ""
		}
	}
	if !plainVersion.MatchString(version) { // a snapshot, which no setting takes
		return ""
	}
	return version
}

// frugal reads in blocks, because every read is a request to a node, and gives
// up after maxJarRead bytes. archive/zip reads from one goroutine.
type frugal struct {
	r     io.ReaderAt
	size  int64
	taken int64
	at    int64
	block []byte
}

func (f *frugal) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	for n < len(p) {
		if off >= f.size {
			return n, io.EOF
		}
		if f.block == nil || off < f.at || off >= f.at+int64(len(f.block)) {
			at := off / jarBlock * jarBlock
			block := make([]byte, min(jarBlock, f.size-at))
			if f.taken += int64(len(block)); f.taken > maxJarRead {
				return n, errJarTooMuch
			}
			if got, err := f.r.ReadAt(block, at); got < len(block) {
				f.block = nil
				return n, errors.Join(io.ErrUnexpectedEOF, err)
			}
			f.at, f.block = at, block
		}
		c := copy(p[n:], f.block[off-f.at:])
		n, off = n+c, off+int64(c)
	}
	return n, nil
}
