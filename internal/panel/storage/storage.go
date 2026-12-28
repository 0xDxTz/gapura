// Package storage keeps backups in an S3-compatible bucket. The panel holds
// the keys; nodes and browsers only ever get addresses that are valid for one
// object and a limited time.
package storage

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

const (
	setting     = "backup_storage"
	callTimeout = 30 * time.Second
	sweepEvery  = 10 * time.Minute
)

type Service struct {
	st     *store.Store
	sealer core.Sealer
	rec    core.Recorder
	kick   chan struct{}

	saving sync.Mutex // one change at a time; it may wait for the storage
	sweeps sync.Mutex

	mu     sync.Mutex // guards what follows, never held for long
	loaded bool
	client *Client // nil = not set up
}

func New(st *store.Store, sealer core.Sealer, rec core.Recorder) *Service {
	return &Service{st: st, sealer: sealer, rec: rec, kick: make(chan struct{}, 1)}
}

func (s *Service) Routes(r core.Router) {
	r.Handle("GET /api/backup-storage", httpx.Handle(s.get))
	r.Handle("PUT /api/backup-storage", httpx.Handle(s.save))
	r.Handle("DELETE /api/backup-storage", httpx.Handle(s.remove))
	r.Handle("POST /api/backup-storage/test", httpx.Handle(s.test))
}

// Client returns the storage, or an error to show when none is set up.
func (s *Service) Client(ctx context.Context) (*Client, error) {
	c, err := s.current(ctx)
	if err == nil && c == nil {
		err = httpx.Conflict("No backup storage is set up. An admin can add one under Settings.")
	}
	return c, err
}

// Place tells where new backups go: "" = there is no storage, so on the node;
// otherwise the default, "node" or "s3".
func (s *Service) Place(ctx context.Context) (string, error) {
	c, err := s.current(ctx)
	switch {
	case err != nil || c == nil:
		return "", err
	case c.Default:
		return "s3", nil
	}
	return "node", nil
}

// errUnreadable happens when the database came back from a backup without the
// instance key that belongs to it.
var errUnreadable = httpx.Conflict("The saved keys of the backup storage cannot be read on this panel. An admin has to enter them again.")

// saved is current for the settings page, where unreadable keys are no error:
// entering them again there is what repairs it.
func (s *Service) saved(ctx context.Context) (*Client, error) {
	c, err := s.current(ctx)
	if errors.Is(err, errUnreadable) {
		return nil, nil
	}
	return c, err
}

func (s *Service) set(c *Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.client, s.loaded = c, true
}

func (s *Service) current(ctx context.Context) (*Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return s.client, nil
	}
	var c Config
	err := s.st.GetSetting(ctx, setting, &c)
	if errors.Is(err, store.ErrNotFound) {
		s.loaded = true
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if c.SecretKey, err = s.sealer.Open(c.SecretKey); err != nil {
		return nil, errUnreadable
	}
	if s.client, err = newClient(c); err != nil {
		return nil, err
	}
	s.loaded = true
	return s.client, nil
}

// ---------- routes ----------

func view(c *Client) api.BackupStorage {
	if c == nil {
		return api.BackupStorage{}
	}
	return api.BackupStorage{Configured: true, Endpoint: c.Endpoint, Region: c.Region, Bucket: c.Bucket, Prefix: c.Prefix,
		PathStyle: c.PathStyle, AccessKey: c.AccessKey, Default: c.Default}
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	if _, err := core.RequireAdmin(r.Context()); err != nil {
		return err
	}
	c, err := s.saved(r.Context())
	if err != nil {
		return err
	}
	return httpx.OK(w, view(c))
}

var (
	bucketName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,62}$`)
	regionName = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	prefixName = regexp.MustCompile(`^[A-Za-z0-9._/ -]{0,200}$`)
)

// parse checks a request and fills in the saved secret.
func parse(req api.SaveBackupStorageRequest, saved *Client) (*Client, error) {
	fields := map[string]string{}
	c := Config{Endpoint: strings.TrimRight(strings.TrimSpace(req.Endpoint), "/"), Region: strings.TrimSpace(req.Region),
		Bucket: strings.TrimSpace(req.Bucket), Prefix: strings.Trim(strings.TrimSpace(req.Prefix), "/"), PathStyle: req.PathStyle,
		AccessKey: strings.TrimSpace(req.AccessKey), SecretKey: strings.TrimSpace(req.SecretKey), Default: req.Default}
	u, err := url.Parse(c.Endpoint)
	switch {
	case err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "":
		fields["endpoint"] = "Enter an address like https://s3.example.com."
	case u.Path != "":
		fields["endpoint"] = "Enter only the address of the service; the bucket goes in its own field."
	case !c.PathStyle && net.ParseIP(u.Hostname()) != nil:
		fields["path_style"] = "An address with an IP needs path style."
	}
	if c.Region == "" {
		c.Region = "us-east-1" // what everything but AWS itself and R2 accepts
		if u != nil && strings.HasSuffix(u.Hostname(), ".r2.cloudflarestorage.com") {
			c.Region = "auto"
		}
	}
	if !regionName.MatchString(c.Region) {
		fields["region"] = "A region looks like eu-central-1."
	}
	if !bucketName.MatchString(c.Bucket) {
		fields["bucket"] = "Enter the name of the bucket."
	}
	if !prefixName.MatchString(c.Prefix) || strings.Contains(c.Prefix, "..") || strings.Contains(c.Prefix, "//") {
		fields["prefix"] = "Use letters, digits, spaces and . _ - / only."
	}
	if c.AccessKey == "" || strings.ContainsAny(c.AccessKey, "/, \r\n") {
		fields["access_key"] = "Enter the access key."
	}
	if c.SecretKey == "" && saved != nil {
		c.SecretKey = saved.SecretKey
	}
	if c.SecretKey == "" {
		fields["secret_key"] = "Enter the secret key."
	}
	if len(fields) > 0 {
		return nil, httpx.Invalid("Check the highlighted fields.", fields)
	}
	return newClient(c)
}

func (s *Service) test(w http.ResponseWriter, r *http.Request) error {
	if _, err := core.RequireAdmin(r.Context()); err != nil {
		return err
	}
	var req api.SaveBackupStorageRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	saved, err := s.saved(r.Context())
	if err != nil {
		return err
	}
	c, err := parse(req, saved)
	if err != nil {
		return err
	}
	if err := try(r.Context(), c); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// try does everything a backup needs with a small object. Here a problem is
// one of the settings, not of the panel.
func try(ctx context.Context, c *Client) error {
	err := tryObject(ctx, c)
	var e *httpx.Error
	if errors.As(err, &e) {
		return httpx.Invalid(e.Body.Message, nil)
	}
	return err
}

func tryObject(ctx context.Context, c *Client) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	key, body := c.Key("test", rand.Text()), []byte("Gapura was here to test its backup storage.\n")
	if err := c.Put(ctx, key, body); err != nil {
		return Explain(err)
	}
	got, err := c.Get(ctx, key)
	if err == nil && !bytes.Equal(got, body) {
		err = errors.New("the test object came back different")
	}
	if err == nil {
		var id string
		if id, err = c.StartUpload(ctx, key); err == nil {
			err = c.Discard(ctx, key, id)
		}
	}
	if err != nil {
		c.Delete(ctx, key) //nolint:errcheck // the first problem is the one to tell
		return Explain(err)
	}
	return nil
}

func (s *Service) save(w http.ResponseWriter, r *http.Request) error {
	a, err := core.RequireAdmin(r.Context())
	if err != nil {
		return err
	}
	var req api.SaveBackupStorageRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	s.saving.Lock()
	defer s.saving.Unlock()
	saved, err := s.saved(r.Context())
	if err != nil {
		return err
	}
	c, err := parse(req, saved)
	if err != nil {
		return err
	}
	if err := try(r.Context(), c); err != nil {
		return err
	}
	if saved == nil || saved.Endpoint != c.Endpoint || saved.Bucket != c.Bucket {
		if err := s.checkMove(r.Context(), c); err != nil {
			return err
		}
	}
	sealed := c.Config
	if sealed.SecretKey, err = s.sealer.Seal(c.SecretKey); err != nil {
		return err
	}
	if err := s.st.SetSetting(r.Context(), setting, sealed); err != nil {
		return err
	}
	s.set(c)
	s.Sweep()
	s.rec.Record(r.Context(), a, "backup_storage.save", nil, map[string]any{"endpoint": c.Endpoint, "bucket": c.Bucket, "default": c.Default})
	return httpx.OK(w, view(c))
}

// checkMove allows another address only when the backups are there too, for
// example because the same storage got a new name.
func (s *Service) checkMove(ctx context.Context, c *Client) error {
	n, err := s.st.CountObjects(ctx)
	if err != nil || n == 0 {
		return err
	}
	key, err := s.st.StoredObject(ctx)
	if err == nil {
		ctx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		if _, err = c.Size(ctx, key); err == nil {
			return nil
		}
	}
	return httpx.Conflict("The backups in the present bucket (%d) were not found in the new one. Delete them first, or copy the bucket's content over.", n)
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request) error {
	a, err := core.RequireAdmin(r.Context())
	if err != nil {
		return err
	}
	s.sweep(r.Context()) // the last chance to clean up
	s.saving.Lock()
	defer s.saving.Unlock()
	c, err := s.current(r.Context())
	if err != nil {
		slog.Warn("the saved backup storage cannot be read and is removed", "err", err)
	} else if c == nil {
		return httpx.NoContent(w)
	}
	n, err := s.st.CountObjects(r.Context())
	if err != nil {
		return err
	}
	if n > 0 {
		names, err := s.st.ObjectOwners(r.Context(), 4)
		if err != nil {
			return err
		}
		if len(names) > 3 {
			return httpx.Conflict("There are still backups in this storage (%d), of %s and other servers. Delete them first.", n, strings.Join(names[:3], ", "))
		}
		return httpx.Conflict("There are still backups in this storage (%d), of %s. Delete them first.", n, strings.Join(names, ", "))
	}
	if err := s.st.DeleteSetting(r.Context(), setting); err != nil {
		return err
	}
	s.set(nil)
	left, err := s.st.ListTrash(r.Context())
	if err != nil {
		return err
	}
	for _, t := range left {
		slog.Warn("an object may be left in the former backup storage", "key", t.Key)
		if err := s.st.ForgetTrash(r.Context(), t.Key); err != nil {
			return err
		}
	}
	s.rec.Record(r.Context(), a, "backup_storage.delete", nil, nil)
	return httpx.NoContent(w)
}

// Key names the object of a backup.
func (c *Client) Key(serverID, backupID string) string {
	key := serverID + "/" + backupID + ".tar.zst"
	if c.Prefix != "" {
		key = c.Prefix + "/" + key
	}
	return key
}

// Explain says what to do about an error of the storage.
func Explain(err error) error {
	bad := func(msg string) error {
		return &httpx.Error{Status: http.StatusBadGateway, Body: api.Error{Code: "internal", Message: msg}}
	}
	var e *Error
	var dns *net.DNSError
	switch {
	case errors.Is(err, context.Canceled):
		return err
	case errors.As(err, &e):
		switch e.Code {
		case "InvalidAccessKeyId":
			return bad("The backup storage does not know this access key.")
		case "SignatureDoesNotMatch":
			return bad("The backup storage refused the signature. Check the secret key and the region.")
		case "AccessDenied", "Forbidden", "AllAccessDisabled":
			return bad("The backup storage denied access. The key needs to read, write and delete objects in this bucket.")
		case "NoSuchBucket":
			return bad("This bucket does not exist in the backup storage.")
		case "RequestTimeTooSkewed":
			return bad("The clock of the panel's machine is wrong, so the backup storage refuses its requests.")
		case "AuthorizationHeaderMalformed", "PermanentRedirect", "TemporaryRedirect", "Moved Permanently", "Temporary Redirect", "IllegalLocationConstraintException":
			if e.Region != "" {
				return bad("This bucket is in another region: " + e.Region + ".")
			}
			return bad("The region or the address of the backup storage is wrong.")
		}
		return bad("The backup storage answered: " + cmp.Or(e.Message, e.Code) + ".")
	case errors.As(err, &dns):
		return bad("The backup storage was not found: there is no address for " + dns.Name + ". Check the endpoint, and whether it needs path style.")
	case errors.Is(err, context.DeadlineExceeded):
		return bad("The backup storage did not answer in time.")
	}
	slog.Warn("backup storage", "err", err)
	return bad("The backup storage could not be reached. Check the address; the panel's log has details.")
}

// Temporary reports whether repeating a request may help.
func Temporary(err error) bool {
	var e *Error
	return !errors.As(err, &e) || e.Status >= 500 || e.Status == http.StatusTooManyRequests || e.Status == http.StatusRequestTimeout
}

// ---------- cleaning up ----------

// Sweep removes soon what is no longer needed in the bucket.
func (s *Service) Sweep() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Run keeps the bucket clean until ctx ends. What could not be removed is
// tried again.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(sweepEvery)
	defer t.Stop()
	for {
		s.sweep(ctx)
		select {
		case <-ctx.Done():
			return
		case <-s.kick:
		case <-t.C:
		}
	}
}

func (s *Service) sweep(ctx context.Context) {
	s.sweeps.Lock()
	defer s.sweeps.Unlock()
	list, err := s.st.ListTrash(ctx)
	if err != nil || len(list) == 0 {
		return
	}
	c, err := s.current(ctx)
	if err != nil || c == nil {
		return
	}
	for _, t := range list {
		callCtx, cancel := context.WithTimeout(ctx, callTimeout)
		err := c.Discard(callCtx, t.Key, t.UploadID)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("removing an object from the backup storage failed; it is tried again later", "key", t.Key, "err", err)
			}
			return
		}
		if err := s.st.ForgetTrash(ctx, t.Key); err != nil && ctx.Err() == nil {
			slog.Error("saving that an object was removed failed", "key", t.Key, "err", err)
			return
		}
	}
}
