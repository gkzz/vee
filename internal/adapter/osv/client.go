// Package osv collects exact Go module observations from the public OSV API.
//
// See docs/specs/internal/adapter/osv/README.md for the package specification.
package osv

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	APIVersion    = "v1"
	apiBase       = "https://api.osv.dev/" + APIVersion
	BatchEndpoint = apiBase + "/querybatch"
)

var (
	ErrInvalidTarget    = errors.New("invalid OSV Go module target")
	ErrInvalidID        = errors.New("invalid OSV advisory ID")
	ErrInvalidResponse  = errors.New("invalid OSV response")
	ErrResponseTooLarge = errors.New("OSV response exceeds size limit")
	ErrTransport        = errors.New("OSV request failed")
	ErrRepeatedToken    = errors.New("OSV continuation token repeated")
	ErrBatchLimit       = errors.New("OSV batch exceeds query limit")
	ErrPageLimit        = errors.New("OSV batch reached page limit")
)

// Client is safe for concurrent use. Construct it with NewClient.
type Client struct {
	http *http.Client
}

// NewClient prepares an anonymous client without network access.
func NewClient() *Client {
	return &Client{http: &http.Client{
		Transport: &http.Transport{
			MaxResponseHeaderBytes: 64 << 10,
			IdleConnTimeout:        30 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

// Target identifies an exact Go module version.
type Target struct {
	Module  string `json:"module"`
	Version string `json:"version"`
}

// Lookup holds the validated pages for one target in the initial batch.
type Lookup struct {
	Target   Target
	IDs      []string
	Pages    int
	Complete bool
	Err      error
}

// Batch keeps results in the caller's input order.
type Batch struct {
	StartedAt  time.Time
	FinishedAt time.Time
	Lookups    []Lookup
}

// Advisory contains the returned ID and aliases used for identity comparison.
type Advisory struct {
	ID      string
	Aliases []string
}

// GetAdvisory retrieves identity evidence for a preauthorized advisory ID.
func (c *Client) GetAdvisory(ctx context.Context, id string) (Advisory, error) {
	if id == "" || id == "." || id == ".." || url.PathEscape(id) != id {
		return Advisory{}, ErrInvalidID
	}
	body, err := c.request(ctx, http.MethodGet, apiBase+"/vulns/"+id, nil)
	if err != nil {
		return Advisory{}, err
	}
	return parseAdvisory(body, id)
}

const maxResponseBytes = 4 << 20

// HTTPStatusError records a non-200 response status from OSV.
type HTTPStatusError int

func (e HTTPStatusError) Error() string { return "OSV returned HTTP " + strconv.Itoa(int(e)) }
