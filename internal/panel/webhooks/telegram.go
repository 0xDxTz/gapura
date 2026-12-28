package webhooks

import (
	"encoding/json"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

const telegramAPI = "https://api.telegram.org"

var (
	botTokenPattern = regexp.MustCompile(`^[1-9][0-9]{0,15}:[A-Za-z0-9_-]{20,60}$`)
	chatIDPattern   = regexp.MustCompile(`^(-?[1-9][0-9]{0,18}|@[A-Za-z][A-Za-z0-9_]{3,31})$`)
)

type telegramMessage struct {
	ChatID      string `json:"chat_id"`
	Text        string `json:"text"`
	ParseMode   string `json:"parse_mode"`
	LinkPreview struct {
		Disabled bool `json:"is_disabled"`
	} `json:"link_preview_options"`
}

func newTelegramMessage(chatID string, a api.Activity) telegramMessage {
	m := telegramMessage{ChatID: chatID, Text: telegramText(a), ParseMode: "HTML"}
	m.LinkPreview.Disabled = true
	return m
}

// telegramText says what the Discord embed says. Its longest result stays far
// below the 4096 characters Telegram takes.
func telegramText(a api.Activity) string {
	s := summarize(a)
	var b strings.Builder
	b.WriteString("<b>" + html.EscapeString(s.title) + "</b>")
	who := ""
	if s.server != "" {
		who = "<b>" + telegramName(s.server) + "</b>"
	}
	if s.actor != "" {
		who = strings.TrimSpace(who + " by " + telegramName(s.actor))
	}
	if who != "" {
		b.WriteString("\n" + who)
	}
	for _, f := range s.fields {
		// Inside <code> Telegram does not turn text into links and mentions.
		b.WriteString("\n" + html.EscapeString(f.name) + ": <code>" + html.EscapeString(shorten(f.value, 150)) + "</code>")
	}
	return b.String()
}

// telegramName keeps a name such as "@someone" from notifying that person: the
// word joiner after the @ is invisible.
func telegramName(s string) string {
	return html.EscapeString(strings.ReplaceAll(shorten(s, 100), "@", "@\u2060"))
}

// telegramResult puts Telegram's answer into words that say what to do.
func telegramResult(status int, header http.Header, body []byte) result {
	if status == http.StatusOK {
		return result{status: "200 OK"}
	}
	var answer struct {
		Description string `json:"description"`
		Parameters  struct {
			RetryAfter int   `json:"retry_after"`
			NewChatID  int64 `json:"migrate_to_chat_id"`
		} `json:"parameters"`
	}
	json.Unmarshal(body, &answer) //nolint:errcheck // the status code alone will do then
	if status == http.StatusTooManyRequests || status >= 500 {
		wait := time.Duration(min(max(answer.Parameters.RetryAfter, 0), int(maxRetryAfter/time.Second))) * time.Second
		return result{status: statusLine(status), retry: true, wait: max(wait, retryAfter(header.Get("Retry-After"), time.Now()))}
	}
	said := strings.ToLower(answer.Description)
	has := func(words string) bool { return strings.Contains(said, words) }
	message := ""
	switch {
	case answer.Parameters.NewChatID != 0:
		message = "The group became a supergroup. Its new chat id is " + strconv.FormatInt(answer.Parameters.NewChatID, 10) + "."
	case status == http.StatusUnauthorized, status == http.StatusNotFound:
		message = "Telegram does not know this bot token. Copy it again from @BotFather."
	case has("chat not found"):
		message = "Chat not found. Check the chat id; a person must have pressed Start in the bot, a group or channel must have it as a member."
	case has("bot was blocked"):
		message = "The bot was blocked by this person."
	case has("can't initiate conversation"):
		message = "The bot may not write first. Open it in Telegram and press Start."
	case has("bot was kicked"), has("bot is not a member"):
		message = "The bot is not in this group or channel. Add it and try again."
	case has("not enough rights"), has("have no rights"), has("need administrator rights"):
		message = "The bot may not write in this chat. Give it the right to send messages."
	case has("user is deactivated"):
		message = "This Telegram account no longer exists."
	case has("group chat was deleted"):
		message = "This group no longer exists."
	case answer.Description != "":
		message = "Telegram refused the message: " + shorten(answer.Description, 200)
	default:
		message = "Telegram answered " + statusLine(status) + "."
	}
	return result{status: message}
}
