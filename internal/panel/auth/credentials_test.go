package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/store"
)

// onRecord lets a test act at the moment something is recorded.
type onRecord func(event string)

func (f onRecord) Record(_ context.Context, _ core.Actor, event string, _ *core.ServerRef, _ map[string]any) {
	if f != nil {
		f(event)
	}
}

const testPassword = "correct horse"

func service(t *testing.T, rec onRecord) (*Service, store.User) {
	t.Helper()
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	u, err := CreateUser(t.Context(), st, api.CreateUserRequest{Username: "root", Email: "r@x.y", Password: testPassword, Role: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(t.Context(), Options{Store: st, Recorder: rec})
	if err != nil {
		t.Fatal(err)
	}
	return s, u
}

// call sends a request from ip, with the session token if there is one.
func call(s *Service, ip, token, path string, body any) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	s.PublicRoutes(routes{mux, s.Authenticate})
	s.Routes(routes{mux, func(h http.Handler) http.Handler { return s.Authenticate(Require(h)) }})
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", path, bytes.NewReader(b))
	r.RemoteAddr = netip.AddrPortFrom(netip.MustParseAddr(ip), 1234).String()
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if token != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: token})
	}
	w := httptest.NewRecorder()
	httpx.Proxies{}.Resolve(mux).ServeHTTP(w, r)
	return w
}

// An SFTP connection stays open for hours, so it asks again and again.
func TestRefreshNoticesEndedCredentials(t *testing.T) {
	s, u := service(t, nil)
	ctx := t.Context()
	try := func(password string) (core.Actor, error) {
		a, err := s.Login(ctx, "root", password, "192.0.2.1")
		if err != nil {
			return a, err
		}
		return s.Refresh(ctx, a) // the refreshed one must be good for the next time as well
	}
	login := func(password string) core.Actor {
		t.Helper()
		a, err := try(password)
		if err != nil || a.UserID != u.ID || a.IP != "192.0.2.1" {
			t.Fatalf("%+v %v", a, err)
		}
		return a
	}
	key := func(name string, expires *time.Time) string {
		t.Helper()
		token := keyPrefix + newToken()
		if err := s.Store.CreateKey(ctx, store.APIKey{UserID: u.ID, Hash: hashToken(token),
			APIKey: api.APIKey{ID: name, Name: name, CreatedAt: now(), ExpiresAt: expires}}, 10); err != nil {
			t.Fatal(err)
		}
		return token
	}
	byPassword, byKey := login(testPassword), login(key("a", nil))
	// It has to be good at first. A busy machine may need longer for that than the
	// key lives, and then it gets another one that lives longer.
	var byShortKey core.Actor
	var soon time.Time
	for life := 300 * time.Millisecond; ; life *= 4 {
		soon = time.Now().Add(life)
		a, err := try(key("b"+life.String(), &soon))
		if err == nil {
			if a.UserID != u.ID || a.IP != "192.0.2.1" {
				t.Fatalf("%+v", a)
			}
			byShortKey = a
			break
		}
		if time.Now().Before(soon) || life > time.Minute {
			t.Fatalf("a key that is still good: %v", err)
		}
	}

	time.Sleep(time.Until(soon) + 10*time.Millisecond)
	if _, err := s.Refresh(ctx, byShortKey); err == nil {
		t.Error("an expired key goes on")
	}
	if _, err := s.Store.DeleteKey(ctx, u.ID, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, byKey); err == nil {
		t.Error("a deleted key goes on")
	}
	if _, err := s.Refresh(ctx, byPassword); err != nil {
		t.Error(err)
	}
	if err := ResetPassword(ctx, s.Store, u.ID, "another password"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, byPassword); err == nil {
		t.Error("the old password goes on")
	}
}

// Changing the password ends other sessions, also one that is just beginning.
func TestPasswordChangedDuringLogin(t *testing.T) {
	var s *Service
	var u store.User
	s, u = service(t, func(event string) {
		if event == "auth.login" { // the old password was found to be right
			if err := ResetPassword(t.Context(), s.Store, u.ID, "another password"); err != nil {
				t.Error(err)
			}
		}
	})
	w := call(s, "192.0.2.1", "", "/api/auth/login", api.LoginRequest{Login: "root", Password: testPassword})
	list, err := s.Store.ListSessions(t.Context(), u.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if w.Code != 401 || len(w.Result().Cookies()) != 0 || len(list) != 0 {
		t.Errorf("%d, %d sessions", w.Code, len(list))
	}
}

// Whoever has only a session must not be able to guess the password with it.
func TestConfirmationIsLimitedPerAccount(t *testing.T) {
	s, _ := service(t, nil)
	w := call(s, "192.0.2.1", "", "/api/auth/login", api.LoginRequest{Login: "root", Password: testPassword})
	token := w.Result().Cookies()[0].Value
	last := 0
	for i := range 12 {
		last = call(s, fmt.Sprintf("203.0.113.%d", i), token, "/api/account/password",
			api.ChangePasswordRequest{Current: "wrong password", New: "another password"}).Code
	}
	if last != 429 {
		t.Errorf("from many addresses: %d", last)
	}
	if got := call(s, "198.51.100.7", "", "/api/auth/login", api.LoginRequest{Login: "root", Password: testPassword}).Code; got != 200 {
		t.Errorf("the owner's login was locked as well: %d", got)
	}
}

// The limiter remembers thousands of names that strangers typed.
func TestLimiterKeysAreShort(t *testing.T) {
	s, _ := service(t, nil)
	if got := call(s, "192.0.2.1", "", "/api/auth/login", api.LoginRequest{Login: strings.Repeat("a", 900_000), Password: "x"}).Code; got != 401 {
		t.Fatal(got)
	}
	for k := range s.byAccount.buckets {
		if len(k) > 100 {
			t.Errorf("a key of %d bytes is kept", len(k))
		}
	}
}
