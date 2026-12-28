package webhooks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

type sealer struct{}

func (sealer) Seal(s string) (string, error) { return "sealed:" + s, nil }
func (sealer) Open(s string) (string, error) { return strings.TrimPrefix(s, "sealed:"), nil }

type recorder struct {
	mu     sync.Mutex
	events []string
}

func (r *recorder) Record(_ context.Context, _ core.Actor, event string, _ *core.ServerRef, data map[string]any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, _ := json.Marshal(data)
	r.events = append(r.events, event+string(b))
}

type fixture struct {
	*Service
	t   *testing.T
	mux *http.ServeMux
	rec *recorder
}

func setup(t *testing.T, allowPrivate bool) fixture {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	s := New(st, sealer{}, allowPrivate)
	s.backoff = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }() //nolint:errcheck // always nil
	t.Cleanup(func() { cancel(); <-done; st.Close() })
	f := fixture{s, t, http.NewServeMux(), &recorder{}}
	s.Routes(f.mux, f.rec)
	return f
}

func (f fixture) call(method, path string, body any, want int, out any) {
	f.t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, req.WithContext(core.WithActor(req.Context(), core.Actor{UserID: "a", Name: "root", Admin: true})))
	if w.Code != want {
		f.t.Fatalf("%s %s = %d %s, want %d", method, path, w.Code, w.Body, want)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f fixture) create(url, format string, events ...string) api.CreatedWebhook {
	f.t.Helper()
	var h api.CreatedWebhook
	f.call("POST", "/api/webhooks", api.SaveWebhookRequest{Name: "hook", URL: url, Format: format, Events: events, Enabled: true}, 201, &h)
	return h
}

func (f fixture) waitStatus(id, want string) {
	f.t.Helper()
	var got string
	for range 500 {
		h, err := f.st.GetWebhook(context.Background(), id)
		if err != nil {
			f.t.Fatal(err)
		}
		if got = h.LastStatus; got == want && h.LastSentAt != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatalf("last_status = %q, want %q", got, want)
}

type request struct {
	header http.Header
	body   []byte
}

// receiver answers with the given statuses in turn, then 200.
func receiver(t *testing.T, statuses ...int) (string, chan request) {
	got := make(chan request, 500)
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- request{r.Header, b}
		mu.Lock()
		defer mu.Unlock()
		if len(statuses) > 0 {
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(statuses[0])
			statuses = statuses[1:]
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, got
}

func TestSignedDeliveryWithRetries(t *testing.T) {
	f := setup(t, true)
	url, got := receiver(t, 503, 429)
	h := f.create(url, "json", "server.*")
	f.Deliver(api.Activity{ID: "1", Event: "serverless"})
	f.Deliver(api.Activity{ID: "2", Event: "server.power", ActorName: "alice", ServerName: "Survival", Data: map[string]any{"action": "start"}})
	f.waitStatus(h.ID, "200 OK")

	if len(got) != 3 {
		t.Fatalf("%d requests, want 3", len(got))
	}
	first := <-got
	for r := first; ; r = <-got {
		if r.header.Get("X-Gapura-Event") != "server.power" || r.header.Get("X-Gapura-Delivery") != first.header.Get("X-Gapura-Delivery") {
			t.Fatalf("headers %v", r.header)
		}
		sig := r.header.Get("X-Gapura-Signature")
		var unix int64
		if _, err := fmt.Sscanf(sig, "t=%d,", &unix); err != nil {
			t.Fatal(err)
		}
		if want := sign(h.Secret, time.Unix(unix, 0), r.body); sig != want {
			t.Fatalf("signature %s, want %s", sig, want)
		}
		var a api.Activity
		if err := json.Unmarshal(r.body, &a); err != nil || a.ID != "2" || a.Data["action"] != "start" {
			t.Fatalf("body %s, %v", r.body, err)
		}
		if len(got) == 0 {
			break
		}
	}
}

// The expected value was computed with `openssl dgst -sha256 -hmac`, so that a
// change here cannot silently break receivers.
func TestSignatureFormat(t *testing.T) {
	got := sign("whsec_test", time.Unix(1700000000, 0), []byte(`{"a":1}`))
	if want := "t=1700000000,v1=38877139021993b830af32feea6e18a8da83eb2f6e49ee50bd9e4cf4ca4d3789"; got != want {
		t.Fatalf("got %s", got)
	}
}

func TestRefusalsAreNotRetried(t *testing.T) {
	f := setup(t, true)
	for status, text := range map[int]string{404: "404 Not Found", 302: "302 Found: the URL redirects, use the final address"} {
		url, got := receiver(t, status)
		h := f.create(url, "json", "*")
		f.Deliver(api.Activity{Event: "x"})
		f.waitStatus(h.ID, text)
		time.Sleep(30 * time.Millisecond)
		if len(got) != 1 {
			t.Fatalf("%d: %d requests", status, len(got))
		}
		f.call("DELETE", "/api/webhooks/"+h.ID, nil, 204, nil)
	}
}

func TestDeadReceiverDelaysOnlyItselfAndQueueIsBounded(t *testing.T) {
	f := setup(t, true)
	block := make(chan struct{})
	hit := make(chan struct{}, 1)
	dead := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		select {
		case hit <- struct{}{}:
		default:
		}
		<-block
	}))
	defer dead.Close()
	defer close(block)
	stuck := f.create(dead.URL, "json", "*")
	url, got := receiver(t)
	f.create(url, "json", "*")
	f.Deliver(api.Activity{Event: "n0"})
	<-hit
	const n = queueSize + 50
	for i := 1; i <= n; i++ {
		f.Deliver(api.Activity{Event: fmt.Sprintf("n%d", i)})
		if i%50 == 0 { // the live one must not overflow its own queue
			for j := i - 49; j <= i; j++ {
				if e := (<-got).header.Get("X-Gapura-Event"); e != fmt.Sprintf("n%d", j-1) {
					t.Fatalf("out of order: %s at %d", e, j-1)
				}
			}
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if q := len(f.queues[stuck.ID]); q != queueSize {
		t.Fatalf("stuck queue holds %d", q)
	}
}

func TestPrivateAddressesAreBlockedWhenConnecting(t *testing.T) {
	f := setup(t, false)
	url, got := receiver(t)
	_, port, _ := strings.Cut(strings.TrimPrefix(url, "http://"), ":")
	for _, u := range []string{"http://127.0.0.1:" + port, "http://LOCALHOST/", "http://[::ffff:10.0.0.1]/", "http://169.254.169.254/latest"} {
		var e api.Error
		f.call("POST", "/api/webhooks", api.SaveWebhookRequest{Name: "x", URL: u, Format: "json", Events: []string{"*"}}, 400, &e)
		if e.Fields["url"] == "" {
			t.Errorf("%s: %+v", u, e)
		}
	}
	// A harmless looking name whose DNS answer is loopback: only the dialer can see it.
	h := store.Webhook{SealedSecret: "x", Webhook: api.Webhook{ID: "h", URL: "http://localhost:" + port, Format: "json", Events: []string{"*"}, Enabled: true}}
	if err := f.st.CreateWebhook(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var tested api.Webhook
	f.call("POST", "/api/webhooks/h/test", nil, 200, &tested)
	if !strings.HasPrefix(tested.LastStatus, "Blocked:") || len(got) != 0 {
		t.Fatalf("status %q, %d requests", tested.LastStatus, len(got))
	}
}

func TestIsPrivate(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1": true, "10.1.2.3": true, "172.16.0.1": true, "192.168.1.1": true, "169.254.169.254": true,
		"100.64.0.1": true, "0.0.0.0": true, "255.255.255.255": true, "224.0.0.1": true, "::1": true, "::": true,
		"fe80::1%eth0": true, "fd00::1": true, "::ffff:127.0.0.1": true, "::127.0.0.1": true,
		"64:ff9b::7f00:1": true, "2002:7f00:1::": true, "ff02::1": true,
		"1.1.1.1": false, "172.32.0.1": false, "2606:4700::1111": false, "::ffff:1.1.1.1": false, "64:ff9b::101:101": false,
	} {
		if got := isPrivate(netip.MustParseAddr(addr)); got != want {
			t.Errorf("isPrivate(%s) = %v", addr, got)
		}
	}
}

func TestNetworkErrorDoesNotLeakTheURL(t *testing.T) {
	f := setup(t, true)
	h := f.create("http://127.0.0.1:21399/api/webhooks/1/sekrit", "discord", "*")
	var got api.Webhook
	f.call("POST", "/api/webhooks/"+h.ID+"/test", nil, 200, &got)
	if !strings.HasPrefix(got.LastStatus, "Failed: ") || strings.Contains(got.LastStatus, "sekrit") {
		t.Fatalf("status %q", got.LastStatus)
	}
	if all := strings.Join(f.rec.events, " "); strings.Contains(all, "sekrit") || !strings.Contains(all, "webhook.create") {
		t.Fatalf("recorded %s", all)
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for v, want := range map[string]time.Duration{
		"": 0, "7": 7 * time.Second, "0.5": 500 * time.Millisecond, "-3": 0, "999999999999": maxRetryAfter, "NaN": 0,
		"Thu, 01 Jan 2026 00:00:30 GMT": 30 * time.Second, "Thu, 01 Jan 2015 00:00:30 GMT": 0, "soon": 0,
	} {
		if got := retryAfter(v, now); got != want {
			t.Errorf("retryAfter(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestDiscordMessage(t *testing.T) {
	url, got := receiver(t)
	f := setup(t, true)
	f.create(url, "discord", "backup.done")
	f.Deliver(api.Activity{
		Event: "backup.done", ActorName: "schedule: *Nightly*", ServerName: "@everyone", IP: "10.0.0.9", At: time.Unix(0, 0).UTC(),
		Data: map[string]any{"backup_id": "zzz", "size_bytes": int64(3 << 20), "name": strings.Repeat("x", 3000), "empty": ""},
	})
	body := string((<-got).body)
	var p discordPayload
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	e := p.Embeds[0]
	if e.Title != "Backup done" || e.Color != colorGood || e.Description != `**@everyone** by schedule: \*Nightly\*` {
		t.Fatalf("embed %+v", e)
	}
	if len(e.Fields) != 2 || len(e.Fields[0].Value) > 1024 || e.Fields[1] != (discordField{"Size", "3.0 MiB", true}) {
		t.Fatalf("fields %+v", e.Fields)
	}
	if strings.Contains(body, "10.0.0.9") || strings.Contains(body, "zzz") || !strings.Contains(body, `"allowed_mentions":{"parse":[]}`) {
		t.Fatalf("body %s", body)
	}
}

func TestCRUD(t *testing.T) {
	f := setup(t, true)
	h := f.create("https://example.com/x", "json", "*")
	if !strings.HasPrefix(h.Secret, "whsec_") {
		t.Fatalf("secret %q", h.Secret)
	}
	var list []map[string]any
	f.call("GET", "/api/webhooks", nil, 200, &list)
	if len(list) != 1 || list[0]["secret"] != nil {
		t.Fatalf("list %v", list)
	}
	var up api.Webhook
	f.call("PATCH", "/api/webhooks/"+h.ID, api.SaveWebhookRequest{Name: "new", URL: "https://example.com/y", Format: "discord", Events: []string{"server.*"}}, 200, &up)
	if up.Name != "new" || up.Enabled || up.Format != "discord" || !up.CreatedAt.Equal(h.CreatedAt) {
		t.Fatalf("updated %+v", up)
	}
	var e api.Error
	f.call("POST", "/api/webhooks", api.SaveWebhookRequest{URL: "ftp://x", Format: "slack", Events: []string{"ser*"}}, 400, &e)
	if len(e.Fields) != 3 {
		t.Fatalf("fields %v", e.Fields)
	}
	f.call("POST", "/api/webhooks", api.SaveWebhookRequest{Name: "x", URL: "ftp://x", Format: "json", Events: []string{"*"}}, 400, &e)
	if e.Fields["url"] == "" {
		t.Fatalf("fields %v", e.Fields)
	}
	f.call("PATCH", "/api/webhooks/nope", api.SaveWebhookRequest{Name: "new", URL: "https://example.com/y", Format: "json", Events: []string{"*"}}, 404, nil)
	f.call("DELETE", "/api/webhooks/"+h.ID, nil, 204, nil)
	f.call("DELETE", "/api/webhooks/"+h.ID, nil, 404, nil)

	req := httptest.NewRequest("GET", "/api/webhooks", nil)
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, req.WithContext(core.WithActor(req.Context(), core.Actor{UserID: "b"})))
	if w.Code != 403 {
		t.Fatalf("non-admin got %d", w.Code)
	}
}
