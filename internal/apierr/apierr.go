// Package apierr defines the stable error codes used across every ferry API
// response, per docs/API.md. Handlers and internal packages return *Error so
// the HTTP layer can map it to {"error":{"code","message"}} without ever
// leaking host paths or internal detail.
package apierr

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// Code is one of the stable API error codes.
type Code string

const (
	BadRequest       Code = "bad_request"
	Unauthorized     Code = "unauthorized"
	TotpRequired     Code = "totp_required"
	Forbidden        Code = "forbidden"
	CSRF             Code = "csrf"
	NotFound         Code = "not_found"
	Conflict         Code = "conflict"
	Exists           Code = "exists"
	Stale            Code = "stale"
	TooLarge         Code = "too_large"
	RateLimited      Code = "rate_limited"
	Unsupported      Code = "unsupported"
	PermissionDenied Code = "permission_denied"
	OutsideRoot      Code = "outside_root"
	NotADirectory    Code = "not_a_directory"
	IsADirectory     Code = "is_a_directory"
	NotEmpty         Code = "not_empty"
	Binary           Code = "binary"
	Disabled         Code = "disabled"
	Internal         Code = "internal"
)

// HTTPStatus returns the status code documented for c.
func (c Code) HTTPStatus() int {
	switch c {
	case BadRequest, NotADirectory, IsADirectory:
		return 400
	case Unauthorized, TotpRequired:
		return 401
	case Forbidden, CSRF, PermissionDenied, OutsideRoot, Disabled:
		return 403
	case NotFound:
		return 404
	case Conflict, Exists, Stale, NotEmpty:
		return 409
	case TooLarge:
		return 413
	case Unsupported, Binary:
		return 415
	case RateLimited:
		return 429
	default:
		return 500
	}
}

// Error is the structured API error. Extra carries additional JSON fields
// (e.g. "conflicts", "current_etag", "offset") merged into the error object.
type Error struct {
	Code    Code
	Message string
	Extra   map[string]any
	cause   error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.cause }

// New builds a plain API error.
func New(code Code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Newf builds a plain API error with a formatted message.
func Newf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Wrap attaches an API code/message to an underlying error for logging.
func Wrap(code Code, message string, cause error) *Error {
	return &Error{Code: code, Message: message, cause: cause}
}

// WithExtra returns a copy of e with additional JSON fields.
func (e *Error) WithExtra(extra map[string]any) *Error {
	n := *e
	n.Extra = extra
	return &n
}

// As extracts an *Error from err, if present.
func As(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// FromOSError maps a filesystem error to the stable API code documented in
// API.md. procUser names the ferry process user for permission_denied
// messages so operators understand why the OS refused the call.
func FromOSError(err error, procUser string) *Error {
	if err == nil {
		return nil
	}
	if e, ok := As(err); ok {
		return e
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Wrap(NotFound, "no such file or directory", err)
	case errors.Is(err, fs.ErrExist):
		return Wrap(Exists, "already exists", err)
	case errors.Is(err, os.ErrPermission), errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return Wrap(PermissionDenied, fmt.Sprintf("the ferry process (running as %s) does not have permission to do this", procUser), err)
	case errors.Is(err, syscall.ENOTEMPTY):
		return Wrap(NotEmpty, "directory not empty", err)
	case errors.Is(err, syscall.ENOTDIR):
		return Wrap(NotADirectory, "not a directory", err)
	case errors.Is(err, syscall.EISDIR):
		return Wrap(IsADirectory, "is a directory", err)
	case errors.Is(err, syscall.ENAMETOOLONG):
		return Wrap(BadRequest, "path too long", err)
	}
	if isRootEscape(err) {
		return Wrap(OutsideRoot, "path escapes the sandboxed root", err)
	}
	return Wrap(Internal, "internal error", err)
}

// isRootEscape detects the errors os.Root returns when a resolved path would
// leave the root (symlink pointing outside, ".." escape caught at the
// syscall level, etc). os.Root does not export a sentinel for this, so we
// match on the message produced by the standard library implementation.
func isRootEscape(err error) bool {
	msg := err.Error()
	return containsAny(msg, []string{
		"escapes from parent",
		"path escapes",
		"outside root",
		"EXDEV",
	})
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if len(s) >= len(sub) && indexOf(s, sub) >= 0 {
			return true
		}
	}
	return false
}

func indexOf(s, sub string) int {
	n, m := len(s), len(sub)
	if m == 0 {
		return 0
	}
	for i := 0; i+m <= n; i++ {
		if s[i:i+m] == sub {
			return i
		}
	}
	return -1
}
