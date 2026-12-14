package review

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/evidence"
)

func TestRecoveryScopes(t *testing.T) {
	report := Report{
		Reasons: []string{"unsupported_workspace_change: sub/go.work", "snapshot_revalidation_failed: read error"},
		Changes: []Change{
			{
				Path: "a/go.mod", Module: "example.org/a", Before: "v1.0", After: "v1.0.1",
				Result: "UNKNOWN", Reason: "unsupported_target",
				BeforeOSV: &OSVCoverage{Status: "NotChecked", Reason: "unsupported_target"},
				AfterOSV:  &OSVCoverage{Status: "Incomplete", Reason: "osv_timeout"},
			},
			{Path: "b/go.mod", Result: "UNKNOWN", Reason: "advisory_identity_conflict"},
			{Path: "c/go.mod", Result: "UNKNOWN", Reason: "advisory_identity_unavailable"},
		},
	}
	report.Recovery = onlineRecovery(report)
	want := []string{"unsupported_workspace_change", "snapshot_revalidation_failed", "unsupported_target", "osv_timeout", "advisory_identity_conflict", "advisory_identity_unavailable"}
	if len(report.Recovery) != len(want) {
		t.Fatalf("steps = %+v", report.Recovery)
	}
	for i, step := range report.Recovery {
		if step.Reason != want[i] || step.Message == "" || strings.Contains(step.Message, "--allow-osv-target") {
			t.Fatalf("step %d = %+v", i, step)
		}
	}
	var text bytes.Buffer
	if err := Print(&text, "text", report); err != nil {
		t.Fatal(err)
	}
	_, guidance, _ := strings.Cut(text.String(), "Blocking reasons and next steps")
	for _, part := range []string{"sub/go.work", "a/go.mod", "example.org/a", "before v1.0", "after v1.0.1", "b/go.mod", "c/go.mod"} {
		if !strings.Contains(guidance, part) {
			t.Errorf("missing %s in %s", part, text.String())
		}
	}
}

func TestManifestRecoveryMessages(t *testing.T) {
	for reason, want := range map[string][]string{
		"unsupported_manifest":                {"regular file"},
		"unsupported_manifest_context":        {"replace", "exclude", "workspace"},
		"unsupported_manifest_correspondence": {"module", "moves"},
	} {
		got := recoveryMessage(reason)
		for _, part := range want {
			if !strings.Contains(got, part) {
				t.Errorf("%s: missing %q in %q", reason, part, got)
			}
		}
	}
}

func TestRecoveryPreservesUnresolvedSide(t *testing.T) {
	report := Report{Changes: []Change{{
		Path: "go.mod", Module: "example.org/lib", After: "v1.0.0",
		BeforeOSV: &OSVCoverage{Status: "NotChecked", Reason: "unsupported_manifest_correspondence"},
	}}}
	report.Recovery = onlineRecovery(report)
	var text strings.Builder
	printRecovery(&text, report)
	if !strings.Contains(text.String(), "(before) [unsupported_manifest_correspondence]") {
		t.Fatal(text.String())
	}
}

func TestGoRecovery(t *testing.T) {
	for _, tc := range []struct{ cause, code, reason, action string }{
		{"project_go_too_low", "go_requirement_exceeded", "go_requirement_exceeded", "compatible target"},
		{"project_go_directive_missing", "evidence_incomplete", "project_go_directive_missing", "Add"},
		{"project_go_directive_invalid", "evidence_incomplete", "project_go_directive_invalid", "Correct"},
		{"target_go_evidence_missing", "evidence_missing", "target_go_evidence_missing", "example.org/lib@v1.2.3"},
		{"go_evidence_unavailable", "evidence_incomplete", "go_evidence_unavailable", "--go-evidence"},
		{"target_go_directive_missing", "evidence_incomplete", "target_go_directive_missing", "upstream"},
	} {
		t.Run(tc.cause, func(t *testing.T) {
			i := 1
			block := BlockingReason{Code: tc.code, ChangeIndex: &i}
			if tc.code != "go_requirement_exceeded" {
				block.Check = "go_requirement"
			}
			item := Change{Path: "nested/go.mod", Module: "example.org/lib", After: "v1.2.3", GoRequirements: &GoRequirementReview{Project: "1.24"}}
			coord := evidence.Coordinate{Module: item.Module, Version: item.After}
			observations := map[evidence.Coordinate]evidence.GoRequirement{coord: {GoVersion: "1.25"}}
			switch tc.cause {
			case "project_go_directive_missing":
				item.GoRequirements.Project = ""
			case "project_go_directive_invalid":
				item.GoRequirements.Project = "invalid"
			case "target_go_directive_missing":
				observations[coord] = evidence.GoRequirement{}
			case "target_go_evidence_missing", "go_evidence_unavailable":
				observations = nil
			}
			evaluateGoRequirements(&item, observations, tc.cause == "go_evidence_unavailable")
			if item.GoRequirements.Reason != tc.cause {
				t.Fatal(item.GoRequirements)
			}
			report := Report{Decision: "BLOCK", OnlineOSV: &OSVReview{}, Changes: []Change{item, item}, BlockingReasons: []BlockingReason{block}}
			report.Recovery = onlineRecovery(report)
			var data, terminal bytes.Buffer
			if err := Print(&data, "json", report); err != nil {
				t.Fatal(err)
			}
			var got Report
			if err := json.Unmarshal(data.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Decision != "BLOCK" || len(got.BlockingReasons) != 1 || got.BlockingReasons[0].Code != tc.code || len(got.Recovery) != 1 {
				t.Fatalf("unexpected report: %+v", got.Recovery)
			}
			step := got.Recovery[0]
			if step.ChangeIndex == nil || *step.ChangeIndex != 1 || step.Reason != tc.reason || !strings.Contains(step.Message, tc.action) || strings.Contains(step.Message, item.Path) != strings.HasPrefix(tc.cause, "project_") {
				t.Fatalf("step = %+v", step)
			}
			if tc.cause == "target_go_evidence_missing" {
				for _, part := range []string{"--go-evidence FILE", "public", "approved", "proxy.golang.org", "vee evidence go --staged --allow-module example.org/lib --out FILE"} {
					if !strings.Contains(step.Message, part) {
						t.Fatalf("missing %q in %q", part, step.Message)
					}
				}
			}
			if err := Print(&terminal, "text", report); err != nil {
				t.Fatal(err)
			}
			if strings.Count(terminal.String(), "  Supporting checks\n") != len(report.Changes) {
				t.Fatal("expected a neutral Supporting checks heading for each change")
			}
			if strings.Count(terminal.String(), "Go requirement (blocking)") != 1 || !strings.Contains(terminal.String(), step.Message) || !strings.Contains(terminal.String(), "["+tc.reason+"]") {
				t.Fatal(terminal.String())
			}
		})
	}
}

func TestGoRecoveryRequiresOnlineGoBlock(t *testing.T) {
	i := 0
	r := Report{Decision: "BLOCK", Changes: []Change{{GoRequirements: &GoRequirementReview{Reason: "project_go_too_low"}}}, BlockingReasons: []BlockingReason{{Code: "go_requirement_exceeded", ChangeIndex: &i}}}
	if steps := onlineRecovery(r); len(steps) != 0 {
		t.Fatal(steps)
	}
	r.OnlineOSV = &OSVReview{}
	r.Decision = "ALLOW"
	if steps := onlineRecovery(r); len(steps) != 0 {
		t.Fatal(steps)
	}
	r.Decision = "BLOCK"
	r.Changes[0].Result = "FAIL"
	r.Changes[0].Reason = "advisory_newly_reported"
	if steps := onlineRecovery(r); len(steps) != 2 || steps[0].Reason != "advisory_newly_reported" || steps[1].Reason != "go_requirement_exceeded" {
		t.Fatal(steps)
	}
	r.BlockingReasons = nil
	if steps := onlineRecovery(r); len(steps) != 1 || steps[0].Reason != "advisory_newly_reported" {
		t.Fatal(steps)
	}
}

func TestPrivateGoRecoveryUsesLocalEvidenceOnly(t *testing.T) {
	item := Change{Module: "example.org/private", After: "v1.2.3", AfterOSV: &OSVCoverage{Reason: "private_module"}, GoRequirements: &GoRequirementReview{Reason: "target_go_evidence_missing"}}
	step, ok := goRecovery(BlockingReason{Code: "evidence_missing", Check: "go_requirement"}, item)
	if !ok || !strings.Contains(step.Message, "--go-evidence") || strings.Contains(step.Message, "--allow-module") || strings.Contains(step.Message, "proxy.golang.org") {
		t.Fatalf("private recovery: %+v", step)
	}
}
