package review

import (
	"bytes"
	"strings"
	"testing"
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
