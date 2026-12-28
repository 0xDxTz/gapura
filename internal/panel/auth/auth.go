// Package auth owns accounts: passwords, sessions, API keys, two-factor codes
// and the middleware that turns a request into a core.Actor.
package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/brand"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

const (
	cookieName = brand.Slug + "_session"
	keyPrefix  = "gpk_"

	sessionIdle  = 30 * 24 * time.Hour
	sessionMax   = 90 * 24 * time.Hour
	touchSession = 5 * time.Minute // how often use is written down
)

type Options struct {
	Store    *store.Store
	Sealer   core.Sealer
	Recorder core.Recorder
	// PublicURL is accepted as an origin besides the request's own host, for
	// proxies that rewrite the Host header.
	PublicURL string
	// OnChange is called after a user was changed, suspended, deleted or lost
	// a session or key, so that live connections can be checked again.
	OnChange func(userID string)
}

type Service struct {
	Options
	origin    string // host of PublicURL
	hashing   hashing
	byIP      *limiter
	byAccount *limiter
	dummy     string // verified for unknown users, so that they take as long as known ones

	mu    sync.Mutex
	setup string // one-time code while no user exists
}

var _ core.Accounts = (*Service)(nil)

func New(ctx context.Context, o Options) (*Service, error) {
	s := &Service{
		Options:   o,
		hashing:   make(hashing, maxHashing),
		byIP:      newLimiter(10, 6*time.Second),
		byAccount: newLimiter(10, time.Minute),
		dummy:     impossibleHash(),
	}
	if u, err := url.Parse(o.PublicURL); err == nil {
		s.origin = u.Host
	}
	has, err := o.Store.HasUsers(ctx)
	if err != nil {
		return nil, err
	}
	if !has {
		id := strings.ToUpper(store.NewID())
		s.setup = id[:4] + "-" + id[4:8] + "-" + id[8:]
	}
	return s, nil
}

// SetupCode is empty once somebody has an account.
func (s *Service) SetupCode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setup
}

// Principal is an authenticated caller together with how it signed in.
type Principal struct {
	User      store.User
	SessionID string // exactly one of these is set
	KeyID     string
	tokenHash string
	ip        string
}

func (p Principal) Actor() core.Actor {
	return core.Actor{UserID: p.User.ID, Name: p.User.Username, Admin: p.User.Admin(), IP: p.ip}
}

type principalKey struct{}

// PrincipalFrom is for the few places that care how somebody signed in.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// Authenticate resolves the caller, if any, and enforces the same-origin rule
// for cookies. Whether anonymous callers may pass is up to Require.
func (s *Service) Authenticate(next http.Handler) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		p, err := s.principal(r)
		if errors.Is(err, store.ErrNotFound) {
			next.ServeHTTP(w, r)
			return nil
		}
		if err != nil {
			return err
		}
		if p.SessionID != "" && (!safe(r.Method) || r.Header.Get("Upgrade") != "") && !s.sameOrigin(r) {
			return httpx.Forbidden("This request came from another site and was refused.")
		}
		ctx := core.WithActor(context.WithValue(r.Context(), principalKey{}, p), p.Actor())
		next.ServeHTTP(w, r.WithContext(ctx))
		return nil
	})
}

// Require rejects anonymous callers.
func Require(next http.Handler) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		if _, ok := core.ActorFrom(r.Context()); !ok {
			return httpx.Unauthorized()
		}
		next.ServeHTTP(w, r)
		return nil
	})
}

func (s *Service) principal(r *http.Request) (Principal, error) {
	p := Principal{ip: httpx.ClientIP(r)}
	if h := r.Header.Get("Authorization"); h != "" {
		token, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || !strings.HasPrefix(token, keyPrefix) {
			return p, store.ErrNotFound
		}
		p.tokenHash, p.KeyID = hashToken(token), "?"
	} else if c, err := r.Cookie(cookieName); err == nil {
		p.tokenHash, p.SessionID = hashToken(c.Value), "?"
	} else {
		return p, store.ErrNotFound
	}
	return s.lookup(r.Context(), p)
}

func (s *Service) lookup(ctx context.Context, p Principal) (Principal, error) {
	now := time.Now()
	if p.KeyID != "" {
		k, u, err := s.Store.KeyUser(ctx, p.tokenHash, now)
		if err != nil {
			return p, err
		}
		p.KeyID, p.User = k.ID, u
		if k.LastUsedAt == nil || now.Sub(*k.LastUsedAt) > time.Minute {
			s.logTouch(s.Store.TouchKey(ctx, k.ID, now))
		}
	} else {
		c, u, err := s.Store.SessionUser(ctx, p.tokenHash, now)
		if err != nil {
			return p, err
		}
		p.SessionID, p.User = c.ID, u
		if now.Sub(c.LastSeenAt) > touchSession {
			expires := now.Add(sessionIdle)
			if last := c.CreatedAt.Add(sessionMax); expires.After(last) {
				expires = last
			}
			s.logTouch(s.Store.TouchSession(ctx, c.ID, p.ip, now, expires))
		}
	}
	if p.User.Suspended {
		return p, store.ErrNotFound
	}
	return p, nil
}

// logTouch: a full disk must not lock everyone out of a panel that can still read.
func (s *Service) logTouch(err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		slog.Warn("could not record account use", "err", err)
	}
}

// Revalidate checks a long-lived connection's credential again and returns the
// actor with its present role.
func (s *Service) Revalidate(ctx context.Context, p Principal) (core.Actor, error) {
	p, err := s.lookup(ctx, p)
	return p.Actor(), err
}

func safe(method string) bool { return method == http.MethodGet || method == http.MethodHead }

// crossSite is for the public routes that need no cookie but must not be
// triggered by another website either (signing a visitor in to a foreign account).
func (s *Service) crossSite(r *http.Request) bool {
	return (r.Header.Get("Sec-Fetch-Site") != "" || r.Header.Get("Origin") != "") && !s.sameOrigin(r)
}

func (s *Service) sameOrigin(r *http.Request) bool {
	// Browsers send Sec-Fetch-Site only over https and to localhost; elsewhere
	// Origin decides. A request with neither did not come from our pages.
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin"
	}
	u, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && u.Host != "" && (strings.EqualFold(u.Host, r.Host) || strings.EqualFold(u.Host, s.origin))
}

var errCredentials = &httpx.Error{Status: http.StatusUnauthorized,
	Body: api.Error{Code: "unauthorized", Message: "That username and password do not match."}}

func totpError(message string) error {
	return &httpx.Error{Status: http.StatusUnauthorized, Body: api.Error{Code: "totp_required", Message: message}}
}

// verify checks a password and, when the account has it, a second factor. It
// logs the outcome. factor returns "failed" for a wrong code.
func (s *Service) verify(ctx context.Context, login, password, ip string, factor func(store.User) (string, error)) (store.User, error) {
	ipKey := network(ip)
	if !s.byIP.take(ipKey) {
		return store.User{}, httpx.RateLimited()
	}
	u, err := s.Store.FindUser(ctx, login)
	known := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return u, err
	}
	// Hashed, because what somebody types can be a megabyte long.
	account, hash := "?"+hashToken(strings.ToLower(login)), s.dummy
	if known {
		account, hash = u.ID, u.PasswordHash
	}
	// Somebody hammering an account must not lock its owner out, so addresses
	// with a live session of that user do not share the account's limit.
	familiar, err := s.Store.SeenFrom(ctx, u.ID, ip, time.Now())
	if err != nil {
		return u, err
	}
	if !familiar && !s.byAccount.take(account) {
		return u, httpx.RateLimited()
	}
	var match bool
	if err := s.hashing.run(ctx, func() { match = checkPassword(hash, password) }); err != nil {
		return u, err
	}
	if !known || !match {
		s.fail(ctx, login, ip)
		return u, errCredentials
	}
	if u.Suspended {
		return u, httpx.Forbidden("This account is suspended. Ask an admin.")
	}
	method := "password"
	if u.TOTPEnabled {
		method, err = factor(u)
	}
	if method == "failed" {
		s.fail(ctx, login, ip)
		return u, err
	}
	s.byIP.giveBack(ipKey)
	s.byAccount.giveBack(account)
	if err != nil {
		return u, err // no code given yet, or the panel's own fault
	}
	s.Recorder.Record(ctx, core.Actor{UserID: u.ID, Name: u.Username, IP: ip}, "auth.login", nil, map[string]any{"method": method})
	return u, s.Store.TouchLogin(ctx, u.ID, time.Now())
}

func (s *Service) fail(ctx context.Context, login, ip string) {
	if len(login) > 64 {
		login = login[:64]
	}
	s.Recorder.Record(ctx, core.Actor{Name: "system", IP: ip}, "auth.login_failed", nil, map[string]any{"login": login})
}

// secondFactor accepts a TOTP code or a recovery code, each only once.
func (s *Service) secondFactor(ctx context.Context, u store.User, code string) (string, error) {
	code = normalCode(code)
	if code == "" {
		return "", totpError("Enter the code from your authenticator app.")
	}
	if len(code) == 6 {
		secret, err := s.Sealer.Open(u.TOTPSecret)
		if err != nil {
			return "", err
		}
		if step, ok := matchTOTP(secret, code, time.Now()); ok {
			if fresh, err := s.Store.UseTOTPStep(ctx, u.ID, step); err != nil {
				return "", err
			} else if fresh {
				return "totp", nil
			}
		}
	} else if ok, err := s.Store.UseRecoveryCode(ctx, u.ID, hashToken(code)); err != nil {
		return "", err
	} else if ok {
		return "recovery", nil
	}
	return "failed", totpError("That code is wrong or was already used. Wait for the next one.")
}

// Login implements core.Accounts for SFTP. An API key of the account works in
// place of the password; it is the practical choice for accounts with
// two-factor sign-in, where every connection needs a fresh code.
func (s *Service) Login(ctx context.Context, login, password, ip string) (core.Actor, error) {
	if strings.HasPrefix(password, keyPrefix) {
		p, err := s.lookup(ctx, Principal{KeyID: "?", tokenHash: hashToken(password), ip: ip})
		if err == nil && (strings.EqualFold(login, p.User.Username) || strings.EqualFold(login, p.User.Email)) {
			a := p.Actor()
			a.Credential = keyCredential + p.tokenHash
			return a, nil
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return core.Actor{}, err
		}
	}
	code := ""
	if u, err := s.Store.FindUser(ctx, login); err == nil && u.TOTPEnabled && len(password) > 6 {
		password, code = password[:len(password)-6], password[len(password)-6:]
	}
	u, err := s.verify(ctx, login, password, ip, func(u store.User) (string, error) { return s.secondFactor(ctx, u, code) })
	if err != nil {
		return core.Actor{}, err
	}
	a := Principal{User: u, ip: ip}.Actor()
	a.Credential = hashToken(u.PasswordHash)
	return a, nil
}

// keyCredential marks an actor that signed in with an API key; the key's hash
// follows. For a password it is a hash of the stored one, which changes with it.
const keyCredential = "key:"

// Refresh implements core.Accounts: the actor with its present name and role,
// or an error once the account is suspended or gone, its password was changed
// or its API key has ended.
func (s *Service) Refresh(ctx context.Context, a core.Actor) (core.Actor, error) {
	if a.System() {
		return a, nil
	}
	p, err := Principal{ip: a.IP}, error(nil)
	if hash, ok := strings.CutPrefix(a.Credential, keyCredential); ok {
		p.KeyID, p.tokenHash = "?", hash
		p, err = s.lookup(ctx, p)
	} else if p.User, err = s.Store.GetUser(ctx, a.UserID); err == nil &&
		(p.User.Suspended || a.Credential != "" && a.Credential != hashToken(p.User.PasswordHash)) {
		err = store.ErrNotFound
	}
	if errors.Is(err, store.ErrNotFound) {
		return core.Actor{}, httpx.Unauthorized()
	}
	now := p.Actor()
	now.Credential = a.Credential
	return now, err
}

func (s *Service) startSession(w http.ResponseWriter, r *http.Request, u store.User) error {
	// Signing in again replaces the old session of this browser.
	if p, ok := PrincipalFrom(r.Context()); ok && p.SessionID != "" {
		if err := s.Store.DeleteSession(r.Context(), p.User.ID, p.SessionID); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	id, token, now := store.NewID(), newToken(), time.Now()
	agent := r.UserAgent()
	if len(agent) > 256 {
		agent = agent[:256]
	}
	if err := s.Store.CreateSession(r.Context(), store.Session{ID: id, TokenHash: hashToken(token), UserID: u.ID,
		IP: httpx.ClientIP(r), UserAgent: strings.ToValidUTF8(agent, ""),
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(sessionIdle)}); err != nil {
		return err
	}
	// A password changed while this one was being checked has ended every
	// session but the new one.
	if present, err := s.Store.GetUser(r.Context(), u.ID); err != nil || present.PasswordHash != u.PasswordHash {
		if err == nil {
			err = errCredentials
		}
		return errors.Join(err, s.Store.DeleteSession(context.WithoutCancel(r.Context()), u.ID, id))
	}
	setCookie(w, r, token, int(sessionMax/time.Second)) // the server decides when it really ends
	return nil
}

func setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: httpx.IsHTTPS(r)})
}

func (s *Service) checkSetupCode(code string) bool {
	want := s.SetupCode()
	got := strings.ToUpper(strings.TrimSpace(code))
	return want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}

// Run removes expired sessions until ctx ends.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := s.Store.DeleteExpired(ctx, time.Now()); err != nil && ctx.Err() == nil {
			slog.Error("removing expired sessions failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
