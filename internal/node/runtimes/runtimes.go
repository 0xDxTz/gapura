// Package runtimes provides the toolchains templates ask for: Java from
// Eclipse Temurin and SteamCMD. They are downloaded on first use into one
// directory that all servers share read-only; nothing is installed on the OS.
package runtimes

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/0xDxTz/gapura/internal/brand"
	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/version"
)

const (
	adoptiumURL = "https://api.adoptium.net"
	steamCMDURL = "https://steamcdn-a.akamaihd.net/client/installer/steamcmd_linux.tar.gz"

	maxArchiveBytes  = 1 << 30
	maxUnpackedBytes = 3 << 30
	maxFiles         = 100_000
)

type Store struct {
	dir         string
	client      *http.Client
	adoptiumURL string
	steamCMDURL string
	shellURL    string

	mu    sync.Mutex
	locks map[string]chan struct{} // one download at a time per runtime
}

// New opens the store and removes what an interrupted download left behind.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	stale, _ := filepath.Glob(filepath.Join(dir, ".new-*"))
	for _, p := range stale {
		os.RemoveAll(p)
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 30 * time.Second
	t.IdleConnTimeout = 30 * time.Second
	return &Store{
		dir: dir, client: &http.Client{Transport: t, CheckRedirect: keepTLS},
		adoptiumURL: adoptiumURL, steamCMDURL: steamCMDURL, shellURL: shellURL,
		locks: map[string]chan struct{}{},
	}, nil
}

// Dir is where the runtimes are.
func (s *Store) Dir() string { return s.dir }

// keepTLS refuses to be sent from https to http: SteamCMD has no checksum and
// that of Java comes the same way.
func keepTLS(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New("refusing a download without TLS")
	}
	return nil
}

// ensure runs fetch unless the runtime exists. fetch fills an empty directory
// that is moved in place only when everything worked.
func (s *Store) ensure(ctx context.Context, name string, say func(string), fetch func(dir string) error) error {
	final := filepath.Join(s.dir, name)
	if _, err := os.Stat(final); err == nil {
		return nil
	}
	s.mu.Lock()
	lock := s.locks[name]
	if lock == nil {
		lock = make(chan struct{}, 1)
		s.locks[name] = lock
	}
	s.mu.Unlock()
	select {
	case lock <- struct{}{}:
	default:
		say("Waiting for another server's download of " + name + ".")
		select {
		case lock <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	defer func() { <-lock }()
	if _, err := os.Stat(final); err == nil {
		return nil
	}

	tmp, err := os.MkdirTemp(s.dir, ".new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	if err := fetch(tmp); err != nil {
		return err
	}
	return platform.Rename(tmp, final)
}

var majorVersion = regexp.MustCompile(`^[1-9][0-9]?$`)

type javaPackage struct {
	Link     string `json:"link"`
	Checksum string `json:"checksum"`
}

// Java makes a major version available and returns its directory name.
func (s *Store) Java(ctx context.Context, major string, say func(string)) (string, error) {
	major = strings.TrimSpace(major)
	if !majorVersion.MatchString(major) {
		return "", fmt.Errorf("%q is not a Java version; use a major version such as 21", major)
	}
	name := "java-" + major
	err := s.ensure(ctx, name, say, func(dir string) error {
		release, pkg, err := s.findJava(ctx, major)
		if err != nil {
			return err
		}
		return s.fetch(ctx, "Java "+major+" (Temurin "+strings.TrimPrefix(release, "jdk-")+")", pkg.Link, pkg.Checksum, inJava, dir, say)
	})
	if err != nil {
		return "", fmt.Errorf("Java %s could not be installed: %w", major, err)
	}
	return name, nil
}

// javaBuild names a build as Adoptium does.
type javaBuild struct{ os, arch string }

// adoptiumArch is the name of our processor there.
func adoptiumArch() string {
	return map[string]string{"amd64": "x64", "arm64": "aarch64", "arm": "arm", "ppc64le": "ppc64le", "s390x": "s390x", "riscv64": "riscv64"}[runtime.GOARCH]
}

func (s *Store) findJava(ctx context.Context, major string) (string, javaPackage, error) {
	for _, b := range javaBuilds() {
		for _, image := range []string{"jre", "jdk"} { // some versions come only as JDK
			u := fmt.Sprintf("%s/v3/assets/latest/%s/hotspot?architecture=%s&image_type=%s&os=%s&vendor=eclipse",
				s.adoptiumURL, major, b.arch, image, b.os)
			var found []struct {
				Binary struct {
					Package javaPackage `json:"package"`
				} `json:"binary"`
				Release string `json:"release_name"`
			}
			if err := s.getJSON(ctx, u, &found); err != nil {
				return "", javaPackage{}, err
			}
			if len(found) > 0 {
				p := found[0].Binary.Package
				if len(p.Checksum) != 64 {
					return "", p, errors.New("Adoptium sent no checksum")
				}
				return found[0].Release, p, nil
			}
		}
	}
	return "", javaPackage{}, errors.New("Adoptium has no build for " + noJava)
}

func (s *Store) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", brand.Slug+"/"+version.Version)
	return s.client.Do(req)
}

func (s *Store) getJSON(ctx context.Context, url string, v any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := s.get(ctx, url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil // Adoptium's way to say "none"
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", host(res), res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(v)
}

func host(res *http.Response) string { return res.Request.URL.Host }

// SteamCMDPath is the program inside the SteamCMD runtime that $STEAMCMD names.
const SteamCMDPath = "steamcmd/steamcmd"

// SteamCMD updates itself in place and therefore cannot run from a shared
// read-only directory. The wrapper gives each server its own small copy.
const steamWrapper = `#!/bin/sh
set -e
dir="$HOME/.steamcmd"
if [ ! -x "$dir/steamcmd.sh" ]; then
  mkdir -p "$dir"
  cp -R "$(dirname "$0")/dist/." "$dir/"
fi
exec "$dir/steamcmd.sh" "$@"
`

// SteamCMD makes SteamCMD available. Valve publishes no checksum, so its
// integrity rests on TLS.
func (s *Store) SteamCMD(ctx context.Context, say func(string)) error {
	if platform.Name != platform.Linux {
		return errors.New("games from Steam only run on Linux nodes so far, this machine has " + platform.Title(platform.Name))
	}
	if runtime.GOARCH != "amd64" {
		return errors.New("SteamCMD only exists for x86-64 processors, this machine is " + runtime.GOARCH)
	}
	// Without the loader the kernel reports a baffling "not found" for a file
	// that is plainly there.
	if _, err := os.Stat("/lib/ld-linux.so.2"); err != nil {
		return errors.New("SteamCMD is a 32-bit program and this machine has no 32-bit libraries. An administrator can add them with: " + lib32Command())
	}
	err := s.ensure(ctx, "steamcmd", say, func(dir string) error {
		dist := filepath.Join(dir, "dist")
		if err := os.Mkdir(dist, 0o755); err != nil {
			return err
		}
		if err := s.fetch(ctx, "SteamCMD", s.steamCMDURL, "", whole, dist, say); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "steamcmd"), []byte(steamWrapper), 0o755)
	})
	if err != nil {
		return fmt.Errorf("SteamCMD could not be installed: %w", err)
	}
	return nil
}

func lib32Command() string {
	for _, c := range [][2]string{
		{"apt-get", "sudo dpkg --add-architecture i386 && sudo apt-get update && sudo apt-get install lib32gcc-s1 lib32stdc++6"},
		{"dnf", "sudo dnf install glibc.i686 libstdc++.i686"},
		{"pacman", "sudo pacman -S lib32-glibc lib32-gcc-libs (after enabling the multilib repository)"},
		{"zypper", "sudo zypper install glibc-32bit libstdc++6-32bit"},
	} {
		if _, err := exec.LookPath(c[0]); err == nil {
			return c[1]
		}
	}
	return "the 32-bit glibc and libstdc++ packages of your distribution"
}

// Wine is the one runtime that must come from the host.
func Wine() error {
	for _, name := range []string{"wine", "wine64"} {
		if _, err := exec.LookPath(name); err == nil {
			return nil
		}
	}
	return errors.New("this game needs Wine, which is not installed on the node")
}

// place decides where an entry of an archive goes, by its cleaned name. An empty
// answer leaves it out.
type place func(name string) string

// whole keeps every entry where it is.
func whole(name string) string { return name }

// belowFirst drops the directory that contains everything else.
func belowFirst(name string) string {
	_, name, _ = strings.Cut(name, "/")
	return name
}

// fetch downloads an archive, checks it and unpacks it into dir.
func (s *Store) fetch(ctx context.Context, title, url, sha string, to place, dir string, say func(string)) error {
	if !strings.HasPrefix(url, "https://") && s.adoptiumURL == adoptiumURL {
		return errors.New("refusing a download without TLS")
	}
	say("Downloading " + title + ".")
	res, err := s.get(ctx, url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", host(res), res.Status)
	}
	f, err := os.CreateTemp(s.dir, ".new-*.archive")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	sum := sha256.New()
	p := &progress{Reader: res.Body, total: res.ContentLength, title: title, say: say, last: time.Now()}
	n, err := io.Copy(io.MultiWriter(f, sum), io.LimitReader(p, maxArchiveBytes+1))
	if err != nil {
		return err
	}
	if n > maxArchiveBytes {
		return errors.New("the download is larger than expected")
	}
	if got := hex.EncodeToString(sum.Sum(nil)); sha != "" && !strings.EqualFold(got, sha) {
		return errors.New("the download is damaged: its checksum does not match")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return unpack(ctx, f, n, dir, to)
}

// unpack recognises the archive by its first bytes.
func unpack(ctx context.Context, f *os.File, size int64, dir string, to place) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	magic := make([]byte, 4)
	if _, err := f.ReadAt(magic, 0); err != nil {
		return errors.New("the archive is empty")
	}
	switch string(magic) {
	case "PK\x03\x04":
		return unzip(ctx, f, size, root, to)
	case "\x28\xb5\x2f\xfd":
		zr, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1))
		if err != nil {
			return err
		}
		defer zr.Close()
		return untar(ctx, zr, root, to)
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	return untar(ctx, gz, root, to)
}

var errTooLarge = errors.New("the archive is larger than expected")

func unzip(ctx context.Context, f io.ReaderAt, size int64, root *os.Root, to place) error {
	zr, err := zip.NewReader(f, size)
	if err != nil {
		return err
	}
	if len(zr.File) > maxFiles {
		return errTooLarge
	}
	var total uint64
	for _, e := range zr.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if total += e.UncompressedSize64; e.UncompressedSize64 > maxUnpackedBytes || total > maxUnpackedBytes {
			return errTooLarge
		}
		name := to(path.Clean(strings.TrimPrefix(e.Name, "/")))
		if name == "" || name == "." || !e.Mode().IsRegular() {
			continue // directories come with their files
		}
		if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
			return err
		}
		r, err := e.Open()
		if err != nil {
			return err
		}
		err = writeFile(root, name, r, e.Mode().Perm()&0o755|0o644)
		if err = errors.Join(err, r.Close()); err != nil {
			return err
		}
	}
	return nil
}

// progress reports a slow download every few seconds.
type progress struct {
	io.Reader
	title       string
	say         func(string)
	done, total int64
	last        time.Time
}

func (p *progress) Read(b []byte) (int, error) {
	n, err := p.Reader.Read(b)
	p.done += int64(n)
	if time.Since(p.last) > 3*time.Second && p.done < p.total {
		p.last = time.Now()
		p.say(fmt.Sprintf("%s: %d%% of %d MB.", p.title, p.done*100/p.total, p.total>>20))
	}
	return n, err
}

// untar unpacks into root, which keeps entries and links from leaving it.
func untar(ctx context.Context, r io.Reader, root *os.Root, to place) error {
	tr := tar.NewReader(r)
	var total int64
	for files := 0; ; files++ {
		h, err := tr.Next()
		if err == io.EOF {
			if files == 0 {
				return errors.New("the archive is empty")
			}
			return nil
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if total += h.Size; total > maxUnpackedBytes || files > maxFiles {
			return errTooLarge
		}
		name := to(path.Clean(strings.TrimPrefix(h.Name, "/")))
		if name == "" || name == "." {
			continue
		}
		if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = root.MkdirAll(name, 0o755)
		case tar.TypeReg:
			err = writeFile(root, name, tr, h.FileInfo().Mode().Perm()&0o755|0o444)
		case tar.TypeSymlink:
			err = root.Symlink(filepath.FromSlash(h.Linkname), name)
		case tar.TypeLink:
			err = root.Link(to(path.Clean(h.Linkname)), name)
		}
		if err != nil {
			return err
		}
	}
}

func writeFile(root *os.Root, name string, r io.Reader, mode os.FileMode) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return errors.Join(err, f.Close())
}
