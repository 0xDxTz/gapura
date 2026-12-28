package auth

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

// RFC 6238, appendix B, shortened to six digits.
func TestTOTPVectors(t *testing.T) {
	key := []byte("12345678901234567890")
	secret := base32.StdEncoding.EncodeToString(key)
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 20000000000: "353130"} {
		if got := totpCode(key, at/totpPeriod); got != want {
			t.Errorf("at %d: %s, want %s", at, got, want)
		}
		if step, ok := matchTOTP(secret, want, time.Unix(at+totpPeriod, 0)); !ok || step != at/totpPeriod {
			t.Errorf("a code of the previous step was refused")
		}
		if _, ok := matchTOTP(secret, want, time.Unix(at+3*totpPeriod, 0)); ok {
			t.Errorf("an old code was accepted")
		}
	}
}

func TestPasswords(t *testing.T) {
	h := HashPassword("pässword 123")
	if !checkPassword(h, "pässword 123") || checkPassword(h, "pässword 124") || h == HashPassword("pässword 123") {
		t.Fatal(h)
	}
	for _, bad := range []string{"", "$argon2id$v=19$m=1,t=0,p=0$AA$AA", "$argon2id$v=19$m=64,t=1,p=1$AA$", "$2a$10$abc"} {
		if checkPassword(bad, "") {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestSealer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "instance.key")
	a, err := LoadSealer(path)
	if err != nil {
		t.Fatal(err)
	}
	sealed, _ := a.Seal("secret")
	b, err := LoadSealer(path) // after a restart
	if err != nil {
		t.Fatal(err)
	}
	if got, err := b.Open(sealed); got != "secret" || err != nil || strings.Contains(sealed, "secret") {
		t.Fatal(got, err)
	}
	other, _ := LoadSealer(path + "2")
	if _, err := other.Open(sealed); err == nil {
		t.Fatal("opened with another key")
	}
}

func TestLimiterStaysBounded(t *testing.T) {
	l := newLimiter(1, time.Hour)
	for i := range 3 * maxBuckets {
		l.take(string(rune(i)) + "x")
	}
	if len(l.buckets) > maxBuckets {
		t.Fatal(len(l.buckets))
	}
	if network("2001:db8:1:2:3::1") != network("2001:db8:1:2:ffff::9") || network("192.0.2.1") == network("192.0.2.2") {
		t.Fatal("wrong grouping")
	}
}

type nobody struct{}

func (nobody) Record(context.Context, core.Actor, string, *core.ServerRef, map[string]any) {}

type routes struct {
	mux  *http.ServeMux
	wrap func(http.Handler) http.Handler
}

func (r routes) Handle(p string, h http.Handler) { r.mux.Handle(p, r.wrap(h)) }

func TestTwoFactor(t *testing.T) {
	ctx := t.Context()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sealer, err := LoadSealer(filepath.Join(t.TempDir(), "key"))
	if err != nil {
		t.Fatal(err)
	}
	const password = "correct horse"
	u, err := CreateUser(ctx, st, api.CreateUserRequest{Username: "root", Email: "r@x.y", Password: password, Role: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(ctx, Options{Store: st, Sealer: sealer, Recorder: nobody{}})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.PublicRoutes(routes{mux, s.Authenticate})
	s.Routes(routes{mux, func(h http.Handler) http.Handler { return s.Authenticate(Require(h)) }})
	handler := httpx.Proxies{}.Resolve(mux)

	var cookie *http.Cookie
	post := func(path string, body, out any) (int, string) {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", path, bytes.NewReader(b))
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if out != nil && w.Code < 300 {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		if c := w.Result().Cookies(); len(c) > 0 {
			cookie = c[0]
		}
		var e api.Error
		json.Unmarshal(w.Body.Bytes(), &e)
		return w.Code, e.Code
	}
	login := func(code string) (int, string) {
		t.Helper()
		cookie = nil
		return post("/api/auth/login", api.LoginRequest{Login: "root", Password: password, TOTP: code}, nil)
	}
	if got, _ := login(""); got != 200 {
		t.Fatal(got)
	}
	var setup api.TOTPSetup
	if got, _ := post("/api/account/totp", nil, &setup); got != 200 || !strings.HasPrefix(setup.URL, "otpauth://totp/Gapura:root?") {
		t.Fatal(got, setup)
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(setup.Secret)
	if err != nil {
		t.Fatal(err)
	}
	// The previous step, the current one and the next are all valid now; each works once.
	step := time.Now().Unix() / totpPeriod
	var codes api.RecoveryCodes
	if got, _ := post("/api/account/totp/enable", api.TOTPEnableRequest{Code: "000"}, nil); got != 400 {
		t.Fatal(got)
	}
	if got, _ := post("/api/account/totp/enable", api.TOTPEnableRequest{Code: totpCode(key, step)}, &codes); got != 200 || len(codes.Codes) != 10 {
		t.Fatal(got, codes)
	}
	if got, code := login(""); got != 401 || code != "totp_required" {
		t.Fatal(got, code)
	}
	if got, _ := login(totpCode(key, step)); got != 401 {
		t.Fatal("the code used for setup was accepted again")
	}
	if got, _ := login(totpCode(key, step+1)); got != 200 {
		t.Fatal("a fresh code was refused:", got)
	}
	if got, _ := login(totpCode(key, step+1)); got != 401 {
		t.Fatal("replayed code accepted")
	}
	if got, _ := login(strings.ToUpper(codes.Codes[3])); got != 200 {
		t.Fatal("recovery code refused:", got)
	}
	if got, _ := login(codes.Codes[3]); got != 401 {
		t.Fatal("recovery code accepted twice")
	}

	// SFTP: password followed by the code, or an API key.
	if _, err := s.Login(ctx, "root", password, "192.0.2.1"); err == nil {
		t.Fatal("SFTP without the code")
	}
	if got, _ := login(codes.Codes[4]); got != 200 {
		t.Fatal(got)
	}
	var k api.CreatedAPIKey
	if got, _ := post("/api/account/keys", api.CreateAPIKeyRequest{Name: "sftp"}, &k); got != 201 {
		t.Fatal(got)
	}
	if a, err := s.Login(ctx, "root", k.Key, "192.0.2.1"); err != nil || a.UserID != u.ID || a.IP != "192.0.2.1" {
		t.Fatal(a, err)
	}
	if _, err := s.Login(ctx, "someone", k.Key, "192.0.2.1"); err == nil {
		t.Fatal("key accepted for another name")
	}

	if got, _ := post("/api/account/totp/disable", api.TOTPDisableRequest{Password: "wrong"}, nil); got != 400 {
		t.Fatal(got)
	}
	if got, _ := post("/api/account/totp/disable", api.TOTPDisableRequest{Password: password}, nil); got != 204 {
		t.Fatal(got)
	}
	if got, _ := login(""); got != 200 {
		t.Fatal(got)
	}
}

func TestSessionsExpire(t *testing.T) {
	ctx := t.Context()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, err := CreateUser(ctx, st, api.CreateUserRequest{Username: "root", Email: "r@x.y", Password: "correct horse", Role: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Options: Options{Store: st}}
	day := 24 * time.Hour
	for _, tc := range []struct {
		name          string
		age, idle     time.Duration
		wantRemaining time.Duration // 0 = signed out
	}{
		{"in use", 40 * day, 10 * day, 30 * day},
		{"idle too long", 40 * day, 31 * day, 0},
		{"near the absolute end", 80 * day, day, 10 * day},
		{"too old", 91 * day, time.Hour, 0},
	} {
		now := time.Now()
		seen := now.Add(-tc.idle)
		c := store.Session{ID: store.NewID(), TokenHash: tc.name, UserID: u.ID, CreatedAt: now.Add(-tc.age), LastSeenAt: seen,
			ExpiresAt: minTime(seen.Add(sessionIdle), now.Add(sessionMax-tc.age))}
		if err := st.CreateSession(ctx, c); err != nil {
			t.Fatal(err)
		}
		_, err := s.lookup(ctx, Principal{SessionID: "?", tokenHash: tc.name})
		if (err == nil) != (tc.wantRemaining > 0) {
			t.Errorf("%s: %v", tc.name, err)
		}
		if err == nil {
			c, _, _ := st.SessionUser(ctx, tc.name, now)
			if got := c.ExpiresAt.Sub(now); (got - tc.wantRemaining).Abs() > time.Minute {
				t.Errorf("%s: %v left, want %v", tc.name, got, tc.wantRemaining)
			}
		}
	}
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
