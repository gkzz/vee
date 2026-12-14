package cli

import (
	"reflect"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/review"
)

func writeOfflineObservations(t *testing.T, now time.Time, targets ...evidence.Observation) {
	t.Helper()
	writeJSON(t, "installed.json", evidence.Snapshot{
		Schema: 1, Targets: targets,
		Provenance: evidence.Provenance{Source: "fixture", Dataset: "fixture", ProviderVersion: "v1.0.0", GeneratedAt: now, DatasetUpdatedAt: &now},
	})
}

func TestOfflineMixedBlockingReasons(t *testing.T) {
	testRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.27\n\nrequire (\n example.org/lib v1.1.0\n example.org/other v1.0.0\n)\n"))
	testGit(t, "add", "go.mod")
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	baseline := evidence.Observation{Module: "example.org/lib", Version: "v1.0.0", Findings: []evidence.Finding{}}
	lib := evidence.Observation{Module: "example.org/lib", Version: "v1.1.0", Findings: []evidence.Finding{}}
	other := evidence.Observation{Module: "example.org/other", Version: "v1.0.0", Findings: []evidence.Finding{}}
	libNew, otherNew := lib, other
	libNew.Findings = []evidence.Finding{{ID: "NEW"}}
	otherNew.Findings = []evidence.Finding{{ID: "NEW"}}
	zero, one := 0, 1
	advisory := review.BlockingReason{Code: "advisory_newly_reported", ChangeIndex: &zero}
	missing := review.BlockingReason{Code: "evidence_missing", Check: "vulnerability", ChangeIndex: &one}
	for _, tc := range []struct {
		name    string
		targets []evidence.Observation
		status  int
		blocks  []review.BlockingReason
	}{
		{"advisory then missing", []evidence.Observation{baseline, libNew}, 3, []review.BlockingReason{advisory, missing}},
		{"missing then advisory", []evidence.Observation{baseline, otherNew}, 3, []review.BlockingReason{
			{Code: "evidence_missing", Check: "vulnerability", ChangeIndex: &zero},
			{Code: "advisory_newly_reported", ChangeIndex: &one},
		}},
		{"advisory then clean", []evidence.Observation{baseline, libNew, other}, 4, []review.BlockingReason{advisory}},
		{"both clean", []evidence.Observation{baseline, lib, other}, 0, []review.BlockingReason{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeOfflineObservations(t, now, tc.targets...)
			got := reviewOutput(t, now, tc.status)
			if len(got.Changes) != 2 || got.Changes[0].Module != lib.Module || got.Changes[1].Module != other.Module {
				t.Fatalf("unexpected change order: %+v", got.Changes)
			}
			wantDecision := "BLOCK"
			if tc.status == 0 {
				wantDecision = "ALLOW"
			}
			if got.Decision != wantDecision || len(got.Recovery) != 0 || !reflect.DeepEqual(got.BlockingReasons, tc.blocks) {
				t.Fatalf("unexpected offline report: %+v", got)
			}
		})
	}
}
