package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/adapter/osv"
	"github.com/gkzz/vee/internal/review"
)

type detailFailureClient struct {
	fakeOnlineOSVClient
	calls   []string
	failure error
}

func (c *detailFailureClient) GetAdvisory(_ context.Context, id string) (osv.Advisory, error) {
	c.calls = append(c.calls, id)
	switch id {
	case "OSV-B":
		return osv.Advisory{}, fmt.Errorf("private transport details: %w", c.failure)
	case "OSV-Z":
		return osv.Advisory{ID: id, Aliases: []string{"OSV-A"}}, nil
	default:
		return osv.Advisory{ID: id}, nil
	}
}

func TestOSVDetailFailures(t *testing.T) {
	testRepository(t)
	t.Setenv("GOPRIVATE", "")
	const service = "module example.org/service\n\nrequire example.org/lib "
	const root = "module example.org/project\n\nrequire example.org/lib "
	stageManifests(t, map[string]string{
		"go.mod":         root + "v1.0.0\n",
		"service/go.mod": service + "v1.0.0\n",
	})
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	stageManifests(t, map[string]string{
		"go.mod":         root + "v1.1.0\n",
		"service/go.mod": service + "v1.1.0\n",
	})
	for _, tc := range []struct {
		reason   string
		err      error
		optional bool
	}{
		{"osv_http_404", osv.HTTPStatusError(404), false},
		{"osv_http_429", osv.HTTPStatusError(429), false},
		{"osv_timeout", context.DeadlineExceeded, false},
		{"osv_canceled", context.Canceled, false},
		{"osv_invalid_response", osv.ErrInvalidResponse, false},
		{"osv_invalid_id", osv.ErrInvalidID, false},
		{"osv_request_failed", errors.New("private response body"), false},
		{"osv_http_429", osv.HTTPStatusError(429), true},
	} {
		t.Run(fmt.Sprintf("%s/optional=%t", tc.reason, tc.optional), func(t *testing.T) {
			before, after := []string{"OSV-A"}, []string{"OSV-B"}
			wantIDs := []string{"OSV-A"}
			wantCalls := []string{"OSV-A", "OSV-B"}
			status, decision, result, reason := 3, "BLOCK", "UNKNOWN", "advisory_identity_unavailable"
			if tc.optional {
				// Z links the unmatched A to a shared identity even though B failed.
				before = []string{"OSV-A", "OSV-B", "OSV-Z"}
				after = []string{"OSV-B", "OSV-Z"}
				wantIDs = append(wantIDs, "OSV-Z")
				wantCalls = append(wantCalls, "OSV-Z")
				status, decision, result, reason = 0, "ALLOW", "PASS", "no_new_advisory"
			}
			for _, format := range []string{"json", "text"} {
				client := &detailFailureClient{failure: tc.err}
				client.idsByTarget = map[osv.Target][]string{
					{Module: "example.org/lib", Version: "v1.0.0"}: before,
					{Module: "example.org/lib", Version: "v1.1.0"}: after,
				}
				args := []string{"review", "--staged", "--allow-osv", "--format", format, "--allow-osv-target", "example.org/lib@v1.0.0", "--allow-osv-target", "example.org/lib@v1.1.0"}
				var out bytes.Buffer
				code := run(t.Context(), args, &out, &out, time.Now(), client)
				if code != status || !slices.Equal(client.calls, wantCalls) || len(client.batches) != 1 || strings.Contains(out.String(), "private ") {
					t.Fatalf("%s: exit %d, calls %v, output %s", format, code, client.calls, out.String())
				}
				if format == "text" {
					if strings.Count(out.String(), `OSV advisory detail "OSV-B" (`+tc.reason+")") != 2 || !strings.HasSuffix(out.String(), decision+"\n") {
						t.Fatal(out.String())
					}
					continue
				}
				// Pin the public JSON keys independently of the production tags.
				var report struct {
					Decision  string            `json:"decision"`
					OnlineOSV *review.OSVReview `json:"online_osv"`
					Changes   []struct {
						review.Change
						Failures []map[string]string `json:"osv_detail_failures"`
					} `json:"changes"`
				}
				if err := json.Unmarshal(out.Bytes(), &report); err != nil {
					t.Fatal(err)
				}
				if report.Decision != decision || len(report.Changes) != 2 || report.OnlineOSV == nil || len(report.OnlineOSV.IdentityEvidence) != len(wantIDs) {
					t.Fatal(out.String())
				}
				for i, record := range report.OnlineOSV.IdentityEvidence {
					if record.ID != wantIDs[i] {
						t.Fatalf("unexpected identity evidence: %+v", record)
					}
				}
				wantFailure := map[string]string{"id": "OSV-B", "reason": tc.reason}
				for _, change := range report.Changes {
					if len(change.Failures) != 1 || !maps.Equal(change.Failures[0], wantFailure) {
						t.Fatalf("detail failures = %+v", change.Failures)
					}
					if change.Result != result || change.Reason != reason || !slices.Equal(change.OSVIdentityIDs, wantIDs) ||
						change.BeforeOSV == nil || change.AfterOSV == nil || change.BeforeOSV.Status != "Complete" || change.AfterOSV.Status != "Complete" ||
						len(change.BeforeFindings) != len(before) || len(change.AfterFindings) != len(after) {
						t.Fatalf("lost comparison evidence: %+v", change)
					}
				}
			}
		})
	}
}
