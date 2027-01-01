package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/0xDxTz/gapura/internal/template"
)

// Template says what a server was made from. Only a template that comes with
// Gapura is called by its name; others are named by whoever wrote them.
type Template struct {
	id       string // "" = not one of ours
	version  int
	now      int
	modified bool
}

// Compare looks at the template a server keeps next to the one in the catalog.
// known is nil when there is none of this id.
func Compare(own template.Template, known *template.Template) Template {
	if known == nil {
		return Template{}
	}
	// How a game treats its ports is always taken from the catalog.
	a, err := json.Marshal(working(own.WithPortsOf(*known)))
	b, err2 := json.Marshal(working(*known))
	return Template{id: known.ID, version: own.Version, now: known.Version, modified: err != nil || err2 != nil || !bytes.Equal(a, b)}
}

// working leaves only what installs, runs and watches the game. Named one by one,
// so that texts, and whatever else a template will say about itself one day, do
// not make every older server look changed. TestEveryFieldOfATemplateIsSorted
// fails when a new field is in neither group.
func working(t template.Template) template.Template {
	out := template.Template{Systems: t.On(), Runtime: t.Runtime, Install: t.Install, Start: t.Start, TTY: t.TTY, Stop: t.Stop, Ready: t.Ready,
		Query: t.Query, Addons: t.Addons, Variables: []template.Variable{}, Ports: append([]template.Port{}, t.Ports...), Files: append([]template.ConfigFile{}, t.Files...)}
	if len(t.Env) > 0 {
		out.Env = t.Env
	}
	for _, v := range t.Variables {
		v.Name, v.Description, v.Labels = "", "", nil
		out.Variables = append(out.Variables, v)
	}
	return out
}

func (t Template) String() string {
	switch {
	case t.id == "":
		return "custom"
	case !t.modified:
		return t.id + ", built-in"
	case t.version != t.now:
		return fmt.Sprintf("%s, built-in, made from version %d, now %d", t.id, t.version, t.now)
	}
	return t.id + ", built-in, changed"
}

// Settings are the variables that are not as the template has them. Never their
// values.
type Settings struct {
	names  []string
	others int
	start  bool
}

// Changed compares the settings of a server with the defaults of its template.
// Names are only kept when the catalog has them, too. Without secrets the
// caller may not know whether one is set, so they do not count at all.
func Changed(own template.Template, known *template.Template, values map[string]string, start string, secrets bool) *Settings {
	s := &Settings{start: strings.TrimSpace(start) != "" && start != own.Start}
	for _, v := range own.Variables {
		if value, ok := values[v.Key]; !ok || value == v.Default || v.Type == "secret" && !secrets {
			continue
		}
		if known != nil && slices.ContainsFunc(known.Variables, func(k template.Variable) bool { return k.Key == v.Key }) {
			s.names = append(s.names, v.Key)
		} else {
			s.others++
		}
	}
	slices.Sort(s.names)
	return s
}

func (s *Settings) String() string {
	switch {
	case s == nil:
		return hidden
	case s.others == 0:
		return list(s.names)
	case len(s.names) == 0:
		return fmt.Sprintf("%d of a custom template", s.others)
	}
	return fmt.Sprintf("%s, and %d of a custom template", list(s.names), s.others)
}

func (s *Settings) startText() string {
	switch {
	case s == nil:
		return hidden
	case s.start:
		return "changed"
	}
	return "unchanged"
}
