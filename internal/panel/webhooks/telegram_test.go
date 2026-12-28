package webhooks

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/0xDxTz/game-panel/internal/api"
)

const botToken = "123456:AAsekritsekritsekritsekritsekrit-_x"

// telegram fakes the Bot API: it checks what the real one would refuse and
// answers with the given bodies in turn, then with success.
type telegram struct {
	*httptest.Server
	mu      sync.Mutex
	answers []string // "<status> <json>"
	got     []telegramMessage
	at      []time.Time
}

func fakeTelegram(t *testing.T, answers ...string) *telegram {
	f := &telegram{answers: answers}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var m telegramMessage
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &m); err != nil || r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || m.ParseMode != "HTML" {
			t.Errorf("request %s %s: %v", r.Method, b, err)
		}
		for name := range r.Header {
			if strings.HasPrefix(name, "X-Gapura") {
				t.Errorf("sent %s to Telegram", name)
			}
		}
		if r.URL.Path != "/bot"+botToken+"/sendMessage" {
			w.WriteHeader(401)
			io.WriteString(w, `{"ok":false,"error_code":401,"description":"Unauthorized"}`) //nolint:errcheck // a test server
			return
		}
		f.got, f.at = append(f.got, m), append(f.at, time.Now())
		if len(f.answers) == 0 {
			io.WriteString(w, `{"ok":true,"result":{"message_id":1}}`) //nolint:errcheck // a test server
			return
		}
		status, body, _ := strings.Cut(f.answers[0], " ")
		f.answers = f.answers[1:]
		w.WriteHeader(map[string]int{"400": 400, "403": 403, "404": 404, "429": 429, "502": 502}[status])
		io.WriteString(w, body) //nolint:errcheck // a test server
	}))
	t.Cleanup(f.Close)
	return f
}

func telegramHook(token string) api.SaveWebhookRequest {
	return api.SaveWebhookRequest{Name: "group", Format: "telegram", Events: []string{"server.*"}, Enabled: true, BotToken: token, ChatID: "-100123"}
}

func TestTelegramDelivery(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(old)

	tg := fakeTelegram(t, `429 {"ok":false,"error_code":429,"description":"Too Many Requests: retry after 1","parameters":{"retry_after":1}}`, "502 oops")
	f := setup(t, true)
	f.telegram = tg.URL
	var made map[string]any
	f.call("POST", "/api/webhooks", telegramHook(botToken), 201, &made)
	if made["secret"] != "" || made["chat_id"] != "-100123" || made["url"] != "" || strings.Contains(toJSON(made), "sekrit") {
		t.Fatalf("created %v", made)
	}
	id := made["id"].(string)
	f.Deliver(api.Activity{Event: "server.install_failed", ActorName: "system", ServerName: `<b>&"@admin`, Data: map[string]any{"error": "a < b && c", "node_id": "zzz"}})
	f.waitStatus(id, "200 OK")

	tg.mu.Lock()
	want := "<b>Server install failed</b>\n<b>&lt;b&gt;&amp;&#34;@\u2060admin</b>\nError: <code>a &lt; b &amp;&amp; c</code>"
	if len(tg.got) != 3 || tg.got[2].Text != want || tg.got[2].ChatID != "-100123" || !tg.got[2].LinkPreview.Disabled {
		t.Fatalf("messages %+v", tg.got)
	}
	if wait := tg.at[1].Sub(tg.at[0]); wait < time.Second {
		t.Fatalf("tried again after %v although Telegram asked for a second", wait)
	}
	tg.mu.Unlock()

	var list []map[string]any
	f.call("GET", "/api/webhooks", nil, 200, &list)
	if strings.Contains(toJSON(list), "sekrit") || strings.Contains(logs.String(), "sekrit") || strings.Contains(strings.Join(f.rec.events, ""), "sekrit") {
		t.Fatalf("the token leaked: %v\n%s\n%v", list, &logs, f.rec.events)
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestTelegramTestButtonAndEdits(t *testing.T) {
	tg := fakeTelegram(t)
	f := setup(t, true)
	f.telegram = tg.URL
	var h api.Webhook
	f.call("POST", "/api/webhooks", telegramHook("99:wrongwrongwrongwrongwrong"), 201, &h)
	test := func(want string) {
		t.Helper()
		var got api.Webhook
		f.call("POST", "/api/webhooks/"+h.ID+"/test", nil, 200, &got)
		if !strings.Contains(got.LastStatus, want) || strings.Contains(got.LastStatus, "wrongwrong") || strings.Contains(got.LastStatus, "sekrit") {
			t.Fatalf("last_status %q, want %q", got.LastStatus, want)
		}
	}
	test("does not know this bot token")
	f.call("PATCH", "/api/webhooks/"+h.ID, telegramHook(botToken), 200, nil)
	test("200 OK")
	r := telegramHook("") // keeps the token
	r.ChatID = "@gapura_news"
	f.call("PATCH", "/api/webhooks/"+h.ID, r, 200, &h)
	test("200 OK")
	if last := tg.got[len(tg.got)-1]; last.ChatID != "@gapura_news" || !strings.Contains(last.Text, "<b>Webhook test</b>\nby root\nMessage: ") {
		t.Fatalf("message %+v", last)
	}

	var e api.Error
	f.call("POST", "/api/webhooks", telegramHook(""), 400, &e)
	if e.Fields["bot_token"] == "" {
		t.Fatalf("fields %v", e.Fields)
	}
	f.call("POST", "/api/webhooks", api.SaveWebhookRequest{Format: "telegram"}, 400, &e)
	for _, field := range []string{"name", "bot_token", "chat_id", "events"} {
		if e.Fields[field] == "" {
			t.Errorf("nothing about %s: %v", field, e.Fields)
		}
	}
	e = api.Error{}
	bad := telegramHook("123456/x:sekrit")
	bad.ChatID = "my group"
	f.call("POST", "/api/webhooks", bad, 400, &e)
	if len(e.Fields) != 2 || strings.Contains(toJSON(e), "sekrit") {
		t.Fatalf("fields %v", e.Fields)
	}
	f.call("PATCH", "/api/webhooks/"+h.ID, api.SaveWebhookRequest{Name: "x", URL: "https://example.com", Format: "json", Events: []string{"*"}}, 400, &e)
	if e.Fields["format"] == "" {
		t.Fatalf("fields %v", e.Fields)
	}

	tg.Close()
	test("Failed: ") // the network error names the address, not the URL with the token
}

func TestTelegramAnswers(t *testing.T) {
	for _, c := range []struct {
		status     int
		body, want string
		retry      bool
	}{
		{400, `{"description":"Bad Request: chat not found"}`, "Chat not found.", false},
		{403, `{"description":"Forbidden: bot was blocked by the user"}`, "The bot was blocked", false},
		{403, `{"description":"Forbidden: bot was kicked from the supergroup chat"}`, "not in this group", false},
		{403, `{"description":"Forbidden: bot can't initiate conversation with a user"}`, "press Start", false},
		{400, `{"description":"Bad Request: not enough rights to send text messages to the chat"}`, "right to send", false},
		{400, `{"description":"Bad Request: group chat was upgraded to a supergroup chat","parameters":{"migrate_to_chat_id":-1001234567890}}`, "-1001234567890", false},
		{404, `{"description":"Not Found"}`, "bot token", false},
		{400, `{"description":"Bad Request: something new"}`, "something new", false},
		{418, `<html>`, "418", false},
		{500, ``, "500 Internal Server Error", true},
		{429, `{"parameters":{"retry_after":99999999}}`, "429 Too Many Requests", true},
	} {
		got := telegramResult(c.status, http.Header{}, []byte(c.body))
		if !strings.Contains(got.status, c.want) || got.retry != c.retry || got.wait > maxRetryAfter {
			t.Errorf("%d %s: %+v", c.status, c.body, got)
		}
	}
}

func TestTelegramTextFits(t *testing.T) {
	data := map[string]any{}
	for _, k := range strings.Split("abcdefghijkl", "") {
		data[k+"_long_name_of_a_field"] = strings.Repeat("😀", 1000)
	}
	text := telegramText(api.Activity{Event: "server.create", ActorName: strings.Repeat("😀", 300), ServerName: strings.Repeat("😀", 300), Data: data})
	if n := len(utf16.Encode([]rune(text))); n > 4096 {
		t.Fatalf("%d characters", n)
	}
}
