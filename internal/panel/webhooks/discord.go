package webhooks

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/dustin/go-humanize"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/brand"
)

type discordPayload struct {
	Embeds          []discordEmbed `json:"embeds"`
	AllowedMentions struct {
		Parse []string `json:"parse"`
	} `json:"allowed_mentions"`
}

type discordEmbed struct {
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Color       int            `json:"color"`
	Fields      []discordField `json:"fields,omitempty"`
	Footer      discordFooter  `json:"footer"`
	Timestamp   time.Time      `json:"timestamp"`
}

type discordField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type discordFooter struct {
	Text string `json:"text"`
}

// The dark theme's --gold, --ok and --bad, see docs/design.md.
const (
	colorNeutral = 0xdcb25a
	colorGood    = 0x5fc58c
	colorBad     = 0xee7566
)

// summary is what a chat message says about an entry, in plain text. Ids and
// the person's address are left out: they are noise in a chat, and the chat may
// have many readers.
type summary struct {
	title  string
	server string
	actor  string // "" = the system
	fields []field
}

type field struct{ name, value string }

func summarize(a api.Activity) summary {
	s := summary{title: sentence(a.Event), server: a.ServerName}
	if a.ActorName != "system" {
		s.actor = a.ActorName
	}
	for _, k := range slices.Sorted(maps.Keys(a.Data)) {
		if strings.HasSuffix(k, "_id") {
			continue
		}
		name, v := k, fieldText(a.Data[k])
		if n, ok := a.Data[k].(int64); ok && strings.HasSuffix(k, "_bytes") && n >= 0 {
			name, v = strings.TrimSuffix(k, "_bytes"), humanize.IBytes(uint64(n))
		}
		if v == "" {
			continue // Discord refuses empty values
		}
		if len(s.fields) == 8 {
			break
		}
		s.fields = append(s.fields, field{sentence(name), v})
	}
	return s
}

func discordMessage(a api.Activity) discordPayload {
	s := summarize(a)
	e := discordEmbed{Title: s.title, Color: eventColor(a.Event), Footer: discordFooter{brand.Name}, Timestamp: a.At}
	if s.server != "" {
		e.Description = "**" + escape(s.server, 200) + "**"
	}
	if s.actor != "" {
		e.Description = strings.TrimSpace(e.Description + " by " + escape(s.actor, 200))
	}
	for _, f := range s.fields {
		e.Fields = append(e.Fields, discordField{f.name, escape(f.value, 400), len(f.value) <= 40})
	}
	p := discordPayload{Embeds: []discordEmbed{e}}
	p.AllowedMentions.Parse = []string{} // names cannot ping anyone
	return p
}

func eventColor(event string) int {
	switch {
	case strings.HasSuffix(event, "failed"), strings.HasSuffix(event, "crash"), strings.HasSuffix(event, ".offline"),
		strings.HasSuffix(event, ".delete"), strings.HasSuffix(event, ".suspend"):
		return colorBad
	case strings.HasSuffix(event, "done"), strings.HasSuffix(event, ".online"):
		return colorGood
	}
	return colorNeutral
}

// sentence turns "server.install_failed" into "Server install failed".
func sentence(s string) string {
	s = strings.NewReplacer(".", " ", "_", " ").Replace(s)
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func fieldText(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case []string:
		return strings.Join(v, ", ")
	case bool:
		if v {
			return "yes"
		}
		return "no"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

var markdown = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "~", `\~`, "`", "\\`", "|", `\|`, "<", `\<`, ">", `\>`, "[", `\[`, "]", `\]`, "#", `\#`)

// escape shortens s to max characters and makes its Markdown harmless.
func escape(s string, max int) string { return markdown.Replace(shorten(s, max)) }

func shorten(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}
