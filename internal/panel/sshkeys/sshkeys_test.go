package sshkeys

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/auth"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

type recorder []string

func (r *recorder) Record(_ context.Context, a core.Actor, event string, _ *core.ServerRef, data map[string]any) {
	if strings.HasPrefix(event, "account.ssh") {
		*r = append(*r, a.Name+" "+event+" "+data["name"].(string))
	}
}

type fixture struct {
	*Service
	t      *testing.T
	url    string
	client *http.Client
	rec    *recorder
	user   api.User
}

// setup runs the routes behind the real sign-in, as the first admin "root".
func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	sealer, err := auth.LoadSealer(filepath.Join(t.TempDir(), "key"))
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	accounts, err := auth.New(ctx, auth.Options{Store: st, Sealer: sealer, Recorder: rec})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	f := &fixture{Service: New(st, rec), t: t, rec: rec}
	accounts.PublicRoutes(mux)
	accounts.Routes(mux)
	f.Routes(mux)
	srv := httptest.NewServer(accounts.Authenticate(mux))
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	f.url, f.client = srv.URL, &http.Client{Jar: jar}
	f.call("POST", "/api/setup", api.SetupRequest{Token: accounts.SetupCode(), Username: "root", Email: "r@example.com", Password: "correct horse"}, 201, &f.user)
	return f
}

func (f *fixture) call(method, path string, body any, want int, out any) {
	f.t.Helper()
	f.send(method, path, "", body, want, out)
}

func (f *fixture) send(method, path, bearer string, body any, want int, out any) {
	f.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, f.url+path, bytes.NewReader(b))
	req.Header.Set("Origin", f.url)
	client := f.client
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	var raw bytes.Buffer
	raw.ReadFrom(resp.Body) //nolint:errcheck // shows in what follows
	if resp.StatusCode != want {
		f.t.Fatalf("%s %s = %d %s, want %d", method, path, resp.StatusCode, &raw, want)
	}
	if out != nil {
		if err := json.Unmarshal(raw.Bytes(), out); err != nil {
			f.t.Fatal(err)
		}
	}
}

func public(t *testing.T, key any) ssh.PublicKey {
	t.Helper()
	k, err := ssh.NewPublicKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func ed(t *testing.T) (ssh.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return public(t, pub), private
}

func line(k ssh.PublicKey) string { return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))) }

func TestKeysOfAnAccount(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	k, _ := ed(t)
	var none []api.SSHKey
	if f.call("GET", "/api/account/ssh-keys", nil, 200, &none); none == nil {
		t.Fatal("an empty list is null")
	}
	var made api.SSHKey
	f.call("POST", "/api/account/ssh-keys", api.CreateSSHKeyRequest{PublicKey: "  " + line(k) + " ana@laptop\n"}, 201, &made)
	if made.Name != "ana@laptop" || made.Type != "ssh-ed25519" || made.Fingerprint != ssh.FingerprintSHA256(k) || made.LastUsedAt != nil {
		t.Fatalf("created %+v", made)
	}
	var e api.Error
	f.call("POST", "/api/account/ssh-keys", api.CreateSSHKeyRequest{Name: "again", PublicKey: line(k)}, 400, &e)
	if !strings.Contains(e.Fields["public_key"], "already") {
		t.Fatalf("twice: %+v", e)
	}

	if _, err := f.Find(ctx, "root", k, "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	other, _ := ed(t)
	if _, err := f.Find(ctx, "root", other, ""); err == nil {
		t.Fatal("an unknown key was found")
	}
	if _, err := f.Find(ctx, "nobody", k, ""); err == nil {
		t.Fatal("a key was found for another name")
	}
	a, err := f.Find(ctx, "r@example.com", k, "192.0.2.1")
	if err != nil || a.UserID != f.user.ID || a.Name != "root" || !a.Admin || a.IP != "192.0.2.1" {
		t.Fatalf("actor %+v, %v", a, err)
	}
	var list []api.SSHKey
	if f.call("GET", "/api/account/ssh-keys", nil, 200, &list); list[0].LastUsedAt != nil {
		t.Fatal("offering a key counts as use")
	}
	if a, err = f.Use(ctx, a); err != nil {
		t.Fatal(err)
	}
	if f.call("GET", "/api/account/ssh-keys", nil, 200, &list); len(list) != 1 || list[0].LastUsedAt == nil {
		t.Fatalf("after use %+v", list)
	}

	suspend := func(on bool) {
		if _, err := f.st.W.Exec("UPDATE users SET suspended = ?, role = 'user'", on); err != nil {
			t.Fatal(err)
		}
	}
	suspend(true)
	if _, err := f.Refresh(ctx, a); err == nil {
		t.Fatal("a suspended account goes on")
	}
	if _, err := f.Use(ctx, a); err == nil {
		t.Fatal("a suspended account signed in")
	}
	suspend(false)
	if now, err := f.Refresh(ctx, a); err != nil || now.Admin || now.Credential != a.Credential {
		t.Fatalf("refreshed %+v, %v", now, err)
	}
	f.call("DELETE", "/api/account/ssh-keys/"+made.ID, nil, 204, nil)
	f.call("DELETE", "/api/account/ssh-keys/"+made.ID, nil, 404, nil)
	if _, err := f.Refresh(ctx, a); err == nil {
		t.Fatal("goes on with a removed key")
	}
	if got := strings.Join(*f.rec, ", "); got != "root account.ssh_key_create ana@laptop, root account.ssh_key_delete ana@laptop" {
		t.Fatalf("events %s", got)
	}
}

func TestOtherPeoplesKeysAndAPIKeys(t *testing.T) {
	f := setup(t)
	k, _ := ed(t)
	if _, err := f.st.W.Exec("INSERT INTO users (id, username, email, password_hash, role, created_at) VALUES ('u2','bob','b','','user',0)"); err != nil {
		t.Fatal(err)
	}
	// The same key may belong to two accounts of one person.
	for _, user := range []string{"u2", f.user.ID} {
		if err := f.st.CreateSSHKey(context.Background(), store.SSHKey{UserID: user, PublicKey: line(k),
			SSHKey: api.SSHKey{ID: "of-" + user, Name: "k", Fingerprint: ssh.FingerprintSHA256(k)}}, 1); err != nil {
			t.Fatal(err)
		}
	}
	f.call("DELETE", "/api/account/ssh-keys/of-u2", nil, 404, nil)
	if a, err := f.Find(context.Background(), "bob", k, ""); err != nil || a.UserID != "u2" {
		t.Fatalf("%+v, %v", a, err)
	}
	var token api.CreatedAPIKey
	f.call("POST", "/api/account/keys", api.CreateAPIKeyRequest{Name: "ci"}, 201, &token)
	f.send("POST", "/api/account/ssh-keys", token.Key, api.CreateSSHKeyRequest{PublicKey: line(k)}, 403, nil)
	f.send("GET", "/api/account/ssh-keys", token.Key, nil, 403, nil)
	if err := f.st.CreateSSHKey(context.Background(), store.SSHKey{UserID: "u2", SSHKey: api.SSHKey{ID: "x"}}, 1); err != store.ErrLimit {
		t.Fatalf("limit: %v", err)
	}
}

func TestParse(t *testing.T) {
	edKey, private := ed(t)
	rsaKey := func(bits int) string {
		k, err := rsa.GenerateKey(rand.Reader, bits)
		if err != nil {
			t.Fatal(err)
		}
		return line(public(t, &k.PublicKey))
	}
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	// What ssh-keygen -t ed25519-sk writes: type, key, application.
	raw, _ := edKey.(ssh.CryptoPublicKey).CryptoPublicKey().(ed25519.PublicKey)
	sk, err := ssh.ParsePublicKey(ssh.Marshal(struct {
		Type string
		Key  []byte
		App  string
	}{ssh.KeyAlgoSKED25519, raw, "ssh:"}))
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"ed25519": line(edKey), "with comment": line(edKey) + " a b c", "rsa": rsaKey(2048), "ecdsa": line(public(t, &ec.PublicKey)), "security key": line(sk),
	} {
		if _, _, problem := parse(text); problem != "" {
			t.Errorf("%s: %s", name, problem)
		}
	}

	block, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, text, want string }{
		{"nothing", " ", ".pub"},
		{"private", string(pem.EncodeToMemory(block)), "private key"},
		{"PuTTY private", "PuTTY-User-Key-File-3: ssh-ed25519\nPrivate-Lines: 1", "private key"},
		{"PuTTY public", "---- BEGIN SSH2 PUBLIC KEY ----\nAAAA\n---- END SSH2 PUBLIC KEY ----", "PuTTYgen"},
		{"two keys", line(edKey) + "\n" + line(edKey), "one key"},
		{"options", `command="id",no-pty ` + line(edKey), "Options"},
		{"option in place of the type", "restrict " + strings.Fields(line(edKey))[1], "not an SSH public key"},
		{"short rsa", rsaKey(1024), "2048"},
		{"garbage", "hello world", "not an SSH public key"},
		{"half", line(edKey)[:40], "not an SSH public key"},
		{"long", "ssh-rsa " + strings.Repeat("A", 20_000), "too long"},
	} {
		if _, _, problem := parse(c.text); !strings.Contains(problem, c.want) {
			t.Errorf("%s: %q, want %q in it", c.name, problem, c.want)
		} else if strings.Contains(problem, "PRIVATE") {
			t.Errorf("%s repeats the key", c.name)
		}
	}
}
