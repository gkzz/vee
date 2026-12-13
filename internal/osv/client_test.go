package osv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testClient(t *testing.T, transport transportFunc) *Client {
	t.Helper()
	c := NewClient()
	c.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "api.osv.dev" || r.Header.Get("Authorization") != "" {
			t.Fatalf("unexpected destination or authorization: %s", r.URL)
		}
		if _, ok := r.Context().Deadline(); !ok {
			t.Fatal("request has no deadline")
		}
		return transport(r)
	})
	return c
}

func response(status int, body string) (*http.Response, error) {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}, nil
}

func TestQueryBatchContinuesInInputOrder(t *testing.T) {
	targets := []Target{{"example.org/mod", "v1.0.0"}, {"example.org/mod", "v1.0.1"}, {"example.org/lib", "v1.0.1"}}
	pages := []struct{ request, response string }{
		{`{"queries":[{"package":{"ecosystem":"Go","name":"example.org/mod"},"version":"v1.0.0"},{"package":{"ecosystem":"Go","name":"example.org/mod"},"version":"v1.0.1"},{"package":{"ecosystem":"Go","name":"example.org/lib"},"version":"v1.0.1"}]}`, `{"results":[{},{"vulns":[{"id":"OSV-A"}],"next_page_token":"second"},{"next_page_token":"third"}]}`},
		{`{"queries":[{"package":{"ecosystem":"Go","name":"example.org/mod"},"version":"v1.0.1","page_token":"second"},{"package":{"ecosystem":"Go","name":"example.org/lib"},"version":"v1.0.1","page_token":"third"}]}`, `{"results":[{"vulns":[{"id":"OSV-A"}]},{"next_page_token":"third"}]}`},
	}
	count := 0
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		if count >= len(pages) || r.Method != http.MethodPost || r.URL.String() != BatchEndpoint || r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("unexpected batch request: %s %s", r.Method, r.URL)
		}
		page := pages[count]
		count++
		var got, want any
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(page.request), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("body = %#v, want %#v", got, want)
		}
		return response(http.StatusOK, page.response)
	})
	batch := c.QueryBatch(context.Background(), targets)
	if count != len(pages) || batch.StartedAt.IsZero() || batch.FinishedAt.IsZero() {
		t.Fatalf("sent %d requests, observation = %+v", count, batch)
	}
	before, after, other := batch.Lookups[0], batch.Lookups[1], batch.Lookups[2]
	if before.Target != targets[0] || !before.Complete || before.Err != nil || before.Pages != 1 || len(before.IDs) != 0 {
		t.Fatalf("before = %+v", before)
	}
	if after.Target != targets[1] || !after.Complete || after.Err != nil || after.Pages != 2 || !slices.Equal(after.IDs, []string{"OSV-A", "OSV-A"}) {
		t.Fatalf("after = %+v", after)
	}
	if other.Target != targets[2] || other.Complete || other.Pages != 2 || !errors.Is(other.Err, ErrRepeatedToken) {
		t.Fatalf("other = %+v", other)
	}
}

func TestQueryBatchInvalidResults(t *testing.T) {
	targets := []Target{{"example.org/mod", "v1.0.0"}, {"example.org/mod", "v1.0.1"}}
	for _, tc := range []struct {
		body          string
		firstComplete bool
	}{
		{`{"results":[{}]}`, false},
		{`{"results":null}`, false},
		{`{"results":[{},{}],"results":[{},{}]}`, false},
		{`{"results":[{},{}]}{}`, false},
		{`{"results":[{},null]}`, true},
		{`{"results":[{},{"vulns":null}]}`, true},
		{`{"results":[{},{"vulns":"bad"}]}`, true},
		{`{"results":[{},{"vulns":[{"id":""}]}]}`, true},
		{`{"results":[{},{"vulns":[{"id":42}]}]}`, true},
		{`{"results":[{},{"next_page_token":null}]}`, true},
		{`{"results":[{},{"next_page_token":123}]}`, true},
		{`{"results":[{},{"next_page_token":""}]}`, true},
	} {
		t.Run(tc.body, func(t *testing.T) {
			c := testClient(t, func(*http.Request) (*http.Response, error) {
				return response(http.StatusOK, tc.body)
			})
			got := c.QueryBatch(context.Background(), targets).Lookups
			if got[0].Complete != tc.firstComplete || (!tc.firstComplete && !errors.Is(got[0].Err, ErrInvalidResponse)) ||
				got[1].Complete || len(got[1].IDs) != 0 || !errors.Is(got[1].Err, ErrInvalidResponse) {
				t.Fatalf("lookups = %+v", got)
			}
		})
	}
}

func TestQueryBatchRetainsIDsOnFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		next func() (*http.Response, error)
		want error
	}{
		{"throttled", func() (*http.Response, error) { return response(429, "") }, HTTPStatusError(429)},
		{"malformed", func() (*http.Response, error) { return response(200, `{"results":[null]}`) }, ErrInvalidResponse},
		{"empty token", func() (*http.Response, error) {
			return response(200, `{"results":[{"vulns":[{"id":"OSV-B"}],"next_page_token":""}]}`)
		}, ErrInvalidResponse},
		{"oversized", func() (*http.Response, error) { return response(200, strings.Repeat(" ", maxResponseBytes+1)) }, ErrResponseTooLarge},
		{"transport", func() (*http.Response, error) { return nil, errors.New("dial failed") }, ErrTransport},
	} {
		t.Run(tc.name, func(t *testing.T) {
			count := 0
			c := testClient(t, func(*http.Request) (*http.Response, error) {
				count++
				if count == 1 {
					return response(200, `{"results":[{"vulns":[]},{"vulns":[{"id":"OSV-A"}],"next_page_token":"next"}]}`)
				}
				return tc.next()
			})
			got := c.QueryBatch(context.Background(), []Target{{"example.org/mod", "v1.0.0"}, {"example.org/mod", "v1.0.1"}}).Lookups
			if count != 2 || !got[0].Complete || got[1].Complete || got[1].Pages != 1 ||
				!slices.Equal(got[1].IDs, []string{"OSV-A"}) || !errors.Is(got[1].Err, tc.want) {
				t.Fatalf("sent %d requests, lookups = %+v", count, got)
			}
		})
	}
}

func TestQueryBatchPageLimit(t *testing.T) {
	count := 0
	c := testClient(t, func(*http.Request) (*http.Response, error) {
		count++
		if count > maxBatchPages {
			t.Fatal("request exceeded page limit")
		}
		return response(200, fmt.Sprintf(`{"results":[{"next_page_token":"%d"}]}`, count))
	})
	got := c.QueryBatch(context.Background(), []Target{{"example.org/mod", "v1.0.0"}}).Lookups[0]
	if count != maxBatchPages || got.Pages != maxBatchPages || got.Complete || !errors.Is(got.Err, ErrPageLimit) {
		t.Fatalf("sent %d requests, lookup = %+v", count, got)
	}
}

func TestClientSkipsInvalidOrCanceledRequests(t *testing.T) {
	c := testClient(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected HTTP request")
		return nil, nil
	})
	ctx := context.Background()
	if got := c.QueryBatch(ctx, nil); len(got.Lookups) != 0 {
		t.Fatalf("empty query = %+v", got)
	}
	target := Target{"example.org/mod", "v1.0.0"}
	got := c.QueryBatch(ctx, []Target{target, {"example.org/mod", "latest"}})
	for _, lookup := range got.Lookups {
		if lookup.Complete || !errors.Is(lookup.Err, ErrInvalidTarget) {
			t.Fatalf("invalid batch lookup = %+v", lookup)
		}
	}
	if _, err := c.GetAdvisory(ctx, "../querybatch"); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("invalid advisory ID error = %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	got = c.QueryBatch(canceled, []Target{target})
	if !errors.Is(got.Lookups[0].Err, context.Canceled) {
		t.Fatalf("canceled batch = %+v", got)
	}
}

func TestGetAdvisory(t *testing.T) {
	for _, tc := range []struct {
		body    string
		aliases []string
		want    error
	}{
		{`{"id":"OSV-A","aliases":["OSV-B"],"affected":[{}]}`, []string{"OSV-B"}, nil},
		{`{"id":"OSV-A"}`, nil, nil},
		{`{"id":"OSV-B"}`, nil, ErrInvalidResponse},
		{`{"id":"OSV-A","aliases":null}`, nil, ErrInvalidResponse},
		{`{"id":"OSV-A","aliases":[""]}`, nil, ErrInvalidResponse},
	} {
		t.Run(tc.body, func(t *testing.T) {
			c := testClient(t, func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.URL.String() != "https://api.osv.dev/v1/vulns/OSV-A" {
					t.Fatalf("unexpected detail request: %s %s", r.Method, r.URL)
				}
				return response(200, tc.body)
			})
			got, err := c.GetAdvisory(context.Background(), "OSV-A")
			if !errors.Is(err, tc.want) || (err == nil && (got.ID != "OSV-A" || !slices.Equal(got.Aliases, tc.aliases))) {
				t.Fatalf("advisory = %+v, err = %v", got, err)
			}
		})
	}
}

func TestClientRejectsRedirect(t *testing.T) {
	count := 0
	c := testClient(t, func(*http.Request) (*http.Response, error) {
		count++
		res, _ := response(http.StatusTemporaryRedirect, "")
		res.Header.Set("Location", "https://example.org/other")
		return res, nil
	})
	_, err := c.GetAdvisory(context.Background(), "OSV-A")
	if count != 1 || !errors.Is(err, HTTPStatusError(http.StatusTemporaryRedirect)) {
		t.Fatalf("sent %d requests, error = %v", count, err)
	}
}
