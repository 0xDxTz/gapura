// Package httpx has the small HTTP vocabulary every panel handler shares.
// Handlers have the form func(w, r) error and are wrapped by Handle.
package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

// Error is an error the client may see.
type Error struct {
	Status int
	Body   api.Error
}

func (e *Error) Error() string { return e.Body.Code + ": " + e.Body.Message }

func newErr(status int, code, format string, a ...any) *Error {
	return &Error{status, api.Error{Code: code, Message: fmt.Sprintf(format, a...)}}
}

func Unauthorized() *Error                { return newErr(401, "unauthorized", "Sign in to continue.") }
func Forbidden(f string, a ...any) *Error { return newErr(403, "forbidden", f, a...) }
func NotFound(what string) *Error         { return newErr(404, "not_found", "%s not found.", what) }
func Conflict(f string, a ...any) *Error  { return newErr(409, "conflict", f, a...) }
func NodeOffline(name string) *Error {
	return newErr(503, "node_offline", "Node %q is not connected.", name)
}
func QuotaExceeded(f string, a ...any) *Error { return newErr(403, "quota_exceeded", f, a...) }
func RateLimited() *Error {
	return newErr(429, "rate_limited", "Too many attempts. Wait a minute and try again.")
}

// Invalid reports bad input; fields maps a JSON field name to its problem.
func Invalid(message string, fields map[string]string) *Error {
	return &Error{400, api.Error{Code: "invalid", Message: message, Fields: fields}}
}

type HandlerFunc func(http.ResponseWriter, *http.Request) error

// Handle turns returned errors into JSON. Unknown errors are logged and hidden.
func Handle(h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			Fail(w, r, err)
		}
	}
}

func Fail(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	switch {
	case errors.As(err, &e):
	case errors.Is(err, store.ErrNotFound):
		e = NotFound("Resource")
	case errors.Is(err, context.Canceled):
		return // client went away
	default:
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		e = newErr(500, "internal", "Something went wrong on the panel. The log has details.")
	}
	JSON(w, e.Status, e.Body) //nolint:errcheck // nothing left to tell the client
}

func JSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(v)
}

func OK(w http.ResponseWriter, v any) error { return JSON(w, http.StatusOK, v) }

func NoContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Decode reads a JSON body of at most 1 MiB and rejects unknown fields.
func Decode(r *http.Request, v any) error {
	// Read to the end: only then does the server watch for a client that leaves.
	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err != nil {
		return Invalid("The request body could not be read: "+err.Error(), nil)
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if err = d.Decode(v); err == nil && d.More() {
		err = errors.New("something follows the JSON value")
	}
	if err != nil {
		return Invalid("The request body is not valid: "+err.Error(), nil)
	}
	return nil
}
