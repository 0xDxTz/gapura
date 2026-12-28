package panel

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/0xDxTz/game-panel/internal/api"
)

func TestPasswordLinks(t *testing.T) {
	e := start(t, false)
	user, u := e.user("ayu", api.Quota{})
	path := "/api/users/" + u.ID
	link := func() string {
		t.Helper()
		var l api.PasswordLink
		e.admin.must(201, "POST", path+"/password-link", nil, &l)
		p, err := url.Parse(l.URL)
		if err != nil || !strings.HasPrefix(l.URL, e.srv.URL+"/password?") {
			t.Fatalf("%q, %v", l.URL, err)
		}
		return p.Query().Get("token")
	}
	user.must(403, "POST", path+"/password-link", nil, nil)
	replaced, first := link(), link()
	visitor := e.client()
	visitor.must(404, "GET", "/api/auth/password-link?token="+replaced, nil, nil)
	var info api.PasswordLinkInfo
	visitor.must(200, "GET", "/api/auth/password-link?token="+first, nil, &info)
	if info.Username != "ayu" {
		t.Errorf("%+v", info)
	}
	use := func(c *client, status int, token, pw string) api.Error {
		t.Helper()
		return c.must(status, "POST", "/api/auth/password-link", api.UsePasswordLinkRequest{Token: token, Password: pw}, nil)
	}
	use(visitor, 404, "nonsense", "another password")
	use(visitor, 400, first, "short") // and the link is still good
	evil := e.client()
	evil.header = http.Header{"Origin": {"https://evil.example"}}
	use(evil, 403, first, "another password")

	// Only one of many at once gets through.
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			res := visitor.send("POST", "/api/auth/password-link", api.UsePasswordLinkRequest{Token: first, Password: "another password"})
			res.Body.Close()
			if res.StatusCode == 204 {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Errorf("the link worked %d times", ok.Load())
	}
	user.must(401, "GET", "/api/account", nil, nil) // signed out everywhere
	use(visitor, 404, first, "a third password")
	use(visitor, 404, replaced, "a third password")
	login := func(status int, pw string) {
		t.Helper()
		e.client().must(status, "POST", "/api/auth/login", api.LoginRequest{Login: "ayu", Password: pw}, nil)
	}
	login(401, password)
	login(200, "another password")

	// Suspended accounts, changed passwords and time end a link.
	yes, no, pw := true, false, "set by an admin"
	token := link()
	e.admin.must(200, "PATCH", path, api.UpdateUserRequest{Suspended: &yes}, nil)
	use(visitor, 403, token, "a third password")
	e.admin.must(403, "POST", path+"/password-link", nil, nil)
	e.admin.must(200, "PATCH", path, api.UpdateUserRequest{Suspended: &no, Password: &pw}, nil)
	use(visitor, 404, token, "a third password")
	token = link()
	if _, err := e.p.st.W.Exec("UPDATE password_links SET expires_at = 1"); err != nil {
		t.Fatal(err)
	}
	use(visitor, 404, token, "a third password")

	// Guessing is limited per address.
	guesser := e.client()
	guesser.header.Set("X-Forwarded-For", "198.51.100.7")
	last := 0
	for range 12 {
		last, _ = guesser.do("GET", "/api/auth/password-link?token=x", nil, nil)
	}
	if last != 429 {
		t.Errorf("after twelve guesses: %d", last)
	}

	// An API key cannot open an admin's account this way.
	var key api.CreatedAPIKey
	e.admin.must(201, "POST", "/api/account/keys", api.CreateAPIKeyRequest{Name: "ci"}, &key)
	k := e.client()
	k.header = http.Header{"Authorization": {"Bearer " + key.Key}}
	var me api.User
	k.must(200, "GET", "/api/account", nil, &me)
	k.must(403, "POST", "/api/users/"+me.ID+"/password-link", nil, nil)
	k.must(201, "POST", path+"/password-link", nil, nil)
}
