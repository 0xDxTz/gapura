// Package templates embeds the built-in game catalog.
package templates

import "embed"

//go:embed *.yaml
var FS embed.FS
