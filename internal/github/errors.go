package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var (
	ErrAuthMode         = errors.New("select anonymous or authenticated GitHub access")
	ErrAuthentication   = errors.New("GitHub authentication failed")
	ErrGHExecutable     = errors.New("GitHub authentication requires a trusted absolute path to gh")
	ErrTimeout          = errors.New("GitHub lookup timed out")
	ErrRateLimit        = errors.New("GitHub API rate limited the lookup")
	ErrTransport        = errors.New("GitHub API transport failed")
	ErrResponseTooLarge = errors.New("GitHub API response exceeds the size limit")
	ErrInvalidResponse  = errors.New("invalid GitHub repository response")
	ErrNotPublic        = errors.New("GitHub repository visibility is not confirmed public")
)

// HTTPError reports a status without exposing upstream headers or text.
type HTTPError struct {
	StatusCode int
	kind       error
}

func (e *HTTPError) Error() string {
	if e.kind != nil {
		return fmt.Sprintf("%s (HTTP %d)", e.kind, e.StatusCode)
	}
	return fmt.Sprintf("GitHub API returned HTTP %d", e.StatusCode)
}

func (e *HTTPError) Unwrap() error { return e.kind }

func responseError(res *http.Response, body []byte) error {
	var kind error
	switch res.StatusCode {
	case http.StatusUnauthorized:
		kind = ErrAuthentication
	case http.StatusTooManyRequests:
		kind = ErrRateLimit
	case http.StatusForbidden:
		var detail struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &detail)
		if rateLimitHeaders(res) || strings.Contains(strings.ToLower(detail.Message), "secondary rate limit") {
			kind = ErrRateLimit
		}
	}
	return &HTTPError{StatusCode: res.StatusCode, kind: kind}
}

func rateLimitHeaders(res *http.Response) bool {
	return res.Header.Get("X-RateLimit-Remaining") == "0" || res.Header.Get("Retry-After") != ""
}

func operationError(err, fallback error) error {
	var timeout interface{ Timeout() bool }
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return ErrTimeout
	default:
		return fallback
	}
}
