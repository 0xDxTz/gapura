package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/storage/s3test"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

// keyed seals like an instance key does: another one cannot open it.
type keyed string

func (k keyed) Seal(s string) (string, error) { return string(k) + ":" + s, nil }
func (k keyed) Open(s string) (string, error) {
	if plain, ok := strings.CutPrefix(s, string(k)+":"); ok {
		return plain, nil
	}
	return "", errors.New("sealed with another instance key")
}

type quiet struct{}

func (quiet) Record(context.Context, core.Actor, string, *core.ServerRef, map[string]any) {}

func call(t *testing.T, s *Service, method, path string, body, out any) (int, string) {
	t.Helper()
	mux := http.NewServeMux()
	s.Routes(mux)
	b, err := json.Marshal(body)
	must(t, err)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r.WithContext(core.WithActor(r.Context(), core.Actor{UserID: "a", Admin: true})))
	if out != nil {
		must(t, json.Unmarshal(w.Body.Bytes(), out))
	}
	return w.Code, w.Body.String()
}

// A database that was restored without its instance key must be repairable from
// the settings page, and backups in the bucket must not get out of sight.
func TestUnreadableKeysCanBeEnteredAgain(t *testing.T) {
	ctx := t.Context()
	bucket, empty := s3test.New(), s3test.New()
	defer bucket.Close()
	defer empty.Close()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "x.db"))
	must(t, err)
	defer st.Close()
	req := api.SaveBackupStorageRequest{Endpoint: bucket.URL, Region: s3test.Region, Bucket: s3test.Bucket, PathStyle: true,
		AccessKey: s3test.Access, SecretKey: s3test.Secret, Default: true}
	if code, body := call(t, New(st, keyed("old"), quiet{}), "PUT", "/api/backup-storage", req, nil); code != 200 || strings.Contains(body, s3test.Secret) {
		t.Fatal(code, body)
	}
	must(t, st.CreateUser(ctx, store.User{ID: "u", Username: "u", Email: "u@x", Role: "admin", CreatedAt: time.Now()}, true))
	must(t, st.CreateNode(ctx, store.Node{Node: api.Node{ID: "n", Name: "n", PublicHost: "h", PortStart: 1, PortEnd: 9, CreatedAt: time.Now()}}))
	_, err = st.CreateServer(ctx, store.Server{ID: "srv", Name: "s", OwnerID: "u", TemplateID: "t", TemplateJSON: []byte("{}"), CreatedAt: time.Now()},
		nil, store.Place{Admin: true, Overcommit: true, Candidates: []store.Candidate{{NodeID: "n"}}})
	must(t, err)
	must(t, st.CreateBackup(ctx, store.Backup{ServerID: "srv", ObjectKey: "srv/b.tar.zst",
		Backup: api.Backup{ID: "b", Name: "b", Location: "s3", CreatedAt: time.Now()}}))
	_, err = st.FinishBackup(ctx, "n", "b", "", 3, "abc", time.Now())
	must(t, err)

	s := New(st, keyed("new"), quiet{})
	if _, err := s.Client(ctx); err == nil || !strings.Contains(err.Error(), "enter them again") {
		t.Errorf("no word about what is wrong: %v", err)
	}
	var v api.BackupStorage
	if code, _ := call(t, s, "GET", "/api/backup-storage", nil, &v); code != 200 || v.Configured {
		t.Errorf("%d %+v", code, v)
	}
	without := req
	without.SecretKey = ""
	if code, _ := call(t, s, "PUT", "/api/backup-storage", without, nil); code != 400 {
		t.Errorf("saved without a secret: %d", code)
	}
	elsewhere := req
	elsewhere.Endpoint = empty.URL
	if code, body := call(t, s, "PUT", "/api/backup-storage", elsewhere, nil); code != 409 {
		t.Errorf("a bucket without the backups was accepted: %d %s", code, body)
	}
	c, err := newClient(Config{Endpoint: req.Endpoint, Region: req.Region, Bucket: req.Bucket, PathStyle: true, AccessKey: req.AccessKey, SecretKey: req.SecretKey})
	must(t, err)
	must(t, c.Put(ctx, "srv/b.tar.zst", []byte("zst")))
	if code, body := call(t, s, "PUT", "/api/backup-storage", req, nil); code != 200 {
		t.Errorf("%d %s", code, body)
	}
	if _, err := s.Client(ctx); err != nil {
		t.Error(err)
	}

	refused := func(want string) {
		t.Helper()
		if code, body := call(t, s, "DELETE", "/api/backup-storage", nil, nil); code != 409 || !strings.Contains(body, want) {
			t.Errorf("%d %s, want %q", code, body, want)
		}
	}
	refused("(1), of s. Delete them first.")
	for _, id := range []string{"z", "y", "x"} {
		_, err = st.CreateServer(ctx, store.Server{ID: id, Name: "server " + id, OwnerID: "u", TemplateID: "t", TemplateJSON: []byte("{}"), CreatedAt: time.Now()},
			nil, store.Place{Admin: true, Overcommit: true, Candidates: []store.Candidate{{NodeID: "n"}}})
		must(t, err)
		must(t, st.CreateBackup(ctx, store.Backup{ServerID: id, ObjectKey: id, Backup: api.Backup{ID: id, Name: id, Location: "s3", CreatedAt: time.Now()}}))
	}
	refused("(4), of s, server x, server y and other servers. Delete them first.")
}
