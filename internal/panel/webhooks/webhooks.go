// Package webhooks sends activity entries to URLs chosen by an admin, signed,
// with retries, and never to the panel's own private network.
package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/brand"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/store"
	"github.com/0xDxTz/game-panel/internal/version"
)

const (
	headerPrefix   = "X-" + brand.Name + "-"
	attemptTimeout = 10 * time.Second
	intakeSize     = 1024
	// queueSize bounds what one webhook that is down can hold in memory.
	queueSize = 100
	// maxRetryAfter bounds how long a receiver can hold up its own queue.
	maxRetryAfter = time.Hour
)

// Service delivers entries. Every webhook has its own queue, worked off one at
// a time: messages arrive in order and a dead receiver delays only itself.
type Service struct {
	st           *store.Store
	sealer       core.Sealer
	allowPrivate bool
	client       *http.Client
	telegram     string          // base URL; a fake in tests
	backoff      []time.Duration // waits before the 2nd, 3rd, … attempt

	intake chan api.Activity
	wg     sync.WaitGroup
	mu     sync.Mutex
	queues map[string][]delivery // key exists while a worker runs
}

type delivery struct {
	id       string // the same for every attempt, so receivers can drop repeats
	activity api.Activity
}

func New(st *store.Store, sealer core.Sealer, allowPrivate bool) *Service {
	return &Service{
		st: st, sealer: sealer, allowPrivate: allowPrivate,
		client: newClient(allowPrivate), telegram: telegramAPI,
		backoff: []time.Duration{2 * time.Second, 10 * time.Second, time.Minute, 5 * time.Minute},
		intake:  make(chan api.Activity, intakeSize),
		queues:  map[string][]delivery{},
	}
}

// Deliver queues an entry for the webhooks that want it. It never blocks; when
// deliveries cannot keep up the entry is dropped (it is still in the audit log).
func (s *Service) Deliver(a api.Activity) {
	select {
	case s.intake <- a:
	default:
		slog.Warn("webhook intake is full, event dropped", "event", a.Event)
	}
}

// Run delivers until ctx ends. Deliveries still waiting then are dropped.
func (s *Service) Run(ctx context.Context) error {
	defer s.wg.Wait()
	for {
		select {
		case <-ctx.Done():
			return nil
		case a := <-s.intake:
			hooks, err := s.st.ListWebhooks(ctx)
			if err != nil {
				if ctx.Err() == nil {
					slog.Error("webhooks not loaded, event dropped", "event", a.Event, "err", err)
				}
				continue
			}
			for _, h := range hooks {
				if h.Enabled && slices.ContainsFunc(h.Events, func(p string) bool { return matches(p, a.Event) }) {
					s.enqueue(ctx, h.ID, delivery{store.NewID(), a})
				}
			}
		}
	}
}

func matches(pattern, event string) bool {
	if group, ok := strings.CutSuffix(pattern, "*"); ok { // "*" or "server.*"
		return strings.HasPrefix(event, group)
	}
	return pattern == event
}

func (s *Service) enqueue(ctx context.Context, hookID string, d delivery) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, working := s.queues[hookID]
	if len(q) >= queueSize {
		slog.Warn("webhook queue is full, event dropped", "webhook", hookID, "event", d.activity.Event)
		return
	}
	s.queues[hookID] = append(q, d)
	if !working {
		s.wg.Go(func() { s.work(ctx, hookID) })
	}
}

func (s *Service) work(ctx context.Context, hookID string) {
	for {
		s.mu.Lock()
		q := s.queues[hookID]
		if len(q) == 0 || ctx.Err() != nil {
			delete(s.queues, hookID)
			s.mu.Unlock()
			return
		}
		d := q[0]
		s.queues[hookID] = q[1:]
		s.mu.Unlock()
		s.deliver(ctx, hookID, d)
	}
}

// deliver tries until the receiver accepts, refuses for good, or attempts run out.
func (s *Service) deliver(ctx context.Context, hookID string, d delivery) {
	for attempt := 0; ; attempt++ {
		// Read again each time: an edit, a disable or a delete counts at once.
		h, err := s.st.GetWebhook(ctx, hookID)
		if err != nil || !h.Enabled {
			if err != nil && !errors.Is(err, store.ErrNotFound) && ctx.Err() == nil {
				slog.Error("webhook not loaded, event dropped", "webhook", hookID, "err", err)
			}
			return
		}
		res := s.attempt(ctx, h, d)
		if ctx.Err() != nil {
			return
		}
		s.saveStatus(ctx, h.ID, res.status)
		if !res.retry {
			return
		}
		if attempt == len(s.backoff) {
			slog.Warn("webhook delivery given up", "webhook", h.Name, "event", d.activity.Event, "status", res.status)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(max(s.backoff[attempt], res.wait)):
		}
	}
}

func (s *Service) saveStatus(ctx context.Context, id, status string) {
	if err := s.st.SetWebhookStatus(ctx, id, status, time.Now()); err != nil && ctx.Err() == nil {
		slog.Error("webhook status not saved", "webhook", id, "err", err)
	}
}

type result struct {
	status string // "200 OK" or why it failed; shown to admins
	retry  bool
	wait   time.Duration // what the receiver asked for
}

func (s *Service) attempt(ctx context.Context, h store.Webhook, d delivery) result {
	secret, err := s.sealer.Open(h.SealedSecret)
	if err != nil {
		slog.Error("webhook secret cannot be opened", "webhook", h.Name, "err", err)
		return result{status: "The saved secret cannot be read with this instance key. Create the webhook again."}
	}
	target, payload := h.URL, any(d.activity)
	switch h.Format {
	case "discord":
		payload = discordMessage(d.activity)
	case "telegram":
		target, payload = s.telegram+"/bot"+secret+"/sendMessage", newTelegramMessage(h.ChatID, d.activity)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return result{status: "The event could not be encoded: " + err.Error()}
	}
	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return result{status: "The URL is not valid."}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", brand.Name+"/"+version.Version+" (+"+brand.RepoURL+")")
	if h.Format != "telegram" { // there the secret is a password for somebody else's API, not a signing key
		req.Header.Set(headerPrefix+"Event", d.activity.Event)
		req.Header.Set(headerPrefix+"Delivery", d.id)
		req.Header.Set(headerPrefix+"Signature", sign(secret, time.Now(), body))
	}

	resp, err := s.client.Do(req)
	if err != nil {
		if errors.Is(err, errPrivate) {
			return result{status: errPrivate.Error()}
		}
		// url.Error repeats the URL, which for Discord and Telegram contains the token.
		if ue, ok := errors.AsType[*url.Error](err); ok {
			err = ue.Err
		}
		if errors.Is(err, context.DeadlineExceeded) {
			err = fmt.Errorf("no answer within %s", attemptTimeout)
		}
		return result{status: "Failed: " + err.Error(), retry: true}
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10)) // whole, so that the connection can be reused
	if h.Format == "telegram" {
		res := telegramResult(resp.StatusCode, resp.Header, answer)
		res.status = strings.ReplaceAll(res.status, secret, "[token]") // should an answer ever repeat it
		return res
	}
	res := result{status: statusLine(resp.StatusCode)}
	switch {
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
		res.retry, res.wait = true, retryAfter(resp.Header.Get("Retry-After"), time.Now())
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		res.status += ": the URL redirects, use the final address"
	}
	return res
}

func statusLine(code int) string {
	return strings.TrimSpace(strconv.Itoa(code) + " " + http.StatusText(code))
}

// sign returns "t=<unix>,v1=<hex>" where v1 is the HMAC-SHA256 of "<t>.<body>".
// The time is part of what is signed so that a receiver can refuse replays.
func sign(secret string, at time.Time, body []byte) string {
	t := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(t + "."))
	mac.Write(body)
	return "t=" + t + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// retryAfter reads the header in either form, seconds or a date.
func retryAfter(v string, now time.Time) time.Duration {
	var d time.Duration
	if sec, err := strconv.ParseFloat(v, 64); err == nil {
		d = time.Duration(min(max(sec, 0), maxRetryAfter.Seconds()) * float64(time.Second))
	} else if at, err := http.ParseTime(v); err == nil {
		d = at.Sub(now)
	}
	return min(max(d, 0), maxRetryAfter)
}

func newSecret() string { return "whsec_" + rand.Text() }
