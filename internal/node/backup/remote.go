package backup

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/0xDxTz/gapura/internal/netguard"
	"github.com/0xDxTz/gapura/internal/node/volume"
	"github.com/0xDxTz/gapura/internal/nodeapi"
)

// Mover is what moving a server between nodes needs from the node on top of
// volume.Volumes, which refuses a server that is moving.
type Mover interface {
	MovingVolume(id string) (volume.Volume, error)
	// MovedIn is called when the files of a server have arrived, with what the
	// other node knew about it.
	MovedIn(id string, was nodeapi.WorldState) error
}

func (s *Service) movingVolume(id string) (volume.Volume, error) {
	if m, ok := s.v.(Mover); ok {
		return m.MovingVolume(id)
	}
	return s.v.Volume(id)
}

// EndMove stops packing or unpacking a server that no longer moves and
// deletes the archive.
func (s *Service) EndMove(id string) {
	s.stop(id, nodeapi.MoveID)
	p, err := s.path(id, nodeapi.MoveID)
	if err != nil {
		return
	}
	for _, ext := range []string{"", sumExt} {
		if err := os.Remove(p + ext); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("could not remove the archive of a move", "server", id, "err", err)
		}
	}
}

// ---------- object storage ----------

var (
	public  = newRemote(netguard.Control)
	private = newRemote(nil)

	retryDelays = []time.Duration{time.Second, 2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute}
)

// newRemote returns a client for presigned addresses. A redirect would not
// carry the signature, so none is followed.
func newRemote(control func(network, address string, c syscall.RawConn) error) *http.Client {
	d := net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second, Control: control}
	return &http.Client{
		Transport:     &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 15 * time.Second, ForceAttemptHTTP2: true, IdleConnTimeout: time.Minute, ResponseHeaderTimeout: silence},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// remote returns the client for a bucket, which only the panel knows to be on
// a private network on purpose.
func remote(isPrivate bool) *http.Client {
	if isPrivate {
		return private
	}
	return public
}

const (
	slowest = 32 << 10        // bytes per second; a part that takes longer is sent again
	silence = 2 * time.Minute // without a byte from the storage ends a connection
)

// upload packs a volume straight into the parts of a multipart upload.
func upload(ctx context.Context, vol volume.Volume, t nodeapi.UploadTarget) (nodeapi.BackupResult, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	u := &uploader{ctx: ctx, target: t, full: make(chan []byte), free: make(chan []byte, 2), done: make(chan struct{})}
	u.free <- nil // two buffers, made when needed: one fills while the other is sent
	u.free <- nil
	go func() {
		defer close(u.done)
		for part := range u.full {
			if err := u.send(part); err != nil {
				u.err = err
				cancel(err) // stops the packing
				return
			}
			u.free <- part[:0]
		}
	}()
	size, sum, err := pack(ctx, vol, u)
	if err == nil && len(u.buf) > 0 {
		err = u.flush()
	}
	close(u.full)
	<-u.done
	if u.err != nil {
		err = u.err
	}
	return nodeapi.BackupResult{SizeBytes: size, SHA256: sum, Parts: u.parts}, err
}

type uploader struct {
	ctx    context.Context
	target nodeapi.UploadTarget
	buf    []byte // being filled
	have   bool   // buf is one of the two buffers
	full   chan []byte
	free   chan []byte
	done   chan struct{}

	// Of the sending goroutine until done is closed.
	parts []nodeapi.UploadedPart
	err   error
}

func (u *uploader) Write(p []byte) (int, error) {
	n := 0
	for len(p) > 0 {
		if !u.have {
			select {
			case u.buf = <-u.free:
				u.have = true
			case <-u.ctx.Done():
				return n, u.ctx.Err()
			}
		}
		room := int(u.target.PartSize) - len(u.buf)
		m := min(room, len(p))
		u.buf = append(u.buf, p[:m]...)
		p, n = p[m:], n+m
		if m == room {
			if err := u.flush(); err != nil {
				return n, err
			}
		}
	}
	return n, nil
}

func (u *uploader) flush() error {
	select {
	case u.full <- u.buf:
		u.buf, u.have = nil, false
		return nil
	case <-u.ctx.Done():
		return u.ctx.Err()
	}
}

func (u *uploader) send(part []byte) error {
	number := len(u.parts) + 1
	if number > len(u.target.URLs) {
		return volume.Invalid("The server grew too much during the backup. Start it again.")
	}
	for try := 0; ; try++ {
		tag, again, err := put(u.ctx, remote(u.target.Private), u.target.URLs[number-1], part)
		if err == nil {
			u.parts = append(u.parts, nodeapi.UploadedPart{Number: number, ETag: tag})
			return nil
		}
		if u.ctx.Err() != nil {
			return u.ctx.Err()
		}
		if !again || try == len(retryDelays) {
			return err
		}
		slog.Warn("sending a part of a backup failed and is repeated", "part", number, "err", err)
		if !sleep(u.ctx, retryDelays[try]) {
			return u.ctx.Err()
		}
	}
}

func put(ctx context.Context, client *http.Client, address string, part []byte) (tag string, again bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute+time.Duration(len(part)/slowest)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, address, bytes.NewReader(part))
	if err != nil {
		return "", false, errors.New("the address of the backup storage is not valid")
	}
	res, err := client.Do(req)
	if err != nil {
		return "", !errors.Is(err, netguard.ErrPrivate), unreachable(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", retryable(res.StatusCode), refused(res)
	}
	if tag = res.Header.Get("ETag"); tag == "" {
		return "", false, volume.Invalid("The backup storage did not confirm a part of the backup.")
	}
	return tag, false, nil
}

func retryable(status int) bool {
	return status >= 500 || status == http.StatusRequestTimeout || status == http.StatusTooManyRequests
}

// unreachable hides the address, which works like a password.
func unreachable(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	if errors.Is(err, netguard.ErrPrivate) {
		return volume.Invalid("The backup storage has a private address on this node's network, but not for the panel. Use an address that is the same for both.")
	}
	return volume.Invalid("The backup storage could not be reached: %v.", err)
}

func refused(res *http.Response) error {
	var e struct{ Code, Message string }
	b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	xml.Unmarshal(b, &e) //nolint:errcheck // the status is enough
	return volume.Invalid("The backup storage refused the request: %s.", strings.TrimRight(cmp.Or(e.Message, e.Code, res.Status), "."))
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// remember keeps the result of an upload for a panel that is away just now.
func remember(dst string, res nodeapi.BackupResult) error {
	b, err := json.Marshal(res)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(dst), 0o700)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(dst+uploadedExt, b, 0o600)
}

// repeat sends the result of an upload once more, if there is one.
func (s *Service) repeat(serverID, p string) bool {
	b, err := os.ReadFile(p + uploadedExt)
	var res nodeapi.BackupResult
	if err != nil || json.Unmarshal(b, &res) != nil {
		return false
	}
	s.emit(nodeapi.Event{Type: "backup", ServerID: serverID, Backup: &res})
	return true
}

// source reads an object and takes up where it was when the connection breaks.
type source struct {
	ctx     context.Context
	client  *http.Client
	address string
	body    io.ReadCloser
	hangUp  context.CancelFunc // ends the present request
	off     int64
	tries   int
}

func (r *source) open() error {
	for ; ; r.tries++ {
		again, err := r.request()
		if err == nil {
			return nil
		}
		if r.ctx.Err() != nil {
			return r.ctx.Err()
		}
		if !again || r.tries == len(retryDelays) {
			return err
		}
		if !sleep(r.ctx, retryDelays[r.tries]) {
			return r.ctx.Err()
		}
	}
}

func (r *source) request() (again bool, err error) {
	ctx, cancel := context.WithCancel(r.ctx)
	defer func() {
		if err != nil {
			cancel()
		}
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.address, nil)
	if err != nil {
		return false, volume.Invalid("The address of the backup is not valid.")
	}
	want := http.StatusOK
	if r.off > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(r.off, 10)+"-")
		want = http.StatusPartialContent
	}
	res, err := r.client.Do(req)
	if err != nil {
		return !errors.Is(err, netguard.ErrPrivate), unreachable(err)
	}
	if res.StatusCode != want {
		defer res.Body.Close()
		if res.StatusCode == http.StatusNotFound {
			return false, volume.NotFound("The backup is no longer in the backup storage.")
		}
		return retryable(res.StatusCode), refused(res)
	}
	r.body, r.hangUp = res.Body, cancel
	return false, nil
}

func (r *source) Read(p []byte) (int, error) {
	for {
		if r.body == nil {
			if err := r.open(); err != nil {
				return 0, err
			}
		}
		watch := time.AfterFunc(silence, r.hangUp) // a dead line would keep the server locked for good
		n, err := r.body.Read(p)
		watch.Stop()
		r.off += int64(n)
		if n > 0 {
			r.tries = 0 // only failures in a row count
		}
		if err == nil || err == io.EOF || r.ctx.Err() != nil {
			return n, err
		}
		r.Close()
		if n > 0 {
			return n, nil
		}
		if r.tries++; r.tries > len(retryDelays) {
			return 0, unreachable(err)
		}
	}
}

func (r *source) Close() error {
	if r.body == nil {
		return nil
	}
	err := r.body.Close()
	r.hangUp()
	r.body = nil
	return err
}

// ---------- routes ----------

const archiveType = "application/zstd"

func (s *Service) restoreFrom(w http.ResponseWriter, r *http.Request) error {
	if r.Header.Get("Content-Type") == archiveType {
		return s.moveIn(w, r)
	}
	var req nodeapi.RestoreFromURLRequest
	if err := volume.Decode(w, r, &req); err != nil {
		return err
	}
	if req.URL == "" || !validSum(req.SHA256) || !validID(req.BackupID) {
		return volume.Invalid("The request to restore a backup is not complete.")
	}
	id := r.PathValue("id")
	vol, err := s.v.Volume(id)
	if err != nil {
		return err
	}
	var release func()
	lock := func() (err error) {
		release, err = s.v.Lock(id, "restore")
		return err
	}
	err = s.start("restore", id, req.BackupID, lock, func(ctx context.Context) (nodeapi.BackupResult, error) {
		defer release()
		src := &source{ctx: ctx, client: remote(req.Private), address: req.URL}
		defer src.Close()
		if err := src.open(); err != nil { // before anything is prepared
			return nodeapi.BackupResult{}, err
		}
		return nodeapi.BackupResult{}, s.marked(id, req.BackupID, func() error { return restore(ctx, vol, src, req.SHA256, req.Wipe) })
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

func validSum(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size
}

// moveIn unpacks a server that comes from another node.
func (s *Service) moveIn(w http.ResponseWriter, r *http.Request) error {
	id, sum := r.PathValue("id"), r.URL.Query().Get("sha256")
	if !validSum(sum) {
		return volume.Invalid("The checksum is missing.")
	}
	var was nodeapi.WorldState // stays empty when the panel or the other node is older
	if v := r.URL.Query().Get("world"); v != "" {
		if err := json.Unmarshal([]byte(v), &was); err != nil {
			return volume.Invalid("What is known about the world is not valid.")
		}
	}
	vol, err := s.movingVolume(id)
	if err != nil {
		return err
	}
	ctx, finish, err := s.begin("move", id, nodeapi.MoveID)
	if err != nil {
		return err
	}
	defer finish()
	// Whoever ends first ends both: the panel's request or the move.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(r.Context(), cancel)()
	if err := restore(ctx, vol, r.Body, sum, true); err != nil {
		if ctx.Err() != nil {
			return volume.Conflict("The transfer was interrupted.")
		}
		return err
	}
	if m, ok := s.v.(Mover); ok {
		if err := m.MovedIn(id, was); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// receive stores a finished backup that comes along with a server.
func (s *Service) receive(w http.ResponseWriter, r *http.Request) error {
	id, sum := r.PathValue("id"), r.URL.Query().Get("sha256")
	dst, err := s.path(id, r.PathValue("bid"))
	if err != nil {
		return err
	}
	if !validSum(sum) {
		return volume.Invalid("The checksum is missing.")
	}
	if _, err := s.movingVolume(id); err != nil {
		return err
	}
	err = create(dst, func(w io.Writer) (string, error) {
		hash := sha256.New()
		if _, err := io.CopyBuffer(io.MultiWriter(w, hash), volume.Reader(r.Context(), r.Body), make([]byte, 256<<10)); err != nil {
			return "", err
		}
		if hex.EncodeToString(hash.Sum(nil)) != sum {
			return "", volume.Invalid("The backup arrived damaged.")
		}
		return sum, nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
