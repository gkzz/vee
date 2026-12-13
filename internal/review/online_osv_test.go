package review

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/osv"
	"github.com/gkzz/vee/internal/staged"
)

type osvBatchFunc func(context.Context, []osv.Target) osv.Batch

func (f osvBatchFunc) QueryBatch(ctx context.Context, targets []osv.Target) osv.Batch {
	return f(ctx, targets)
}

func (f osvBatchFunc) GetAdvisory(context.Context, string) (osv.Advisory, error) {
	return osv.Advisory{}, errors.New("unexpected advisory detail request")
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
	var text bytes.Buffer
	if err := Print(&text, "text", result); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "OSV reported no known vulnerabilities for this module version at lookup time.") ||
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
