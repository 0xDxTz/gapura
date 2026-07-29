// Package web embeds the panel's static frontend so the panel binary ships
// as one file with no separate build step or asset directory to deploy.
package web

import "embed"

//go:embed static
var FS embed.FS
