// Package github makes bounded requests to the public GitHub REST API.
//
// See docs/specs/internal/adapter/github/README.md for the package specification.
package github

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"
)

const (
	apiHost          = "api.github.com"
	apiVersion       = "2026-03-10"
	lookupTimeout    = 10 * time.Second
	maxResponseBytes = 1 << 20
)

type AuthMode uint8

const (
	Anonymous AuthMode = iota + 1
	Authenticated
)

// Client is safe for concurrent use and must not be copied.
type Client struct {
	http     *http.Client
	mode     AuthMode
	worktree string

	authLock   chan struct{}
	credential atomic.Pointer[cachedCredential]
}

// NewClient prepares a client without network access or credential lookup.
// Authenticated mode uses the caller's trusted PATH. When reviewing a worktree,
// pass its absolute root to exclude it from executable search. The caller
// separately authorizes each public repository lookup.
func NewClient(mode AuthMode, worktree string) *Client {
	protocols := new(http.Protocols)
	// HTTP/2 debug logging can include Authorization values.
	protocols.SetHTTP1(true)
	return &Client{
		http: &http.Client{
			Transport: &http.Transport{
				Protocols:              protocols,
				MaxResponseHeaderBytes: 64 << 10,
				IdleConnTimeout:        30 * time.Second,
				// Go can retry idempotent GETs on reused connections. Keep the
				// anonymous Releases request budget independent of that behavior.
				DisableKeepAlives: mode == Anonymous,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		mode:     mode,
		worktree: worktree,
		authLock: make(chan struct{}, 1),
	}
}

func (c *Client) get(ctx context.Context, path string) ([]byte, error) {
	body, _, err := c.getResponse(ctx, path, nil)
	return body, err
}

func (c *Client) getResponse(ctx context.Context, path string, query url.Values) ([]byte, http.Header, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()

	endpoint := url.URL{Scheme: "https", Host: apiHost, Path: path, RawQuery: query.Encode()}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, nil, ErrTransport
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "vee")
	var usedCredential *cachedCredential
	switch c.mode {
	case Authenticated:
		usedCredential, err = c.credentials(ctx)
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("Authorization", "Bearer "+usedCredential.token)
	case Anonymous:
	default:
		return nil, nil, ErrAuthMode
	}
	if ctx.Err() != nil {
		return nil, nil, operationError(ctx.Err(), ErrTransport)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return nil, nil, operationError(err, ErrTransport)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized && usedCredential != nil {
		// Another request may already have replaced the rejected credential.
		c.credential.CompareAndSwap(usedCredential, nil)
	}

	// Only a 403 may require body inspection to distinguish quota from denial.
	if res.StatusCode != http.StatusOK && (res.StatusCode != http.StatusForbidden || rateLimitHeaders(res)) {
		return nil, nil, responseError(res, nil)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil {
		return nil, nil, operationError(err, ErrTransport)
	}
	if len(body) > maxResponseBytes {
		return nil, nil, ErrResponseTooLarge
	}
	if res.StatusCode != http.StatusOK {
		return nil, nil, responseError(res, body)
	}
	return body, res.Header.Clone(), nil
}
