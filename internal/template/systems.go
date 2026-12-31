package template

import (
	"fmt"
	"slices"
	"strings"

	"github.com/0xDxTz/gapura/internal/platform"
)

// On returns the systems the game's server runs on, as named by package platform.
func (t Template) On() []string {
	if len(t.Systems) == 0 {
		return []string{platform.Linux}
	}
	return t.Systems
}

// RunsOn tells whether a node with this system can run it. A node that does not
// name its system is from before others than Linux were possible.
func (t Template) RunsOn(system string) bool {
	if system == "" {
		system = platform.Linux
	}
	return slices.Contains(t.On(), system)
}

// WhyNot explains to a person why RunsOn is false.
func (t Template) WhyNot(system string) string {
	var titles []string
	for _, s := range t.On() {
		titles = append(titles, platform.Title(s))
	}
	return fmt.Sprintf("%s has no server for %s here, only for %s.", t.Name, platform.Title(system), strings.Join(titles, " and "))
}
