package httpx

import (
	"net/http"
	"strings"
)

// BaseURL is the panel's address for links that leave it, without a slash at
// the end: the configured one, or else the one this request came in on.
func BaseURL(r *http.Request, configured string) string {
	if configured != "" {
		return strings.TrimRight(configured, "/")
	}
	if IsHTTPS(r) {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}
