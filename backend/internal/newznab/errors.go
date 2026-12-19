// @file errors.go
// @description The errors an indexer can give us and the questions callers ask of them (bad key? rate limited? API off?).
// Indexers signal the same thing in different ways: a newznab `<error code>` document (often with HTTP 200), a bare HTTP
// status, or only a sentence ("Request limit reached"), so the predicates look at all three.
// Used by: internal/newznab; callers that decide whether to retry, back off or disable an indexer.
package newznab

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

var (
	// ErrNotAPI means the URL answered, but not with the newznab API (a login page, a Cloudflare page, a JSON error).
	ErrNotAPI = errors.New("the indexer answered with a web page, not the API; check the URL")
	// ErrNotNZB means a download link returned something other than an NZB document.
	ErrNotNZB = errors.New("the download is not an NZB")
	// ErrTooLarge means the response passed its size cap and was not read further.
	ErrTooLarge = errors.New("the response is too large")
)

// Error is a newznab `<error code="..." description="..."/>` answer.
type Error struct {
	Code        int
	Description string
}

func (e *Error) Error() string {
	if e.Description == "" {
		return fmt.Sprintf("newznab error %d", e.Code)
	}
	return fmt.Sprintf("newznab error %d: %s", e.Code, e.Description)
}

// StatusError is an HTTP failure that did not carry a newznab error document.
type StatusError struct {
	StatusCode int
	// RetryAfter is the parsed Retry-After header (seconds form), zero when absent.
	RetryAfter time.Duration
	// Body is a short, redacted text excerpt, empty when the body was HTML or binary.
	Body string
}

func (e *StatusError) Error() string {
	msg := fmt.Sprintf("the indexer answered HTTP %d %s", e.StatusCode, http.StatusText(e.StatusCode))
	if e.Body != "" {
		msg += ": " + e.Body
	}
	return msg
}

// IsAuth reports a refused key or account: newznab codes 100 (bad credentials), 101 (suspended), 102 (no permission),
// or HTTP 401/403 without a newznab document.
func IsAuth(err error) bool {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code >= 100 && e.Code <= 102
	}
	if e, ok := errors.AsType[*StatusError](err); ok {
		return e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden
	}
	return false
}

// IsLimit reports an API or download quota hit: HTTP 429, newznab 500 (request limit) or 501 (download limit), or a
// message that says so, because several indexers use other codes (or none) for it.
func IsLimit(err error) bool {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code == 500 || e.Code == 501 || e.Code == 429 || mentionsLimit(e.Description)
	}
	if e, ok := errors.AsType[*StatusError](err); ok {
		return e.StatusCode == http.StatusTooManyRequests || mentionsLimit(e.Body)
	}
	return false
}

// IsDisabled reports newznab 910: the indexer has switched its API off (for everyone, or for this account).
func IsDisabled(err error) bool {
	e, ok := errors.AsType[*Error](err)
	return ok && e.Code == 910
}

func mentionsLimit(s string) bool {
	s = strings.ToLower(s)
	for _, w := range []string{"limit reached", "request limit", "download limit", "api limit", "grab limit", "too many requests", "rate limit"} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// wrapped carries a message that is safe to show (already redacted) over the error it came from, so errors.Is and
// errors.As still see the cause (context.DeadlineExceeded, ErrNotAPI...).
type wrapped struct {
	msg string
	err error
}

func (w *wrapped) Error() string { return w.msg }
func (w *wrapped) Unwrap() error { return w.err }
