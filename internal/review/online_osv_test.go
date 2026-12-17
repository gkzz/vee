package review

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/adapter/osv"
	"github.com/gkzz/vee/internal/staged"
)

type osvBatchFunc func(context.Context, []osv.Target) osv.Batch

func (f osvBatchFunc) QueryBatch(ctx context.Context, targets []osv.Target) osv.Batch {
	return f(ctx, targets)
}

func (f osvBatchFunc) GetAdvisory(context.Context, string) (osv.Advisory, error) {
	return osv.Advisory{}, errors.New("unexpected advisory detail request")
}

type osvIdentityFixture struct {
	osvBatchFunc
	detailCalls []string
}

func (f *osvIdentityFixture) GetAdvisory(_ context.Context, id string) (osv.Advisory, error) {
	f.detailCalls = append(f.detailCalls, id)
	switch id {
	case "GO-2026-0001":
		return osv.Advisory{ID: id, Aliases: []string{"GHSA-1111-2222-3333"}}, nil
	case "GHSA-1111-2222-3333":
		return osv.Advisory{ID: id}, nil
	default:
		return osv.Advisory{}, errors.New("unexpected advisory ID")
	}
}

func TestOnlineOSVJSONPreservesOneWayAliasEvidence(t *testing.T) {
	before := osv.Target{Module: "example.org/mod", Version: "v1.0.0"}
	after := osv.Target{Module: before.Module, Version: "v1.0.1"}
	client := &osvIdentityFixture{osvBatchFunc: func(_ context.Context, targets []osv.Target) osv.Batch {
		lookups := make([]osv.Lookup, len(targets))
		for i, target := range targets {
			id := "GO-2026-0001"
			if target == after {
				id = "GHSA-1111-2222-3333"
			}
			lookups[i] = osv.Lookup{Target: target, IDs: []string{id}, Complete: true, Pages: 1}
		}
		return osv.Batch{Lookups: lookups}
	}}
	result := Report{Changes: []Change{
		{Path: "go.mod", Module: before.Module, Before: before.Version, After: after.Version},
		{Path: "sub/go.mod", Module: before.Module, Before: before.Version, After: after.Version},
	}}
	evaluateOnlineOSV(context.Background(), &result, OnlineOptions{
		Client: client, Allowed: map[osv.Target]struct{}{before: {}, after: {}},
	})
	var output bytes.Buffer
	if err := Print(&output, "json", result); err != nil {
		t.Fatal(err)
	}
	var report struct {
		OnlineOSV struct {
			IdentityEvidence []struct {
				ID         string    `json:"id"`
				Aliases    []string  `json:"aliases"`
				ObservedAt time.Time `json:"observed_at"`
			} `json:"identity_evidence"`
		} `json:"online_osv"`
		Changes []struct {
			Result      string   `json:"result"`
			IdentityIDs []string `json:"osv_identity_ids"`
		} `json:"changes"`
	}
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	evidence := report.OnlineOSV.IdentityEvidence
	if len(evidence) != 2 || len(client.detailCalls) != 2 {
		t.Fatalf("detail calls = %v, recorded evidence = %+v, want two records", client.detailCalls, evidence)
	}
	for _, record := range evidence {
		if record.ObservedAt.IsZero() || record.ObservedAt.Location() != time.UTC {
			t.Fatalf("observation time = %v, want nonzero UTC time", record.ObservedAt)
		}
		switch record.ID {
		case "GO-2026-0001":
			if !reflect.DeepEqual(record.Aliases, []string{"GHSA-1111-2222-3333"}) {
				t.Fatalf("one-way alias lost: %+v", record)
			}
		case "GHSA-1111-2222-3333":
			if record.Aliases == nil || len(record.Aliases) != 0 {
				t.Fatalf("aliases = %#v, want empty array", record.Aliases)
			}
		default:
			t.Fatalf("unexpected identity record %+v", record)
		}
	}
	if len(report.Changes) != len(result.Changes) {
		t.Fatalf("reported changes = %d, want %d", len(report.Changes), len(result.Changes))
	}
	for _, change := range report.Changes {
		if change.Result != "PASS" || !reflect.DeepEqual(change.IdentityIDs, client.detailCalls) {
			t.Fatalf("comparison or references missing: %+v", change)
		}
	}
}

func TestOnlineOSVReportsPartialResultsAndPolicy(t *testing.T) {
	added := osv.Target{Module: "example.org/added", Version: "v1.0.0"}
	before := osv.Target{Module: "example.org/updated", Version: "v1.0.0"}
	after := osv.Target{Module: "example.org/updated", Version: "v1.0.1"}
	targets := []osv.Target{added, before, after}
	result := Report{Changes: prepareChanges([]staged.RequirementChange{
		{Module: added.Module, After: added.Version},
		{Module: before.Module, Before: before.Version, After: after.Version},
	})}
	options := OnlineOptions{
		Allowed: map[osv.Target]struct{}{added: {}, before: {}, after: {}},
		Client: osvBatchFunc(func(ctx context.Context, got []osv.Target) osv.Batch {
			if !reflect.DeepEqual(got, targets) {
				t.Fatalf("initial batch = %+v, want %+v", got, targets)
			}
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("the review supplied no collection deadline")
			}
			return osv.Batch{
				StartedAt: time.Unix(1000, 0).UTC(), FinishedAt: time.Unix(1001, 0).UTC(),
				Lookups: []osv.Lookup{
					{Target: added, IDs: []string{"OSV-NEW"}, Pages: 1, Complete: true},
					{Target: before, Pages: 1, Complete: true},
					{Target: after, IDs: []string{"OSV-PARTIAL"}, Pages: 1, Err: osv.HTTPStatusError(429)},
				},
			}
		}),
	}
	evaluateOnlineOSV(context.Background(), &result, options)
	addition, update := result.Changes[0], result.Changes[1]
	if addition.Result != "FAIL" || addition.BeforeOSV.Status != "Absent" || len(addition.Introduced) != 1 ||
		addition.Introduced[0].ID != "OSV-NEW" {
		t.Fatalf("addition = %+v, coverage = %+v", addition, addition.BeforeOSV)
	}
	if update.Result != "UNKNOWN" || update.BeforeOSV.Status != "Complete" ||
		update.AfterOSV.Status != "Incomplete" || update.AfterOSV.Reason != "osv_http_429" ||
		len(update.AfterFindings) != 1 || update.AfterFindings[0].ID != "OSV-PARTIAL" {
		t.Fatalf("update = %+v, coverage = %+v / %+v", update, update.BeforeOSV, update.AfterOSV)
	}
	if update.AfterOSV.Query == nil || *update.AfterOSV.Query != 2 || len(result.OnlineOSV.Targets) != 3 ||
		result.OnlineOSV.Endpoint != osv.BatchEndpoint || result.OnlineOSV.FinishedAt.IsZero() {
		t.Fatalf("query and provenance = %+v, %+v", update.AfterOSV, result.OnlineOSV)
	}
	if status := evaluateChanges(&result, nil); status != statusIncomplete {
		t.Fatalf("policy status = %d, want %d", status, statusIncomplete)
	}
	result.Recovery = onlineRecovery(result)
	if len(result.Recovery) != 2 || result.Recovery[0].Reason != "advisory_newly_reported" ||
		result.Recovery[0].ChangeIndex == nil || *result.Recovery[0].ChangeIndex != 0 ||
		result.Recovery[1].Reason != "osv_http_429" || result.Recovery[1].Side != "after" ||
		result.Recovery[1].ChangeIndex == nil || *result.Recovery[1].ChangeIndex != 1 {
		t.Fatalf("missing mixed recovery steps: %+v", result.Recovery)
	}
	var text bytes.Buffer
	if err := Print(&text, "text", result); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "OSV reported no known vulnerabilities for this module version at lookup time.") ||
		!strings.Contains(text.String(), "OSV-NEW") || !strings.Contains(text.String(), "rate limit") ||
		!strings.Contains(text.String(), "OSV-PARTIAL") || !strings.Contains(text.String(), "osv_http_429") {
		t.Fatalf("report lost coverage or findings:\n%s", text.String())
	}
}

func TestOnlineOSVRejectsAmbiguousBatchMapping(t *testing.T) {
	before := osv.Target{Module: "example.org/mod", Version: "v1.0.0"}
	after := osv.Target{Module: "example.org/mod", Version: "v1.0.1"}
	for _, lookups := range [][]osv.Lookup{
		{{Target: before, Complete: true}},
		{{Target: after, Complete: true}, {Target: before, Complete: true, IDs: []string{"OSV-OTHER"}}},
	} {
		result := Report{Changes: []Change{{Module: before.Module, Before: before.Version, After: after.Version}}}
		evaluateOnlineOSV(context.Background(), &result, OnlineOptions{
			Allowed: map[osv.Target]struct{}{before: {}, after: {}},
			Client:  osvBatchFunc(func(context.Context, []osv.Target) osv.Batch { return osv.Batch{Lookups: lookups} }),
		})
		got := result.Changes[0]
		if got.Result != "UNKNOWN" || got.BeforeOSV.Reason != "osv_invalid_response" ||
			got.AfterOSV.Reason != "osv_invalid_response" || len(got.BeforeFindings)+len(got.AfterFindings) != 0 {
			t.Fatalf("change = %+v, coverage = %+v / %+v", got, got.BeforeOSV, got.AfterOSV)
		}
	}
}

func TestOnlineOSVPlanUsesStagedScope(t *testing.T) {
	removed := osv.Target{Module: "example.org/removed", Version: "v1.0.0"}
	unpaired := osv.Target{Module: "example.org/unpaired", Version: "v1.0.0"}
	result := Report{Changes: prepareChanges([]staged.RequirementChange{
		{Module: removed.Module, Before: removed.Version},
		{Module: unpaired.Module, After: unpaired.Version, Unsupported: true, ObserveAmbiguous: true},
		{Module: "example.org/local", Before: "v1.0.0", Unsupported: true},
	})}
	evaluateOnlineOSV(context.Background(), &result, OnlineOptions{
		Allowed: map[osv.Target]struct{}{
			removed: {}, unpaired: {}, {Module: "example.org/local", Version: "v1.0.0"}: {},
		},
		Client: osvBatchFunc(func(_ context.Context, got []osv.Target) osv.Batch {
			if !reflect.DeepEqual(got, []osv.Target{removed, unpaired}) {
				t.Fatalf("queried %+v", got)
			}
			return osv.Batch{Lookups: []osv.Lookup{
				{Target: removed, IDs: []string{"OSV-REMOVED"}, Complete: true},
				{Target: unpaired, IDs: []string{"OSV-UNPAIRED"}, Complete: true},
			}}
		}),
	})
	removedChange, unpairedChange, unsupportedChange := result.Changes[0], result.Changes[1], result.Changes[2]
	if removedChange.Result != "PASS" || removedChange.AfterOSV.Status != "Absent" || len(removedChange.Resolved) != 1 ||
		removedChange.Resolved[0].ID != "OSV-REMOVED" {
		t.Fatalf("removal = %+v", removedChange)
	}
	if unpairedChange.Result != "UNKNOWN" || unpairedChange.Reason != staged.AmbiguousCorrespondence ||
		unpairedChange.BeforeOSV.Status != "NotChecked" || len(unpairedChange.AfterFindings) != 1 {
		t.Fatalf("unpaired = %+v", unpairedChange)
	}
	if unsupportedChange.Result != "UNKNOWN" || unsupportedChange.BeforeOSV.Status != "NotChecked" ||
		unsupportedChange.AfterOSV.Status != "NotChecked" {
		t.Fatalf("unsupported = %+v", unsupportedChange)
	}
}

func TestOnlineOSVRepeatedUpgrade(t *testing.T) {
	before := osv.Target{Module: "example.org/lib", Version: "v1.0.0"}
	after := osv.Target{Module: before.Module, Version: "v1.1.0"}
	result := Report{Changes: make([]Change, 501)}
	for i := range result.Changes {
		result.Changes[i] = Change{Path: fmt.Sprintf("service%d/go.mod", i), Module: before.Module, Before: before.Version, After: after.Version}
	}
	calls := 0
	evaluateOnlineOSV(t.Context(), &result, OnlineOptions{
		Allowed: map[osv.Target]struct{}{before: {}, after: {}},
		Client: osvBatchFunc(func(_ context.Context, targets []osv.Target) osv.Batch {
			calls++
			if !reflect.DeepEqual(targets, []osv.Target{before, after}) {
				t.Fatalf("got %d queries, want Before and After once each", len(targets))
			}
			return osv.Batch{Lookups: []osv.Lookup{
				{Target: before, Complete: true, Pages: 1},
				{Target: after, Complete: true, Pages: 1, IDs: []string{"OSV-NEW"}},
			}}
		}),
	})
	if calls != 1 || len(result.OnlineOSV.Targets) != 2 || len(result.Changes) != 501 {
		t.Fatalf("batches=%d targets=%d changes=%d", calls, len(result.OnlineOSV.Targets), len(result.Changes))
	}
	for _, c := range result.Changes {
		if c.BeforeOSV.Query == nil || *c.BeforeOSV.Query != 0 || c.AfterOSV.Query == nil || *c.AfterOSV.Query != 1 ||
			c.Result != "FAIL" || len(c.Introduced) != 1 || c.Introduced[0].ID != "OSV-NEW" {
			t.Fatalf("lost declaration evidence: %+v", c)
		}
	}
}

func TestOnlineOSVSharedPartialLookup(t *testing.T) {
	shared := osv.Target{Module: "example.org/z", Version: "v1.0.0"}
	other := osv.Target{Module: "example.org/a", Version: shared.Version}
	result := Report{Changes: prepareChanges([]staged.RequirementChange{
		{Path: "one/go.mod", Module: shared.Module, After: shared.Version},
		{Path: "two/go.mod", Module: shared.Module, Before: shared.Version},
		{Path: "three/go.mod", Module: other.Module, After: other.Version},
		{Path: "local/go.mod", Module: shared.Module, After: shared.Version, Unsupported: true},
	})}
	evaluateOnlineOSV(t.Context(), &result, OnlineOptions{
		Allowed: map[osv.Target]struct{}{shared: {}, other: {}},
		Client: osvBatchFunc(func(_ context.Context, targets []osv.Target) osv.Batch {
			if !reflect.DeepEqual(targets, []osv.Target{shared, other}) {
				t.Fatalf("unexpected query order: %v", targets)
			}
			return osv.Batch{Lookups: []osv.Lookup{
				{Target: shared, Pages: 2, IDs: []string{"OSV-PARTIAL"}, Err: osv.HTTPStatusError(429)},
				{Target: other, Complete: true, Pages: 1},
			}}
		}),
	})
	added, removed, sibling, excluded := result.Changes[0], result.Changes[1], result.Changes[2], result.Changes[3]
	for _, side := range []*OSVCoverage{added.AfterOSV, removed.BeforeOSV} {
		if side.Query == nil || *side.Query != 0 || side.Status != "Incomplete" || side.Pages != 2 || side.Reason != "osv_http_429" {
			t.Fatalf("shared coverage: %+v", side)
		}
	}
	if added.Result != "UNKNOWN" || removed.Result != "UNKNOWN" ||
		len(added.AfterFindings) != 1 || added.AfterFindings[0].ID != "OSV-PARTIAL" ||
		!reflect.DeepEqual(added.AfterFindings, removed.BeforeFindings) {
		t.Fatalf("partial evidence lost: %+v %+v", added, removed)
	}
	if sibling.Result != "PASS" || sibling.AfterOSV.Query == nil || *sibling.AfterOSV.Query != 1 || len(sibling.AfterFindings) != 0 {
		t.Fatalf("unaffected sibling: %+v", sibling)
	}
	if excluded.AfterOSV.Query != nil || excluded.AfterOSV.Reason != "unsupported_target" || len(excluded.AfterFindings) != 0 {
		t.Fatalf("excluded side reused evidence: %+v", excluded)
	}
	// Both affected sides share query 0, but recovery links to each declaration.
	steps := onlineRecovery(result)
	if len(steps) != 3 {
		t.Fatalf("want two lookup failures and one exclusion, got %+v", steps)
	}
	for i, side := range []string{"after", "before"} {
		step := steps[i]
		if step.ChangeIndex == nil || *step.ChangeIndex != i || step.Side != side || step.Reason != "osv_http_429" {
			t.Fatalf("wrong recovery for change %d: %+v", i, step)
		}
	}
	if step := steps[2]; step.ChangeIndex == nil || *step.ChangeIndex != 3 || step.Reason != "unsupported_target" || step.Side != "after" {
		t.Fatalf("wrong recovery for excluded declaration: %+v", step)
	}
}

func TestOnlineOSVDistinctTargetLimit(t *testing.T) {
	for _, count := range []int{1000, 1001} {
		t.Run(fmt.Sprintf("%d distinct targets", count), func(t *testing.T) {
			allowed := make(map[osv.Target]struct{})
			var requirements []staged.RequirementChange
			for i := range count {
				target := osv.Target{Module: "example.org/lib", Version: fmt.Sprintf("v1.0.%d", i)}
				allowed[target] = struct{}{}
				requirements = append(requirements, staged.RequirementChange{Path: fmt.Sprintf("service%d/go.mod", i), Module: target.Module, After: target.Version})
			}
			duplicate := requirements[0]
			duplicate.Path = "duplicate/go.mod"
			result := Report{Changes: prepareChanges(append(requirements, duplicate))}
			calls := 0
			client := osvBatchFunc(func(_ context.Context, targets []osv.Target) osv.Batch {
				calls++
				if len(targets) != count {
					t.Fatalf("got %d queries, want %d", len(targets), count)
				}
				// The client rejects oversized batches before HTTP. Keep the
				// context canceled as a safeguard against accidental live requests.
				if len(targets) > osv.MaxBatchQueries {
					ctx, cancel := context.WithCancel(t.Context())
					cancel()
					return osv.NewClient().QueryBatch(ctx, targets)
				}
				lookups := make([]osv.Lookup, count)
				for i, target := range targets {
					lookups[i] = osv.Lookup{Target: target, Complete: true, Pages: 1}
				}
				return osv.Batch{Lookups: lookups}
			})
			evaluateOnlineOSV(t.Context(), &result, OnlineOptions{Allowed: allowed, Client: client})
			if calls != 1 {
				t.Fatalf("batch calls = %d, want 1", calls)
			}
			wantStatus := statusAllowed
			if count > 1000 {
				wantStatus = statusIncomplete
			}
			if got := evaluateChanges(&result, nil); got != wantStatus {
				t.Fatalf("status = %d, want %d", got, wantStatus)
			}
			for i, change := range result.Changes {
				side := change.AfterOSV
				if side.Query == nil || *side.Query != i%count {
					t.Fatalf("change %d: wrong query %+v", i, side)
				}
				if count > 1000 && (side.Status != "Incomplete" || side.Reason != "osv_batch_limit") {
					t.Fatalf("change %d: missing limit failure %+v", i, side)
				}
			}
		})
	}
}
