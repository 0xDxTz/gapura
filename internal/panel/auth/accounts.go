package auth

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/brand"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
	"github.com/0xDxTz/game-panel/internal/version"
)

const (
	minPassword = 10
	maxPassword = 256
	maxKeys     = 50
)

// PublicRoutes work without signing in; r must run Authenticate.
func (s *Service) PublicRoutes(r core.Router) {
	r.Handle("GET /api/bootstrap", httpx.Handle(s.bootstrap))
	r.Handle("POST /api/setup", httpx.Handle(s.setupFirst))
	r.Handle("POST /api/auth/login", httpx.Handle(s.login))
	r.Handle("GET /api/auth/password-link", httpx.Handle(s.linkInfo))
	r.Handle("POST /api/auth/password-link", httpx.Handle(s.useLink))
}

// Routes need a signed-in caller.
func (s *Service) Routes(r core.Router) {
	r.Handle("POST /api/auth/logout", own(s.logout))
	r.Handle("GET /api/account", httpx.Handle(s.account))
	r.Handle("PATCH /api/account", own(s.updateAccount))
	r.Handle("POST /api/account/password", own(s.changePassword))
	r.Handle("POST /api/account/totp", own(s.totpSetup))
	r.Handle("POST /api/account/totp/enable", own(s.totpEnable))
	r.Handle("POST /api/account/totp/disable", own(s.totpDisable))
	r.Handle("GET /api/account/sessions", own(s.sessions))
	r.Handle("DELETE /api/account/sessions/{sid}", own(s.revokeSession))
	r.Handle("GET /api/account/keys", own(s.keys))
	r.Handle("POST /api/account/keys", own(s.createKey))
	r.Handle("DELETE /api/account/keys/{kid}", own(s.deleteKey))

	r.Handle("GET /api/users", admin(s.listUsers))
	r.Handle("POST /api/users", admin(s.createUser))
	r.Handle("GET /api/users/{uid}", admin(s.getUser))
	r.Handle("PATCH /api/users/{uid}", admin(s.updateUser))
	r.Handle("DELETE /api/users/{uid}", admin(s.deleteUser))
	r.Handle("POST /api/users/{uid}/password-link", admin(s.createLink))
}

type handler func(w http.ResponseWriter, r *http.Request, p Principal) error

// own wraps routes that manage credentials: an API key cannot use them, so a
// leaked key can be revoked and never turns into a stolen account.
func own(h handler) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		p, _ := PrincipalFrom(r.Context())
		if p.SessionID == "" {
			return httpx.Forbidden("API keys cannot manage the account. Sign in to the panel for this.")
		}
		return h(w, r, p)
	})
}

func admin(h handler) http.Handler {
	return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		if _, err := core.RequireAdmin(r.Context()); err != nil {
			return err
		}
		p, _ := PrincipalFrom(r.Context())
		return h(w, r, p)
	})
}

func (s *Service) record(r *http.Request, p Principal, event string, data map[string]any) {
	s.Recorder.Record(r.Context(), p.Actor(), event, nil, data)
}

func (s *Service) changed(userID string) {
	if s.OnChange != nil {
		s.OnChange(userID)
	}
}

// ---------- signing in ----------

func (s *Service) bootstrap(w http.ResponseWriter, r *http.Request) error {
	has, err := s.Store.HasUsers(r.Context())
	if err != nil {
		return err
	}
	b := api.Bootstrap{Name: brand.Name, Version: version.Version, NeedsSetup: !has}
	if p, ok := PrincipalFrom(r.Context()); ok {
		u, err := s.public(r.Context(), p.User)
		if err != nil {
			return err
		}
		b.User = &u
	}
	return httpx.OK(w, b)
}

func (s *Service) public(ctx context.Context, u store.User) (api.User, error) {
	usage, err := s.Store.UsageOf(ctx, u.ID)
	return u.API(usage), err
}

func (s *Service) reply(w http.ResponseWriter, r *http.Request, status int, u store.User) error {
	out, err := s.public(r.Context(), u)
	if err != nil {
		return err
	}
	return httpx.JSON(w, status, out)
}

func (s *Service) setupFirst(w http.ResponseWriter, r *http.Request) error {
	if s.crossSite(r) {
		return httpx.Forbidden("This request came from another site and was refused.")
	}
	var req api.SetupRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if has, err := s.Store.HasUsers(r.Context()); err != nil {
		return err
	} else if has {
		return httpx.Conflict("Setup is already done. Sign in instead.")
	}
	ip := network(httpx.ClientIP(r))
	if !s.byIP.take(ip) {
		return httpx.RateLimited()
	}
	if !s.checkSetupCode(req.Token) {
		return httpx.Invalid("The setup code is not right. It is printed in the log each time the panel starts.",
			map[string]string{"token": "Not the code from the log."})
	}
	s.byIP.giveBack(ip)
	u, err := s.newUser(r.Context(), api.CreateUserRequest{Username: req.Username, Email: req.Email, Password: req.Password, Role: "admin"}, true)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.setup = ""
	s.mu.Unlock()
	if err := s.Store.TouchLogin(r.Context(), u.ID, time.Now()); err != nil {
		return err
	}
	if err := s.startSession(w, r, u); err != nil {
		return err
	}
	s.record(r, Principal{User: u, ip: httpx.ClientIP(r)}, "auth.setup", nil)
	return s.reply(w, r, http.StatusCreated, u)
}

func (s *Service) login(w http.ResponseWriter, r *http.Request) error {
	if s.crossSite(r) {
		return httpx.Forbidden("This request came from another site and was refused.")
	}
	var req api.LoginRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	u, err := s.verify(r.Context(), req.Login, req.Password, httpx.ClientIP(r),
		func(u store.User) (string, error) { return s.secondFactor(r.Context(), u, req.TOTP) })
	if err != nil {
		return err
	}
	if err := s.startSession(w, r, u); err != nil {
		return err
	}
	return s.reply(w, r, http.StatusOK, u)
}

func (s *Service) logout(w http.ResponseWriter, r *http.Request, p Principal) error {
	if err := s.Store.DeleteSession(r.Context(), p.User.ID, p.SessionID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.changed(p.User.ID)
	s.record(r, p, "auth.logout", nil)
	setCookie(w, r, "", -1)
	return httpx.NoContent(w)
}

// ---------- own account ----------

func (s *Service) account(w http.ResponseWriter, r *http.Request) error {
	p, _ := PrincipalFrom(r.Context())
	return s.reply(w, r, http.StatusOK, p.User)
}

func (s *Service) updateAccount(w http.ResponseWriter, r *http.Request, p Principal) error {
	var req api.UpdateUserRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if req.Password != nil || req.Role != nil || req.Suspended != nil || req.Quota != nil {
		return httpx.Forbidden("Here you can only change your username and email.")
	}
	u, changed, err := s.patch(r.Context(), p.User.ID, req)
	if err != nil {
		return err
	}
	if len(changed) > 0 {
		s.record(r, p, "account.update", map[string]any{"changed": changed})
	}
	return s.reply(w, r, http.StatusOK, u)
}

// confirm asks for the password again before something sensitive. It is limited
// like the login, or it would be a way around that; per account separately, so
// that a stolen session cannot use up the attempts of the owner's login.
func (s *Service) confirm(r *http.Request, p Principal, password, field string) error {
	account := "confirm:" + p.User.ID
	if !s.byIP.take(network(p.ip)) || !s.byAccount.take(account) {
		return httpx.RateLimited()
	}
	var ok bool
	if err := s.hashing.run(r.Context(), func() { ok = checkPassword(p.User.PasswordHash, password) }); err != nil {
		return err
	}
	if !ok {
		return httpx.Invalid("Your current password is not right.", map[string]string{field: "Not your current password."})
	}
	s.byIP.giveBack(network(p.ip))
	s.byAccount.giveBack(account)
	return nil
}

func (s *Service) changePassword(w http.ResponseWriter, r *http.Request, p Principal) error {
	var req api.ChangePasswordRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if msg := passwordProblem(req.New); msg != "" {
		return httpx.Invalid(msg, map[string]string{"new": msg})
	}
	if err := s.confirm(r, p, req.Current, "current"); err != nil {
		return err
	}
	if _, _, err := s.patch(r.Context(), p.User.ID, api.UpdateUserRequest{Password: &req.New}); err != nil {
		return err
	}
	if err := s.Store.DeleteSessions(r.Context(), p.User.ID, p.SessionID); err != nil {
		return err
	}
	s.changed(p.User.ID)
	s.record(r, p, "account.password", nil)
	return httpx.NoContent(w)
}

func (s *Service) totpSetup(w http.ResponseWriter, r *http.Request, p Principal) error {
	secret := newTOTPSecret()
	sealed, err := s.Sealer.Seal(secret)
	if err != nil {
		return err
	}
	if _, err := s.Store.UpdateUser(r.Context(), p.User.ID, func(u *store.User) error {
		if u.TOTPEnabled {
			return httpx.Conflict("Two-factor sign-in is already on. Turn it off first to set up another app.")
		}
		u.TOTPSecret = sealed
		return nil
	}); err != nil {
		return err
	}
	return httpx.OK(w, api.TOTPSetup{Secret: secret, URL: totpURL(secret, p.User.Username)})
}

func (s *Service) totpEnable(w http.ResponseWriter, r *http.Request, p Principal) error {
	var req api.TOTPEnableRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if p.User.TOTPEnabled {
		return httpx.Conflict("Two-factor sign-in is already on.")
	}
	if p.User.TOTPSecret == "" {
		return httpx.Conflict("Start the setup first.")
	}
	secret, err := s.Sealer.Open(p.User.TOTPSecret)
	if err != nil {
		return err
	}
	step, ok := matchTOTP(secret, normalCode(req.Code), time.Now())
	if ok {
		if ok, err = s.Store.UseTOTPStep(r.Context(), p.User.ID, step); err != nil {
			return err
		}
	}
	if !ok {
		return httpx.Invalid("That code is not right. Check that the clock of your phone is set automatically.",
			map[string]string{"code": "Not the current code."})
	}
	codes, hashes := newRecoveryCodes()
	if err := s.Store.SetRecoveryCodes(r.Context(), p.User.ID, hashes); err != nil {
		return err
	}
	if _, err := s.Store.UpdateUser(r.Context(), p.User.ID, func(u *store.User) error {
		if u.TOTPSecret != p.User.TOTPSecret {
			return httpx.Conflict("The setup was started again in another window.")
		}
		u.TOTPEnabled = true
		return nil
	}); err != nil {
		return err
	}
	s.record(r, p, "account.totp_enable", nil)
	return httpx.OK(w, api.RecoveryCodes{Codes: codes})
}

func (s *Service) totpDisable(w http.ResponseWriter, r *http.Request, p Principal) error {
	var req api.TOTPDisableRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if err := s.confirm(r, p, req.Password, "password"); err != nil {
		return err
	}
	if err := DisableTOTP(r.Context(), s.Store, p.User.ID); err != nil {
		return err
	}
	s.record(r, p, "account.totp_disable", nil)
	return httpx.NoContent(w)
}

// DisableTOTP is also used by the command line, for people who lost their phone.
func DisableTOTP(ctx context.Context, st *store.Store, userID string) error {
	if _, err := st.UpdateUser(ctx, userID, func(u *store.User) error {
		u.TOTPEnabled, u.TOTPSecret = false, ""
		return nil
	}); err != nil {
		return err
	}
	return st.SetRecoveryCodes(ctx, userID, nil)
}

func (s *Service) sessions(w http.ResponseWriter, r *http.Request, p Principal) error {
	list, err := s.Store.ListSessions(r.Context(), p.User.ID, time.Now())
	if err != nil {
		return err
	}
	out := make([]api.Session, len(list))
	for i, c := range list {
		out[i] = api.Session{ID: c.ID, Current: c.ID == p.SessionID, IP: c.IP, UserAgent: c.UserAgent,
			CreatedAt: c.CreatedAt, LastSeenAt: c.LastSeenAt, ExpiresAt: c.ExpiresAt}
	}
	return httpx.OK(w, out)
}

func (s *Service) revokeSession(w http.ResponseWriter, r *http.Request, p Principal) error {
	id := r.PathValue("sid")
	if err := s.Store.DeleteSession(r.Context(), p.User.ID, id); err != nil {
		return err
	}
	s.changed(p.User.ID)
	s.record(r, p, "account.session_revoke", map[string]any{"session_id": id})
	return httpx.NoContent(w)
}

func (s *Service) keys(w http.ResponseWriter, r *http.Request, p Principal) error {
	list, err := s.Store.ListKeys(r.Context(), p.User.ID)
	if err != nil {
		return err
	}
	out := make([]api.APIKey, len(list))
	for i, k := range list {
		out[i] = k.APIKey
	}
	return httpx.OK(w, out)
}

func (s *Service) createKey(w http.ResponseWriter, r *http.Request, p Principal) error {
	var req api.CreateAPIKeyRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	fields := map[string]string{}
	name, msg := httpx.CleanName(req.Name)
	if msg != "" {
		fields["name"] = msg
	}
	if req.ExpiresInDays < 0 || req.ExpiresInDays > 3650 {
		fields["expires_in_days"] = "Must be between 0 (never) and 3650."
	}
	if len(fields) > 0 {
		return httpx.Invalid("Check the highlighted fields.", fields)
	}
	token := keyPrefix + newToken()
	k := store.APIKey{UserID: p.User.ID, Hash: hashToken(token),
		APIKey: api.APIKey{ID: store.NewID(), Name: name, Prefix: token[:len(keyPrefix)+6], CreatedAt: now()}}
	if req.ExpiresInDays > 0 {
		t := k.CreatedAt.AddDate(0, 0, req.ExpiresInDays)
		k.ExpiresAt = &t
	}
	if err := s.Store.CreateKey(r.Context(), k, maxKeys); errors.Is(err, store.ErrLimit) {
		return httpx.Conflict("You already have %d API keys. Delete one you no longer use.", maxKeys)
	} else if err != nil {
		return err
	}
	s.record(r, p, "account.key_create", map[string]any{"key_id": k.ID, "name": k.Name})
	return httpx.JSON(w, http.StatusCreated, api.CreatedAPIKey{APIKey: k.APIKey, Key: token})
}

func (s *Service) deleteKey(w http.ResponseWriter, r *http.Request, p Principal) error {
	k, err := s.Store.DeleteKey(r.Context(), p.User.ID, r.PathValue("kid"))
	if err != nil {
		return err
	}
	s.changed(p.User.ID)
	s.record(r, p, "account.key_delete", map[string]any{"key_id": k.ID, "name": k.Name})
	return httpx.NoContent(w)
}

// ---------- users (admin) ----------

func (s *Service) listUsers(w http.ResponseWriter, r *http.Request, _ Principal) error {
	users, err := s.Store.ListUsers(r.Context())
	if err != nil {
		return err
	}
	usage, err := s.Store.Usage(r.Context())
	if err != nil {
		return err
	}
	out := make([]api.User, len(users))
	for i, u := range users {
		out[i] = u.API(usage[u.ID])
	}
	return httpx.OK(w, out)
}

func (s *Service) getUser(w http.ResponseWriter, r *http.Request, _ Principal) error {
	u, err := s.find(r)
	if err != nil {
		return err
	}
	return s.reply(w, r, http.StatusOK, u)
}

func (s *Service) find(r *http.Request) (store.User, error) {
	u, err := s.Store.GetUser(r.Context(), r.PathValue("uid"))
	if errors.Is(err, store.ErrNotFound) {
		err = httpx.NotFound("User")
	}
	return u, err
}

var errKeyAdmin = httpx.Forbidden("API keys cannot create or change admin accounts. Sign in to the panel for this.")

func (s *Service) createUser(w http.ResponseWriter, r *http.Request, p Principal) error {
	var req api.CreateUserRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if p.KeyID != "" && req.Role == "admin" {
		return errKeyAdmin
	}
	u, err := s.newUser(r.Context(), req, false)
	if err != nil {
		return err
	}
	s.record(r, p, "user.create", map[string]any{"user_id": u.ID, "username": u.Username, "role": u.Role})
	return s.reply(w, r, http.StatusCreated, u)
}

func (s *Service) updateUser(w http.ResponseWriter, r *http.Request, p Principal) error {
	var req api.UpdateUserRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	old, err := s.find(r)
	if err != nil {
		return err
	}
	if p.KeyID != "" && (old.Admin() || req.Role != nil && *req.Role == "admin") {
		return errKeyAdmin
	}
	u, changed, err := s.patch(r.Context(), old.ID, req)
	if err != nil {
		return err
	}
	if req.Password != nil { // whoever knew the old one is out
		if err := s.Store.DeleteSessions(r.Context(), u.ID, p.SessionID); err != nil {
			return err
		}
	}
	s.changed(u.ID)
	if len(changed) > 0 {
		s.record(r, p, "user.update", map[string]any{"user_id": u.ID, "username": u.Username, "changed": changed})
	}
	return s.reply(w, r, http.StatusOK, u)
}

func (s *Service) deleteUser(w http.ResponseWriter, r *http.Request, p Principal) error {
	u, err := s.find(r)
	if err != nil {
		return err
	}
	if p.KeyID != "" && u.Admin() {
		return errKeyAdmin
	}
	if err := s.Store.DeleteUser(r.Context(), u.ID); err != nil {
		return public(err)
	}
	s.changed(u.ID)
	s.record(r, p, "user.delete", map[string]any{"user_id": u.ID, "username": u.Username})
	return httpx.NoContent(w)
}

// public translates the store's rules into messages.
func public(err error) error {
	var taken *store.TakenError
	switch {
	case errors.As(err, &taken):
		return &httpx.Error{Status: http.StatusConflict, Body: api.Error{Code: "conflict",
			Message: "Another account already uses this " + taken.Field + ".",
			Fields:  map[string]string{taken.Field: "Already in use."}}}
	case errors.Is(err, store.ErrLastAdmin):
		return httpx.Conflict("This is the last active admin. Make someone else an admin first.")
	case errors.Is(err, store.ErrOwnsServers):
		return httpx.Conflict("This user still owns servers. Delete them or give them to someone else first.")
	case errors.Is(err, store.ErrSetupDone):
		return httpx.Conflict("Setup is already done. Sign in instead.")
	}
	return err
}

// CreateUser validates and stores a new account; the command line uses it too.
func CreateUser(ctx context.Context, st *store.Store, req api.CreateUserRequest) (store.User, error) {
	u, err := buildUser(req)
	if err != nil {
		return u, err
	}
	u.PasswordHash = HashPassword(req.Password)
	return u, public(st.CreateUser(ctx, u, false))
}

func (s *Service) newUser(ctx context.Context, req api.CreateUserRequest, first bool) (store.User, error) {
	u, err := buildUser(req)
	if err != nil {
		return u, err
	}
	if err := s.hashing.run(ctx, func() { u.PasswordHash = HashPassword(req.Password) }); err != nil {
		return u, err
	}
	return u, public(s.Store.CreateUser(ctx, u, first))
}

func buildUser(req api.CreateUserRequest) (store.User, error) {
	u := store.User{ID: store.NewID(), Username: strings.TrimSpace(req.Username), Email: strings.TrimSpace(req.Email),
		Role: req.Role, Quota: req.Quota, CreatedAt: now()}
	fields := map[string]string{}
	set(fields, "username", usernameProblem(u.Username))
	set(fields, "email", emailProblem(u.Email))
	set(fields, "password", passwordProblem(req.Password))
	set(fields, "role", roleProblem(u.Role))
	set(fields, "quota", quotaProblem(u.Quota))
	if len(fields) > 0 {
		return u, httpx.Invalid("Check the highlighted fields.", fields)
	}
	return u, nil
}

// patch applies the given fields and returns the names of those that changed.
func (s *Service) patch(ctx context.Context, id string, req api.UpdateUserRequest) (store.User, []string, error) {
	fields := map[string]string{}
	trim := func(v *string) {
		if v != nil {
			*v = strings.TrimSpace(*v)
		}
	}
	trim(req.Username)
	trim(req.Email)
	if req.Username != nil {
		set(fields, "username", usernameProblem(*req.Username))
	}
	if req.Email != nil {
		set(fields, "email", emailProblem(*req.Email))
	}
	if req.Password != nil {
		set(fields, "password", passwordProblem(*req.Password))
	}
	if req.Role != nil {
		set(fields, "role", roleProblem(*req.Role))
	}
	if req.Quota != nil {
		set(fields, "quota", quotaProblem(*req.Quota))
	}
	if len(fields) > 0 {
		return store.User{}, nil, httpx.Invalid("Check the highlighted fields.", fields)
	}
	var hash *string
	if req.Password != nil {
		if err := s.hashing.run(ctx, func() { h := HashPassword(*req.Password); hash = &h }); err != nil {
			return store.User{}, nil, err
		}
	}
	var changed []string
	u, err := s.Store.UpdateUser(ctx, id, func(u *store.User) error {
		assign(&changed, "username", &u.Username, req.Username)
		assign(&changed, "email", &u.Email, req.Email)
		assign(&changed, "password", &u.PasswordHash, hash)
		assign(&changed, "role", &u.Role, req.Role)
		assign(&changed, "suspended", &u.Suspended, req.Suspended)
		assign(&changed, "quota", &u.Quota, req.Quota)
		return nil
	})
	return u, changed, public(err)
}

func assign[T comparable](changed *[]string, name string, dst, src *T) {
	if src != nil && *src != *dst {
		*dst = *src
		*changed = append(*changed, name)
	}
}

func set(fields map[string]string, name, problem string) {
	if problem != "" {
		fields[name] = problem
	}
}

// Usernames appear in SFTP logins as "<username>.<server id>" and must never
// look like an email address, so that logins are unambiguous.
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,31}$`)

func usernameProblem(v string) string {
	if !usernamePattern.MatchString(v) {
		return "Use 2 to 32 letters, digits, dots, dashes or underscores, starting with a letter or digit."
	}
	return ""
}

func emailProblem(v string) string {
	if a, err := mail.ParseAddress(v); err != nil || a.Address != v || len(v) > 254 {
		return "This is not an email address."
	}
	return ""
}

func passwordProblem(v string) string {
	switch n := utf8.RuneCountInString(v); {
	case n < minPassword:
		return "Use at least 10 characters."
	case n > maxPassword:
		return "Use at most 256 characters."
	}
	return ""
}

func roleProblem(v string) string {
	if v != "admin" && v != "user" {
		return "Must be admin or user."
	}
	return ""
}

func quotaProblem(q api.Quota) string {
	for _, v := range []int{q.Servers, q.MemoryMB, q.CPUPercent, q.DiskMB, q.Databases} {
		if v < 0 || v > 1<<30 {
			return "Quotas are whole numbers; 0 means none for servers and databases, and unlimited for the rest."
		}
	}
	return ""
}

// now has the precision that survives the database.
func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }

// ResetPassword is for the command line: it needs no old password and ends
// every session.
func ResetPassword(ctx context.Context, st *store.Store, userID, password string) error {
	if msg := passwordProblem(password); msg != "" {
		return httpx.Invalid(msg, map[string]string{"password": msg})
	}
	hash := HashPassword(password)
	if _, err := st.UpdateUser(ctx, userID, func(u *store.User) error { u.PasswordHash = hash; return nil }); err != nil {
		return err
	}
	return st.DeleteSessions(ctx, userID, "")
}
