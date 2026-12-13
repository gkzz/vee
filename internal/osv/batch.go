package osv

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"golang.org/x/mod/module"
)

const (
	// MaxBatchQueries is the upstream query limit for a single OSV request.
	MaxBatchQueries = 1000
	maxBatchPages   = 10
	batchTimeout    = 30 * time.Second
)

type goPackage struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
}

type batchQuery struct {
	Package   goPackage `json:"package"`
	Version   string    `json:"version"`
	PageToken string    `json:"page_token,omitempty"`
}

type pendingQuery struct {
	index int
	token string
	seen  map[string]struct{}
}

// QueryBatch collects observations for preauthorized public module coordinates.
// The caller approves the destination and every target, and excludes private modules.
func (c *Client) QueryBatch(ctx context.Context, targets []Target) Batch {
	batch := Batch{Lookups: make([]Lookup, len(targets))}
	if len(targets) > MaxBatchQueries {
		for i, target := range targets {
			batch.Lookups[i] = Lookup{Target: target, Err: ErrBatchLimit}
		}
		return batch
	}
	pending := make([]pendingQuery, len(targets))
	valid := true
	for i, target := range targets {
		batch.Lookups[i].Target = target
		pending[i].index = i
		if module.Check(target.Module, target.Version) != nil || module.CanonicalVersion(target.Version) != target.Version {
			valid = false
		}
	}
	if !valid {
		failPending(batch.Lookups, pending, ErrInvalidTarget)
		return batch
	}
	if len(pending) == 0 {
		return batch
	}

	ctx, cancel := context.WithTimeout(ctx, batchTimeout)
	defer cancel()
	batch.StartedAt = time.Now().UTC()
	c.collect(ctx, batch.Lookups, pending)
	batch.FinishedAt = time.Now().UTC()
	return batch
}

func (c *Client) collect(ctx context.Context, lookups []Lookup, pending []pendingQuery) {
	for page := 0; page < maxBatchPages && len(pending) > 0; page++ {
		slots, err := c.queryPage(ctx, lookups, pending)
		if err != nil {
			failPending(lookups, pending, err)
			return
		}
		next := make([]pendingQuery, 0, len(pending))
		for i, query := range pending {
			lookup := &lookups[query.index]
			ids, token, err := parsePage(slots[i])
			if err != nil {
				lookup.Err = err
				continue
			}
			lookup.Pages++
			lookup.IDs = append(lookup.IDs, ids...)
			if token == "" {
				lookup.Complete = true
				continue
			}
			if _, repeated := query.seen[token]; repeated {
				lookup.Err = ErrRepeatedToken
				continue
			}
			if query.seen == nil {
				query.seen = make(map[string]struct{})
			}
			query.seen[token] = struct{}{}
			query.token = token
			next = append(next, query)
		}
		pending = next
	}
	failPending(lookups, pending, ErrPageLimit)
}

func (c *Client) queryPage(ctx context.Context, lookups []Lookup, pending []pendingQuery) ([]json.RawMessage, error) {
	payload := struct {
		Queries []batchQuery `json:"queries"`
	}{Queries: make([]batchQuery, len(pending))}
	for i, query := range pending {
		target := lookups[query.index].Target
		payload.Queries[i] = batchQuery{
			Package:   goPackage{Ecosystem: "Go", Name: target.Module},
			Version:   target.Version,
			PageToken: query.token,
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	response, err := c.request(ctx, http.MethodPost, BatchEndpoint, body)
	if err != nil {
		return nil, err
	}
	return parseBatch(response, len(pending))
}

func failPending(lookups []Lookup, pending []pendingQuery, err error) {
	for _, query := range pending {
		lookups[query.index].Err = err
	}
}
