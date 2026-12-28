package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

const linkLifetime = 24 * time.Hour

// createLink makes an address under which one person can choose a password
// once. The admin passes it on and never learns the password.
func (s *Service) createLink(w http.ResponseWriter, r *http.Request, p Principal) error {
	u, err := s.find(r)
	if err != nil {
		return err
	}
	if p.KeyID != "" && u.Admin() {
		return errKeyAdmin
	}
	if u.Suspended {
		return errSuspendedLink
	}
	token, expires := newToken(), now().Add(linkLifetime)
	if err := s.Store.CreatePasswordLink(r.Context(), hashToken(token), u.ID, expires); err != nil {
		return err
	}
	s.record(r, p, "user.password_link", map[string]any{"user_id": u.ID, "username": u.Username})
	return httpx.JSON(w, http.StatusCreated, api.PasswordLink{URL: httpx.BaseURL(r, s.PublicURL) + "/password?token=" + token, ExpiresAt: expires})
}

var (
	errDeadLink      = &httpx.Error{Status: http.StatusNotFound, Body: api.Error{Code: "not_found", Message: "This link was already used or has expired. Ask an admin for a new one."}}
	errSuspendedLink = httpx.Forbidden("This account is suspended, so it cannot get a new password.")
)

// linkUser finds the account of a link. Guesses are limited like logins.
func (s *Service) linkUser(r *http.Request, token string) (store.User, error) {
	ip := network(httpx.ClientIP(r))
	if !s.byIP.take(ip) {
		return store.User{}, httpx.RateLimited()
	}
	u, err := s.Store.PasswordLinkUser(r.Context(), hashToken(token), time.Now())
	if errors.Is(err, store.ErrNotFound) {
		return u, errDeadLink
	}
	s.byIP.giveBack(ip)
	if err == nil && u.Suspended {
		err = errSuspendedLink
	}
	return u, err
}

func (s *Service) linkInfo(w http.ResponseWriter, r *http.Request) error {
	u, err := s.linkUser(r, r.URL.Query().Get("token"))
	if err != nil {
		return err
	}
	return httpx.OK(w, api.PasswordLinkInfo{Username: u.Username})
}

func (s *Service) useLink(w http.ResponseWriter, r *http.Request) error {
	if s.crossSite(r) {
		return httpx.Forbidden("This request came from another site and was refused.")
	}
	var req api.UsePasswordLinkRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	// The link first: strangers must not be able to keep the panel hashing.
	u, err := s.linkUser(r, req.Token)
	if err != nil {
		return err
	}
	if msg := passwordProblem(req.Password); msg != "" {
		return httpx.Invalid(msg, map[string]string{"password": msg}) // the link stays good
	}
	var hash string
	if err := s.hashing.run(r.Context(), func() { hash = HashPassword(req.Password) }); err != nil {
		return err
	}
	if u, err = s.Store.UsePasswordLink(r.Context(), hashToken(req.Token), hash, time.Now()); errors.Is(err, store.ErrNotFound) {
		return errDeadLink
	} else if err != nil {
		return err
	}
	s.changed(u.ID)
	s.record(r, Principal{User: u, ip: httpx.ClientIP(r)}, "account.password_link", nil)
	return httpx.NoContent(w)
}
