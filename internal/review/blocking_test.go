package review

import (
	"reflect"
	"testing"
)

func TestBlockingReasons(t *testing.T) {
	for _, tc := range []struct{ reason, code string }{
		{"observation_missing", "evidence_missing"},
		{"evidence_stale", "evidence_stale"},
		{"dataset_stale", "evidence_stale"},
		{"evidence_unavailable", "evidence_incomplete"},
		{"unsupported_target", "unsupported_scope"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			result := Report{Changes: []Change{
				{Result: "FAIL", GoRequirements: &GoRequirementReview{}},
				{Result: "PASS", GoRequirements: &GoRequirementReview{}},
				{Result: "UNKNOWN", Reason: tc.reason, GoRequirements: &GoRequirementReview{}},
			}}
			zero, two := 0, 2
			want := []BlockingReason{{Code: "advisory_newly_reported", ChangeIndex: &zero}, {Code: tc.code, Check: "vulnerability", ChangeIndex: &two}}
			if tc.code == "unsupported_scope" {
				want[1].Check = ""
			}
			if status := evaluateChanges(&result, nil); status != 3 || !reflect.DeepEqual(result.BlockingReasons, want) {
				t.Fatalf("status %d, reasons %+v", status, result.BlockingReasons)
			}
		})
	}
}
