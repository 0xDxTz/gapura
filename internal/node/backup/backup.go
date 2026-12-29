// Package backup makes and restores server backups.
//
// A backup is dir/<server id>/<backup id>.tar.zst with its SHA-256 beside it in
// the format of sha256sum. It appears under that name only when complete.
package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"github.com/klauspost/compress/zstd"
	"golang.org/x/sys/unix"

	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/node/volume/archive"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

const (
	suffix = ".tar.zst"
	sumExt = ".sha256"
	// uploadedExt marks what went to the backup storage until the panel, which
	// has to complete it there, confirms by deleting the backup here.
	uploadedExt = ".uploaded"
	partial     = ".partial"

	// maxRunning is how many servers are backed up at the same time. A nightly
	// schedule often starts them all at once.
	maxRunning = 2
)

type Service struct {
	dir   string
	v     volume.Volumes
	emit  func(nodeapi.Event)
	slots chan struct{}

	mu   sync.Mutex
	jobs map[string]*job // by server id
}

type job struct {
	kind     string // backup|restore|move
	backupID string
	cancel   context.CancelFunc
	done     chan struct{}
}

// New keeps backups in dir/<server id>/<backup id>.tar.zst. emit receives the
// result of every backup and restore.
func New(dir string, v volume.Volumes, emit func(nodeapi.Event)) *Service {
	// What an earlier process did not finish is worthless.
	leftovers, _ := filepath.Glob(filepath.Join(dir, "*", "*"+partial))
	for _, p := range leftovers {
		if err := os.Remove(p); err != nil {
			slog.Warn("could not remove unfinished backup", "path", p, "err", err)
		}
	}
	s := &Service{dir: dir, v: v, emit: emit, slots: make(chan struct{}, maxRunning), jobs: map[string]*job{}}
	s.settleRestores()
	return s
}

// Register adds the /v1/servers/{id}/backups routes to mux.
func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/servers/{id}/backups", volume.Handle(s.create))
	mux.HandleFunc("GET /v1/servers/{id}/backups/{bid}", volume.Handle(s.download))
	mux.HandleFunc("DELETE /v1/servers/{id}/backups/{bid}", volume.Handle(s.delete))
	mux.HandleFunc("POST /v1/servers/{id}/backups/{bid}/restore", volume.Handle(s.restore))
	mux.HandleFunc("PUT /v1/servers/{id}/backups/{bid}", volume.Handle(s.receive))
	mux.HandleFunc("POST /v1/servers/{id}/restore", volume.Handle(s.restoreFrom))
}

// DeleteServer stops running work for the server and removes all its backups.
func (s *Service) DeleteServer(id string) error {
	if !validID(id) {
		return volume.Invalid("Invalid server id.")
	}
	s.stop(id, "")
	return os.RemoveAll(filepath.Join(s.dir, id))
}

// stop cancels what runs for a server, or only the given backup, and waits.
func (s *Service) stop(id, backupID string) {
	s.mu.Lock()
	j := s.jobs[id]
	s.mu.Unlock()
	if j != nil && (backupID == "" || j.backupID == backupID) {
		j.cancel()
		<-j.done
	}
}

// ids become file names, so they are checked rather than trusted.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func validID(id string) bool { return idPattern.MatchString(id) }

func (s *Service) path(serverID, backupID string) (string, error) {
	if !validID(serverID) || !validID(backupID) {
		return "", volume.Invalid("Invalid server or backup id.")
	}
	return filepath.Join(s.dir, serverID, backupID+suffix), nil
}

// start runs work in the background unless the server is already busy. When
// before fails, nothing is started. The result is only reported once the server
// is free again, because the panel may react with the next request at once.
func (s *Service) start(kind, serverID, backupID string, before func() error, work func(context.Context) (nodeapi.BackupResult, error)) error {
	ctx, finish, err := s.begin(kind, serverID, backupID)
	if err != nil {
		return err
	}
	if err := before(); err != nil {
		finish()
		return err
	}
	go func() {
		res, err := work(ctx)
		finish()
		res.BackupID = backupID
		s.report(kind, serverID, res, err)
	}()
	return nil
}

// begin reserves the server until finish is called.
func (s *Service) begin(kind, serverID, backupID string) (_ context.Context, finish func(), _ error) {
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{kind, backupID, cancel, make(chan struct{})}
	s.mu.Lock()
	if s.jobs[serverID] != nil {
		s.mu.Unlock()
		cancel()
		return nil, nil, volume.Conflict("Another backup or restore of this server is still running.")
	}
	s.jobs[serverID] = j
	s.mu.Unlock()
	return ctx, func() {
		cancel()
		s.mu.Lock()
		delete(s.jobs, serverID)
		s.mu.Unlock()
		close(j.done)
	}, nil
}

func (s *Service) busy(serverID, backupID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[serverID]
	return j != nil && j.backupID == backupID
}

// making tells whether this backup is being written right now.
func (s *Service) making(serverID, backupID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[serverID]
	return j != nil && j.backupID == backupID && j.kind == "backup"
}

func (s *Service) create(w http.ResponseWriter, r *http.Request) error {
	var req nodeapi.BackupRequest
	if err := volume.Decode(w, r, &req); err != nil {
		return err
	}
	id := r.PathValue("id")
	dst, err := s.path(id, req.BackupID)
	if err != nil {
		return err
	}
	if t := req.Upload; t != nil && (len(t.URLs) == 0 || t.PartSize < 5<<20 || t.PartSize > 1<<30) {
		return volume.Invalid("The upload has no usable parts.")
	}
	find := s.v.Volume
	if req.BackupID == nodeapi.MoveID {
		find = s.movingVolume
	}
	vol, err := find(id)
	if err != nil {
		return err
	}
	exists := func() error {
		if _, err := os.Lstat(dst); err == nil {
			return volume.Conflict("This backup already exists.")
		}
		return nil
	}
	err = s.start("backup", id, req.BackupID, exists, func(ctx context.Context) (res nodeapi.BackupResult, err error) {
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		case <-ctx.Done():
			return res, ctx.Err()
		}
		lowerPriority()
		if req.Upload == nil {
			res.SizeBytes, res.SHA256, err = write(ctx, vol, dst)
			return res, err
		}
		if res, err = upload(ctx, vol, *req.Upload); err == nil {
			res.BackupID, res.OK = req.BackupID, true
			err = remember(dst, res)
		}
		return res, err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

func (s *Service) report(kind, serverID string, res nodeapi.BackupResult, err error) {
	res.OK = err == nil
	if err != nil {
		slog.Warn(kind+" failed", "server", serverID, "backup", res.BackupID, "err", err)
		res.Error = "The " + kind + " was cancelled."
		if !errors.Is(err, context.Canceled) {
			res.Error = volume.Explain("", err).Body.Message
		}
	}
	s.emit(nodeapi.Event{Type: kind, ServerID: serverID, Backup: &res})
}

// lowerPriority makes the calling goroutine yield CPU and disk to the games.
// The goroutine keeps its thread to itself, which ends with it, so nothing
// else inherits the priority.
func lowerPriority() {
	runtime.LockOSThread()
	const (
		ioprioWhoProcess = 1
		bestEffortLowest = 2<<13 | 7
	)
	// Failing to be nice is no reason to fail.
	unix.Setpriority(unix.PRIO_PROCESS, unix.Gettid(), 10)
	unix.Syscall(unix.SYS_IOPRIO_SET, ioprioWhoProcess, uintptr(unix.Gettid()), bestEffortLowest)
}

// pack writes the archive of a volume and returns its size and checksum.
func pack(ctx context.Context, vol volume.Volume, w io.Writer) (size int64, sum string, err error) {
	f, err := volume.Open(vol)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	hash := sha256.New()
	out := &output{ctx: ctx, w: io.MultiWriter(w, hash)}
	// One thread and the fastest level: worlds are mostly compressed already,
	// and games need the processor more than the backup does.
	zw, err := zstd.NewWriter(out, zstd.WithEncoderConcurrency(1), zstd.WithEncoderLevel(zstd.SpeedFastest))
	if err != nil {
		return 0, "", err
	}
	err = archive.Tar(ctx, f, ".", []string{"."}, zw)
	if err = errors.Join(err, zw.Close()); err != nil {
		return 0, "", err
	}
	return out.n, hex.EncodeToString(hash.Sum(nil)), nil
}

// write makes the backup file dst.
func write(ctx context.Context, vol volume.Volume, dst string) (size int64, sum string, err error) {
	err = create(dst, func(w io.Writer) (string, error) {
		size, sum, err = pack(ctx, vol, w)
		return sum, err
	})
	return size, sum, err
}

// create lets fill write a backup file and return its checksum. The file gets
// its name only when both are complete.
func create(dst string, fill func(io.Writer) (sum string, err error)) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := dst + partial
	file, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp) // gone after the rename
	defer file.Close()
	sum, err := fill(&guarded{w: file, disk: volume.DiskGuard{Dir: dir}})
	if err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	line := fmt.Sprintf("%s  %s\n", sum, filepath.Base(dst))
	if err := os.WriteFile(dst+sumExt, []byte(line), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(dst + sumExt)
		return err
	}
	return nil
}

// guarded keeps the disk with the backups from filling up.
type guarded struct {
	w    io.Writer
	disk volume.DiskGuard
}

func (g *guarded) Write(p []byte) (int, error) {
	if err := g.disk.Take(int64(len(p))); err != nil {
		return 0, err
	}
	return g.w.Write(p)
}

type output struct {
	ctx context.Context
	w   io.Writer
	n   int64
}

func (o *output) Write(p []byte) (int, error) {
	if err := o.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := o.w.Write(p)
	o.n += int64(n)
	return n, err
}

// open returns a finished backup and its checksum.
func (s *Service) open(serverID, backupID string) (*os.File, string, error) {
	p, err := s.path(serverID, backupID)
	if err != nil {
		return nil, "", err
	}
	file, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		if s.busy(serverID, backupID) {
			return nil, "", volume.Conflict("This backup is still being made.")
		}
		if s.repeat(serverID, p) {
			return nil, "", volume.Conflict("This backup went to the backup storage.")
		}
		return nil, "", volume.NotFound("This backup does not exist on the node.")
	}
	if err != nil {
		return nil, "", err
	}
	line, err := os.ReadFile(p + sumExt)
	sum, _, _ := strings.Cut(string(line), " ")
	if err != nil || len(sum) != 2*sha256.Size {
		file.Close()
		return nil, "", volume.Conflict("The checksum of this backup is missing, so it cannot be verified.")
	}
	return file, sum, nil
}

func (s *Service) download(w http.ResponseWriter, r *http.Request) error {
	file, sum, err := s.open(r.PathValue("id"), r.PathValue("bid"))
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zstd")
	w.Header().Set("Content-Disposition", `attachment; filename="`+r.PathValue("bid")+suffix+`"`)
	w.Header().Set("ETag", `"`+sum+`"`)
	http.ServeContent(w, r, "", info.ModTime(), file)
	return nil
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request) error {
	p, err := s.path(r.PathValue("id"), r.PathValue("bid"))
	if err != nil {
		return err
	}
	making := s.making(r.PathValue("id"), r.PathValue("bid"))
	if making {
		s.stop(r.PathValue("id"), r.PathValue("bid"))
	} else if s.busy(r.PathValue("id"), r.PathValue("bid")) {
		return volume.Conflict("This backup is in use. Wait until it is finished.")
	}
	if err := os.Remove(p + uploadedExt); err == nil {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	if err := os.Remove(p); errors.Is(err, fs.ErrNotExist) && making {
		w.WriteHeader(http.StatusNoContent)
		return nil
	} else if errors.Is(err, fs.ErrNotExist) {
		return volume.NotFound("This backup does not exist on the node.")
	} else if err != nil {
		return err
	}
	if err := os.Remove(p + sumExt); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) restore(w http.ResponseWriter, r *http.Request) error {
	var req nodeapi.RestoreRequest
	if err := volume.Decode(w, r, &req); err != nil {
		return err
	}
	id, bid := r.PathValue("id"), r.PathValue("bid")
	vol, err := s.v.Volume(id)
	if err != nil {
		return err
	}
	file, sum, err := s.open(id, bid)
	if err != nil {
		return err
	}
	var release func()
	lock := func() error {
		var err error
		release, err = s.v.Lock(id, "restore")
		if err == nil || errors.Is(err, volume.ErrNotFound) || errors.As(err, new(*volume.Error)) {
			return err
		}
		return volume.Conflict("%v", err)
	}
	err = s.start("restore", id, bid, lock, func(ctx context.Context) (nodeapi.BackupResult, error) {
		defer file.Close()
		defer release()
		return nodeapi.BackupResult{}, s.marked(id, bid, func() error { return restore(ctx, vol, file, sum, req.Wipe) })
	})
	if err != nil {
		file.Close()
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

var errDamaged = volume.Conflict("The backup is damaged: its checksum does not match. Nothing was changed.")

// unpack writes the backup into the empty directory stage and compares the
// checksum of every byte read. Until it returns nil the server's files must
// not be touched.
func unpack(ctx context.Context, file io.Reader, sum string, stage *volume.FS) error {
	hash := sha256.New()
	r := io.TeeReader(volume.Reader(ctx, file), hash)
	err := archive.Restore(ctx, r, stage)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// The checksum also explains why a damaged archive could not be read,
	// unless the disk was the reason.
	var known *volume.Error
	if errors.As(err, &known) {
		return err
	}
	if _, cerr := io.Copy(io.Discard, r); cerr != nil {
		return errors.Join(err, cerr)
	}
	if hex.EncodeToString(hash.Sum(nil)) != sum {
		return errDamaged
	}
	return err
}

// restore brings a backup back. Everything is unpacked and verified beside the
// current files first; then
//   - with wipe, both directories are exchanged in one atomic step, so even a
//     crash leaves either the old or the new state;
//   - without, files are moved over the current ones one by one, and moved back
//     when that fails. After a crash in between, restoring again completes it.
func restore(ctx context.Context, vol volume.Volume, file io.Reader, sum string, wipe bool) error {
	if wipe {
		return replace(ctx, vol, file, sum)
	}
	if vol.LimitBytes > 0 { // for a moment both states need room
		used, err := volume.Usage(ctx, vol.Dir)
		if err != nil {
			return err
		}
		vol.UsedBytes = used
		vol.LimitBytes += used
	}
	f, err := volume.Open(vol)
	if err != nil {
		return err
	}
	defer f.Close()
	tmp := volume.TempName(".")
	keep := false
	defer func() {
		if !keep {
			cleanUp(f.Root, tmp)
		}
	}()
	stage, old := tmp+"/new", tmp+"/old"
	for _, d := range []string{tmp, stage, old} {
		if err := f.Mkdir(d, 0o700); err != nil {
			return err
		}
	}
	sub, err := f.Sub(stage)
	if err != nil {
		return err
	}
	err = unpack(ctx, file, sum, sub)
	sub.Close()
	if err != nil {
		return err
	}
	_, err = archive.Merge(f, stage, ".", old, true)
	if keep = errors.Is(err, archive.ErrUndo); keep {
		slog.Error("previous files are kept in a temporary folder", "dir", vol.Dir, "folder", old, "err", err)
	}
	return err
}

func replace(ctx context.Context, vol volume.Volume, file io.Reader, sum string) error {
	info, err := os.Stat(vol.Dir)
	if err != nil {
		return err
	}
	// The parent directory belongs to the node; games cannot see it.
	parent, err := os.OpenRoot(filepath.Dir(vol.Dir))
	if err != nil {
		return err
	}
	defer parent.Close()
	name := ".restore-" + filepath.Base(vol.Dir)
	if err := volume.RemoveAll(ctx, parent, name); err != nil { // from a crash
		return err
	}
	if err := parent.Mkdir(name, 0o700); err != nil {
		return err
	}
	// After the exchange these are the previous files.
	defer cleanUp(parent, name)

	stageVol := vol
	stageVol.Dir = filepath.Join(filepath.Dir(vol.Dir), name)
	stageVol.UsedBytes = 0
	stage, err := volume.Open(stageVol)
	if err != nil {
		return err
	}
	defer stage.Close()
	if err := unpack(ctx, file, sum, stage); err != nil {
		return err
	}
	if vol.Chown {
		if err := stage.Root.Chown(".", vol.UID, vol.GID); err != nil {
			return err
		}
	}
	if err := stage.Root.Chmod(".", info.Mode().Perm()); err != nil {
		return err
	}
	err = unix.Renameat2(unix.AT_FDCWD, stageVol.Dir, unix.AT_FDCWD, vol.Dir, unix.RENAME_EXCHANGE)
	if errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) { // not supported by this file system
		return exchange(parent, name, filepath.Base(vol.Dir))
	}
	return err
}

// exchange swaps two directories in two steps.
func exchange(parent *os.Root, stage, live string) error {
	old := stage + "-old"
	if err := parent.Rename(live, old); err != nil {
		return err
	}
	if err := parent.Rename(stage, live); err != nil {
		return errors.Join(err, parent.Rename(old, live))
	}
	return parent.Rename(old, stage)
}

func cleanUp(root *os.Root, name string) {
	if err := volume.RemoveAll(context.Background(), root, name); err != nil {
		slog.Warn("could not remove temporary files", "path", filepath.Join(root.Name(), name), "err", err)
	}
}
