package review

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/evidence"
)

func TestEvaluateGoRequirements(t *testing.T) {
	tests := []struct {
		name, before, after, project, movement, compatibility, reason string
	}{
		{"increase", "1.23.0", "1.25.0", "1.23.0", "increased", "REVIEW REQUIRED", "project_go_too_low"},
		{"same", "1.25.0", "1.25.0", "1.25.0", "unchanged", "PASS", "project_go_meets_requirement"},
		{"decrease", "1.25.0", "1.23.0", "1.25.0", "decreased", "PASS", "project_go_meets_requirement"},
		{"patch", "1.25.1", "1.25.2", "1.25.1", "increased", "REVIEW REQUIRED", "project_go_too_low"},
		{"missing target", "1.23.0", "", "1.23.0", "change_unknown", "UNKNOWN", "target_go_evidence_missing"},
		{"missing baseline", "", "1.25.0", "1.23.0", "change_unknown", "REVIEW REQUIRED", "project_go_too_low"},
		{"missing project directive", "1.23.0", "1.25.0", "", "increased", "UNKNOWN", "project_go_directive_missing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const module = "example.org/lib"
			item := Change{Module: module, Before: "v1.0.0", After: "v1.1.0", GoRequirements: &GoRequirementReview{Project: tt.project}}
			requirements := make(map[evidence.Coordinate]evidence.GoRequirement)
			if tt.before != "" {
				requirements[evidence.Coordinate{Module: module, Version: item.Before}] = evidence.GoRequirement{GoVersion: tt.before}
			}
			if tt.after != "" {
				requirements[evidence.Coordinate{Module: module, Version: item.After}] = evidence.GoRequirement{GoVersion: tt.after}
			}
			evaluateGoRequirements(&item, requirements, false)
			got := item.GoRequirements
			if got.Change != "go_requirement_"+tt.movement || got.Compatibility != tt.compatibility || got.Reason != tt.reason {
				t.Fatalf("Go check = %+v", got)
			}
		})
	}
}
func TestReadGoRequirementsUsesDependencyDirectives(t *testing.T) {
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	file := filepath.Join(t.TempDir(), "go-evidence.json")
	for _, tt := range []struct {
		name, directive string
		wantError       bool
	}{
		{"missing directive", "", false},
		{"ignores main and unknown directives", "1.25.0", false},
		{"rejects a version that lax parsing would rewrite", "v1.25.0", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			raw := "module example.org/lib\n\n"
			if tt.directive != "" {
				raw += "go " + tt.directive + " // upstream minimum\n\n"
			}
			raw += "replace example.org/local => ..\\local\nfutureDirective enabled\n"
			input, err := json.Marshal(map[string]any{
				"schema": 1,
				"modules": []map[string]any{{
					"module": "example.org/lib", "version": "v1.0.0", "go_mod": raw,
					"source": "fixture", "acquired_at": now,
				}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, input, 0600); err != nil {
				t.Fatal(err)
			}
			requirements, err := evidence.ReadGoRequirements(file, now)
			if tt.wantError {
				if err == nil {
					t.Fatal("invalid version was accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := requirements[evidence.Coordinate{Module: "example.org/lib", Version: "v1.0.0"}]
			if got.GoVersion != tt.directive || got.ModID != evidence.ID([]byte(raw)) {
				t.Fatalf("Go observation = %+v", got)
			}
			if tt.directive == "" {
				item := Change{Module: "example.org/lib", After: "v1.0.0", GoRequirements: &GoRequirementReview{Project: "1.25.0"}}
				evaluateGoRequirements(&item, requirements, false)
				check := item.GoRequirements
				if check.Compatibility != "UNKNOWN" || check.Reason != "target_go_directive_missing" ||
					check.After == nil || *check.After != got {
					t.Fatalf("missing go directive check = %+v", check)
				}
			}
		})
	}
}
