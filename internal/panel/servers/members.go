package servers

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

func (s *Service) members(w http.ResponseWriter, c call) error {
	list, err := s.Store.ListMembers(c.Context(), c.srv.ID)
	if err != nil {
		return err
	}
	return httpx.OK(w, list)
}

// grant checks the wanted permissions: known ones, and none that the caller
// lacks unless the member already has it.
func grant(c call, want, have []string) ([]string, error) {
	for _, p := range want {
		if !slices.Contains(Everything, p) {
			return nil, httpx.Invalid("Unknown permission "+p+".", map[string]string{"permissions": "Unknown permission " + p + "."})
		}
		if !slices.Contains(c.perms, p) && !slices.Contains(have, p) {
			return nil, httpx.Forbidden("You cannot give the %q permission because you do not have it yourself.", p)
		}
	}
	out := []string{} // in the usual order and without duplicates
	for _, p := range Everything {
		if slices.Contains(want, p) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *Service) addMember(w http.ResponseWriter, c call) error {
	var req api.SaveMemberRequest
	if err := httpx.Decode(c.Request, &req); err != nil {
		return err
	}
	perms, err := grant(c, req.Permissions, nil)
	if err != nil {
		return err
	}
	u, err := s.Store.FindUser(c.Context(), strings.TrimSpace(req.Login))
	if errors.Is(err, store.ErrNotFound) {
		return httpx.Invalid("Nobody here has this username or email.", map[string]string{"login": "No such user."})
	}
	if err != nil {
		return err
	}
	if u.ID == c.srv.OwnerID {
		return httpx.Conflict("%s owns this server and can already do everything.", u.Username)
	}
	err = s.Store.AddMember(c.Context(), c.srv.ID, u.ID, perms, time.Now())
	var taken *store.TakenError
	if errors.As(err, &taken) {
		return httpx.Conflict("%s is already a member.", u.Username)
	}
	if err != nil {
		return err
	}
	return s.memberSaved(w, c, u.ID, "member.add", http.StatusCreated)
}

func (s *Service) updateMember(w http.ResponseWriter, c call) error {
	var req api.SaveMemberRequest
	if err := httpx.Decode(c.Request, &req); err != nil {
		return err
	}
	m, err := s.member(c)
	if err != nil {
		return err
	}
	perms, err := grant(c, req.Permissions, m.Permissions)
	if err != nil {
		return err
	}
	if err := s.Store.SetMember(c.Context(), c.srv.ID, m.UserID, perms); err != nil {
		return err
	}
	return s.memberSaved(w, c, m.UserID, "member.update", http.StatusOK)
}

func (s *Service) member(c call) (api.Member, error) {
	m, err := s.Store.GetMember(c.Context(), c.srv.ID, c.PathValue("uid"))
	if errors.Is(err, store.ErrNotFound) {
		err = httpx.NotFound("Member")
	}
	return m, err
}

func (s *Service) memberSaved(w http.ResponseWriter, c call, userID, event string, status int) error {
	s.Recheck(userID)
	m, err := s.Store.GetMember(c.Context(), c.srv.ID, userID)
	if err != nil {
		return err
	}
	s.record1(c, event, map[string]any{"user_id": m.UserID, "username": m.Username, "permissions": m.Permissions})
	return httpx.JSON(w, status, m)
}

func (s *Service) removeMember(w http.ResponseWriter, c call) error {
	m, err := s.member(c)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteMember(c.Context(), c.srv.ID, m.UserID); err != nil {
		return err
	}
	s.Recheck(m.UserID)
	s.record1(c, "member.remove", map[string]any{"user_id": m.UserID, "username": m.Username})
	return httpx.NoContent(w)
}
