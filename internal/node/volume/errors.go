package volume

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"syscall"

	"github.com/0xDxTz/gapura/internal/api"
)

// Error is an error the user may see, in the shape of the node HTTP API.
type Error struct {
	Status int
	Body   api.Error
	cause  error
}

func (e *Error) Error() string { return e.Body.Message }
func (e *Error) Unwrap() error { return e.cause }

func newErr(status int, code string, cause error, format string, a ...any) *Error {
	return &Error{status, api.Error{Code: code, Message: fmt.Sprintf(format, a...)}, cause}
}

func Invalid(format string, a ...any) *Error { return newErr(400, "invalid", nil, format, a...) }
func NotFound(format string, a ...any) *Error {
	return newErr(404, "not_found", fs.ErrNotExist, format, a...)
}
func Conflict(format string, a ...any) *Error {
	return newErr(409, "conflict", fs.ErrExist, format, a...)
}

var (
	// ErrNotRegular is returned instead of opening a FIFO, socket or device,
	// which could block forever or have side effects.
	ErrNotRegular = errors.New("not a regular file")
	ErrTooDeep    = errors.New("folders are nested too deep")

	errLimit    = newErr(403, "quota_exceeded", syscall.EDQUOT, "This would exceed the server's disk limit. Delete some files or raise the limit.")
	errDiskFull = newErr(507, "quota_exceeded", syscall.ENOSPC, "The node's disk is almost full. Free some space on the node first.")
)

// Escapes reports whether os.Root refused err's path because it leads out of
// the volume. The os package does not export that error.
func Escapes(err error) bool {
	return err != nil && strings.HasSuffix(err.Error(), "path escapes from parent")
}

// Explain turns a file system error about name (relative to the volume, may be
// empty) into one a person can act on.
func Explain(name string, err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	p := "This path"
	if name != "" {
		p = Display(name)
	}
	is := func(targets ...error) bool {
		for _, t := range targets {
			if errors.Is(err, t) {
				return true
			}
		}
		return false
	}
	if e := explainOS(p, err); e != nil {
		return e
	}
	switch {
	case is(ErrNotFound):
		return newErr(404, "not_found", err, "This server does not exist on the node.")
	case is(fs.ErrNotExist):
		return newErr(404, "not_found", err, "%s does not exist.", p)
	case is(syscall.ENOTEMPTY):
		return newErr(409, "conflict", err, "%s is not empty.", p)
	case is(fs.ErrExist):
		return newErr(409, "conflict", err, "%s already exists.", p)
	case is(fs.ErrPermission):
		return newErr(403, "forbidden", err, "The node is not permitted to access %s.", p)
	case Escapes(err):
		return newErr(400, "invalid", err, "%s leads outside the server's directory.", p)
	case is(ErrNotRegular, syscall.ENXIO):
		return newErr(400, "invalid", ErrNotRegular, "%s is not a regular file.", p)
	case is(ErrTooDeep):
		return newErr(400, "invalid", err, "Folders are nested more than %d levels deep.", MaxDepth)
	case is(syscall.EISDIR):
		return newErr(400, "invalid", err, "%s is a folder.", p)
	case is(syscall.ENOTDIR):
		return newErr(400, "invalid", err, "%s is not a folder, or lies inside something that is not one.", p)
	case is(syscall.ELOOP):
		return newErr(400, "invalid", err, "%s is a link that never ends.", p)
	case is(syscall.ENAMETOOLONG):
		return newErr(400, "invalid", err, "This name is too long.")
	case is(syscall.EDQUOT):
		return errLimit
	case is(syscall.ENOSPC):
		return errDiskFull
	}
	return newErr(500, "internal", err, "Something went wrong on the node. Its log has details.")
}

// Handle turns the error of h into a JSON response.
func Handle(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := h(w, r)
		if err == nil || errors.Is(err, context.Canceled) {
			return // done, or nobody is listening any more
		}
		e := Explain("", err)
		if e.Status == 500 {
			slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", errors.Unwrap(e))
		}
		JSON(w, e.Status, e.Body)
	}
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck // nothing left to tell the client
}

// Decode reads a JSON body. The largest one lists the 10,000 addresses of an upload.
func Decode(w http.ResponseWriter, r *http.Request, v any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(v); err != nil {
		return Invalid("The request body is not valid: %v", err)
	}
	return nil
}
