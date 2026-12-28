// Package sshkeys lets people sign in to SFTP with an SSH key instead of their
// password.
package sshkeys

import (
	"context"
	"crypto/rsa"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/auth"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

const (
	maxKeys    = 50
	maxKeyText = 16 << 10
)

type Service struct {
	st  *store.Store
	rec core.Recorder
}

func New(st *store.Store, rec core.Recorder) *Service { return &Service{st, rec} }

// ---------- signing in ----------

// Find returns the account that login names if it has this key. Nothing is
// proven yet: anybody may offer anybody's public key. So it changes nothing,
// and every reason for "no" is the same error.
func (s *Service) Find(ctx context.Context, login string, key ssh.PublicKey, ip string) (core.Actor, error) {
	u, err := s.st.FindUser(ctx, login)
	if err != nil {
		return core.Actor{}, err
	}
	k, err := s.st.FindSSHKey(ctx, u.ID, ssh.FingerprintSHA256(key))
	if err != nil {
		return core.Actor{}, err
	}
	return core.Actor{UserID: u.ID, Name: u.Username, Admin: u.Admin(), IP: ip, Credential: k.ID}, nil
}

// Use is called once the client has proven that it holds the key of an actor
// returned by Find.
func (s *Service) Use(ctx context.Context, a core.Actor) (core.Actor, error) {
	a, err := s.Refresh(ctx, a)
	if err != nil {
		return a, err
	}
	return a, s.st.TouchSSHKey(ctx, a.Credential, time.Now())
}

// Refresh returns the actor with its present name and role, or an error once
// the account is suspended or gone, or the key was removed.
func (s *Service) Refresh(ctx context.Context, a core.Actor) (core.Actor, error) {
	u, err := s.st.GetUser(ctx, a.UserID)
	if err == nil {
		_, err = s.st.GetSSHKey(ctx, a.UserID, a.Credential)
	}
	if errors.Is(err, store.ErrNotFound) {
		return a, httpx.Unauthorized()
	} else if err != nil {
		return a, err
	}
	if u.Suspended {
		return a, httpx.Forbidden("This account is suspended. Ask an admin.")
	}
	a.Name, a.Admin = u.Username, u.Admin()
	return a, nil
}

// ---------- the account page ----------

// Routes registers the API.
func (s *Service) Routes(r core.Router) {
	own := func(pattern string, h func(http.ResponseWriter, *http.Request, core.Actor) error) {
		r.Handle(pattern, httpx.Handle(func(w http.ResponseWriter, req *http.Request) error {
			p, ok := auth.PrincipalFrom(req.Context())
			if !ok {
				return httpx.Unauthorized()
			}
			if p.KeyID != "" { // it could give itself a second life
				return httpx.Forbidden("API keys cannot manage the account. Sign in to the panel for this.")
			}
			return h(w, req, p.Actor())
		}))
	}
	own("GET /api/account/ssh-keys", s.list)
	own("POST /api/account/ssh-keys", s.create)
	own("DELETE /api/account/ssh-keys/{kid}", s.delete)
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	keys, err := s.st.ListSSHKeys(r.Context(), a.UserID)
	if err != nil {
		return err
	}
	out := make([]api.SSHKey, len(keys))
	for i, k := range keys {
		out[i] = k.SSHKey
	}
	return httpx.OK(w, out)
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	var in api.CreateSSHKeyRequest
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	fields := map[string]string{}
	key, comment, problem := parse(in.PublicKey)
	if problem != "" {
		fields["public_key"] = problem
	}
	name := in.Name
	if strings.TrimSpace(name) == "" {
		name = comment
		if _, bad := httpx.CleanName(name); bad != "" { // not what the person typed, so do not complain
			name = "SSH key"
		}
	}
	name, bad := httpx.CleanName(name)
	if bad != "" {
		fields["name"] = bad
	}
	if len(fields) > 0 {
		return httpx.Invalid("The SSH key is not valid.", fields)
	}
	k := store.SSHKey{UserID: a.UserID, PublicKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))), SSHKey: api.SSHKey{
		ID: store.NewID(), Name: name, Type: key.Type(), Fingerprint: ssh.FingerprintSHA256(key), CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	}}
	err := s.st.CreateSSHKey(r.Context(), k, maxKeys)
	if _, taken := errors.AsType[*store.TakenError](err); taken {
		return httpx.Invalid("The SSH key is not valid.", map[string]string{"public_key": "You already added this key."})
	}
	if errors.Is(err, store.ErrLimit) {
		return httpx.Conflict("You already have %d SSH keys. Remove one you no longer use.", maxKeys)
	}
	if err != nil {
		return err
	}
	s.record(r, a, "account.ssh_key_create", k)
	return httpx.JSON(w, http.StatusCreated, k.SSHKey)
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	k, err := s.st.DeleteSSHKey(r.Context(), a.UserID, r.PathValue("kid"))
	if errors.Is(err, store.ErrNotFound) {
		return httpx.NotFound("SSH key")
	} else if err != nil {
		return err
	}
	s.record(r, a, "account.ssh_key_delete", k)
	return httpx.NoContent(w)
}

func (s *Service) record(r *http.Request, a core.Actor, event string, k store.SSHKey) {
	s.rec.Record(r.Context(), a, event, nil, map[string]any{"key_id": k.ID, "name": k.Name, "fingerprint": k.Fingerprint})
}

// types are what we accept: everything current OpenSSH creates.
var types = []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSA,
	ssh.KeyAlgoSKED25519, ssh.KeyAlgoSKECDSA256}

// parse reads one line of authorized_keys form and says, for a person who has
// never seen one, what is wrong with anything else.
func parse(text string) (key ssh.PublicKey, comment, problem string) {
	const show = "Paste the one line from the .pub file, for example ~/.ssh/id_ed25519.pub."
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return nil, "", show
	case strings.Contains(text, "PRIVATE KEY") || strings.HasPrefix(text, "PuTTY-User-Key-File"):
		return nil, "", "This is the private key. Keep it to yourself; it was not saved. " + show
	case strings.HasPrefix(text, "---- BEGIN SSH2 PUBLIC KEY"):
		return nil, "", `This is the format of PuTTYgen's save button. Copy the text under "Public key for pasting" instead.`
	case strings.ContainsAny(text, "\r\n"):
		return nil, "", "Add one key at a time, as a single line. " + show
	case len(text) > maxKeyText:
		return nil, "", "This is too long for an SSH public key. " + show
	}
	key, comment, options, _, err := ssh.ParseAuthorizedKey([]byte(text))
	if err != nil {
		return nil, "", "This is not an SSH public key. " + show
	}
	if len(options) > 0 {
		return nil, "", "Options in front of the key are not supported. Start with the type, such as ssh-ed25519."
	}
	if _, ok := key.(*ssh.Certificate); ok {
		return nil, "", "Certificates are not supported. " + show
	}
	if !slices.Contains(types, key.Type()) {
		return nil, "", "Keys of the type " + key.Type() + " are not supported. Create one with: ssh-keygen -t ed25519"
	}
	if c, ok := key.(ssh.CryptoPublicKey); ok {
		if k, ok := c.CryptoPublicKey().(*rsa.PublicKey); ok && (k.N.BitLen() < 2048 || k.N.BitLen() > 8192) {
			return nil, "", "RSA keys must have 2048 to 8192 bits. Create a better one with: ssh-keygen -t ed25519"
		}
	}
	return key, comment, ""
}
