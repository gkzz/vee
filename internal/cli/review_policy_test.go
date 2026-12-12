package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/review"
)

func TestVulnerabilityCoverageAdvisoryAllowsMissingDefault(t *testing.T) {
	testRepository(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	var stdout, stderr bytes.Buffer
	args := []string{"review", "--staged", "--vulnerability-coverage", "advisory"}
	status := Run(context.Background(), args, &stdout, &stderr, now)
	if status != 0 || stderr.Len() != 0 {
		t.Fatalf("advisory review = %d, stdout %q, stderr %q", status, &stdout, &stderr)
	}
	for _, want := range []string{"Vulnerability coverage policy: advisory", "[UNKNOWN]", "evidence_unavailable", "WARNING", "ALLOW\n"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("missing %q in output %q", want, &stdout)
		}
	}
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(config, "vee", "evidence.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, []byte(`{"schema":1}`))
	stdout.Reset()
	status = Run(context.Background(), args, &stdout, &stderr, now)
	if status != 3 || strings.Contains(stdout.String(), "WARNING") ||
		!strings.Contains(stdout.String(), "invalid evidence header") ||
		!strings.Contains(stdout.String(), "[BLOCKING]") {
		t.Fatalf("advisory review with invalid default evidence = %d, stdout %q, stderr %q", status, &stdout, &stderr)
	}
}

func TestVulnerabilityCoveragePolicyDecisions(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	old := now.AddDate(0, 0, -32)
	for _, tc := range []struct {
		name, variant, reason string
		required, advisory    int
		warn                  bool
	}{
		{"complete", "", "no_new_advisory", 0, 0, false},
		{"new finding", "finding", "advisory_newly_reported", 4, 4, false},
		{"known after, missing before", "missing-before", "observation_missing", 3, 0, true},
		{"conflicting after, missing before", "conflicting-after", "advisory_identity_conflict", 3, 3, false},
		{"conflicting before, missing after", "conflicting-before", "advisory_identity_conflict", 3, 3, false},
		{"finding and another incomplete target", "mixed", "observation_missing", 3, 4, true},
		{"old observation", "stale", "evidence_stale", 3, 0, true},
		{"old dataset", "old-dataset", "dataset_stale", 3, 0, true},
		{"unknown dataset freshness", "unknown-dataset", "dataset_freshness_unknown", 3, 0, true},
		{"unknown provider version", "unknown-provider", "provider_version_unknown", 3, 0, true},
		{"future observation", "future", "evidence_from_future", 3, 3, false},
		{"stale and contradictory timestamps", "contradictory", "evidence_stale", 3, 3, false},
		{"ambiguous advisory identity", "ambiguous", "advisory_identity_conflict", 3, 3, false},
		{"invalid explicit evidence", "invalid", "evidence_unavailable", 3, 3, false},
		{"missing explicit evidence", "missing", "evidence_unavailable", 3, 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testRepository(t)
			empty := []evidence.Finding{}
			finding := []evidence.Finding{{ID: "GO-NEW"}}
			snapshot := evidence.Snapshot{
				Schema: 1,
				Provenance: evidence.Provenance{
					Source: "fixture", ProviderVersion: "1", Dataset: "fixture", GeneratedAt: now, DatasetUpdatedAt: &now,
				},
				Targets: []evidence.Observation{
					{Module: "example.org/lib", Version: "v1.0.0", Findings: empty},
					{Module: "example.org/lib", Version: "v1.1.0", Findings: empty},
				},
			}
			switch tc.variant {
			case "finding":
				snapshot.Targets[1].Findings = finding
			case "missing-before":
				snapshot.Targets[1].Findings = finding
				snapshot.Targets = snapshot.Targets[1:]
			case "conflicting-after", "conflicting-before":
				if tc.variant == "conflicting-after" {
					snapshot.Targets = snapshot.Targets[1:]
				} else {
					snapshot.Targets = snapshot.Targets[:1]
				}
				snapshot.Targets[0].Findings = []evidence.Finding{
					{ID: "GO-TEST-1", Aliases: []string{"CVE-TEST-1"}},
					{ID: "GO-TEST-2", Aliases: []string{"CVE-TEST-1"}},
				}
			case "mixed":
				snapshot.Targets[1].Findings = finding
				manifest := readPolicyFixture(t, "go.mod")
				writeFile(t, "go.mod", append(manifest, []byte("require example.org/other v1.0.0\n")...))
				testGit(t, "add", "go.mod")
			case "stale":
				snapshot.GeneratedAt, snapshot.DatasetUpdatedAt = old, &old
			case "old-dataset":
				snapshot.DatasetUpdatedAt = &old
			case "unknown-dataset":
				snapshot.DatasetUpdatedAt = nil
			case "unknown-provider":
				snapshot.ProviderVersion = ""
			case "future":
				snapshot.GeneratedAt = now.AddDate(0, 0, 1)
			case "contradictory":
				snapshot.GeneratedAt = old
			case "ambiguous":
				snapshot.Targets[0].Findings = []evidence.Finding{{ID: "GO-OLD", Aliases: []string{"CVE-TEST"}}}
				snapshot.Targets[1].Findings = []evidence.Finding{{ID: "GO-NEW", Aliases: []string{"CVE-TEST"}}}
			}
			switch tc.variant {
			case "invalid":
				writeFile(t, "evidence.json", []byte(`{"schema":1}`))
			case "missing":
			default:
				writeJSON(t, "evidence.json", snapshot)
			}

			index, manifest := readPolicyFixture(t, ".git/index"), readPolicyFixture(t, "go.mod")
			args := []string{"review", "--staged", "--format", "json", "--evidence", "evidence.json"}
			run := func(want int, extra ...string) review.Report {
				t.Helper()
				var stdout, stderr bytes.Buffer
				status := Run(context.Background(), append(slices.Clone(args), extra...), &stdout, &stderr, now)
				if status != want || stderr.Len() != 0 {
					t.Fatalf("review %v = %d, want %d, stdout %q, stderr %q", extra, status, want, &stdout, &stderr)
				}
				var report review.Report
				if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
					t.Fatal(err)
				}
				return report
			}
			required := run(tc.required)
			if explicit := run(tc.required, "--vulnerability-coverage", "required"); !reflect.DeepEqual(required, explicit) {
				t.Fatal("explicit required report differs from default")
			}
			advisory := run(tc.advisory, "--vulnerability-coverage", "advisory")
			if advisory.Policy.VulnerabilityCoverage != "advisory" || required.Policy.VulnerabilityCoverage != "required" {
				t.Fatalf("policy reports = %+v, %+v", required.Policy, advisory.Policy)
			}
			if !slices.ContainsFunc(advisory.Changes, func(item review.Change) bool {
				return item.Reason == tc.reason
			}) {
				t.Fatalf("review did not retain %q: %+v", tc.reason, advisory.Changes)
			}
			if warned := slices.ContainsFunc(advisory.Policy.Warnings, func(reason review.PolicyReason) bool {
				return reason.Reason == tc.reason && reason.Path == "go.mod" && reason.Module != ""
			}); warned != tc.warn || len(required.Policy.Warnings) != 0 {
				t.Fatalf("warnings = %+v, want %t, required warnings %+v", advisory.Policy.Warnings, tc.warn, required.Policy.Warnings)
			}
			if tc.variant == "contradictory" {
				want := []review.PolicyReason{{Reason: "dataset_after_observation", Path: "go.mod", Module: "example.org/lib"}}
				if !reflect.DeepEqual(required.Policy.BlockingReasons, want) || !reflect.DeepEqual(advisory.Policy.BlockingReasons, want) {
					t.Errorf("blocking reasons: required %+v, advisory %+v, want %+v", required.Policy.BlockingReasons, advisory.Policy.BlockingReasons, want)
				}
				var stdout, stderr bytes.Buffer
				status := Run(context.Background(), []string{"review", "--staged", "--evidence", "evidence.json", "--vulnerability-coverage", "advisory"}, &stdout, &stderr, now)
				if status != 3 || !strings.Contains(stdout.String(), "[UNKNOWN]") ||
					!strings.Contains(stdout.String(), `[BLOCKING] "go.mod" example.org/lib (dataset_after_observation)`) {
					t.Errorf("text review = %d, stdout %q, stderr %q", status, &stdout, &stderr)
				}
			}
			if tc.variant == "mixed" {
				if len(required.Policy.BlockingReasons) != 2 || len(advisory.Policy.BlockingReasons) != 1 ||
					advisory.Policy.BlockingReasons[0].Reason != "advisory_newly_reported" ||
					len(advisory.Changes[0].Introduced) != 1 {
					t.Fatalf("mixed policies = %+v, %+v", required.Policy, advisory.Policy)
				}
			}
			if tc.variant == "missing-before" || tc.reason == "advisory_identity_conflict" {
				item := advisory.Changes[0]
				evidenceReason := ""
				if tc.reason == "advisory_identity_conflict" && len(snapshot.Targets) == 1 {
					evidenceReason = "observation_missing"
				}
				if item.Result != "UNKNOWN" || item.EvidenceReason != evidenceReason ||
					len(item.Introduced) != 0 || len(item.Resolved) != 0 {
					t.Errorf("inconclusive comparison = %+v, want UNKNOWN with evidence reason %q and no comparison findings", item, evidenceReason)
				}
				findings := make(map[string][]evidence.Finding)
				for _, target := range snapshot.Targets {
					findings[target.Version] = target.Findings
				}
				if !reflect.DeepEqual(item.BeforeFindings, findings["v1.0.0"]) ||
					!reflect.DeepEqual(item.AfterFindings, findings["v1.1.0"]) {
					t.Errorf("raw findings changed: %+v", item)
				}
			}
			if tc.variant == "conflicting-before" {
				var stdout, stderr bytes.Buffer
				args := []string{"review", "--staged", "--evidence", "evidence.json", "--vulnerability-coverage", "advisory"}
				status := Run(context.Background(), args, &stdout, &stderr, now)
				if status != 3 || stderr.Len() != 0 {
					t.Fatalf("text review = %d, stdout %q, stderr %q", status, &stdout, &stderr)
				}
				for _, want := range []string{
					`[BLOCKING] "go.mod" example.org/lib (advisory_identity_conflict)`,
					"Evidence (observation_missing)",
					`Advisories observed at baseline "GO-TEST-1" "GO-TEST-2"`,
				} {
					if !strings.Contains(stdout.String(), want) {
						t.Errorf("missing %q in text review %q", want, &stdout)
					}
				}
			}
			for _, pair := range []struct {
				report review.Report
				status int
				warn   bool
			}{{required, tc.required, false}, {advisory, tc.advisory, tc.warn}} {
				if (pair.report.Decision == "ALLOW") != (pair.status == 0) {
					t.Fatalf("wrong decision for status %d: %+v", pair.status, pair.report)
				}
				if tc.variant == "mixed" || tc.variant == "contradictory" {
					continue
				}
				reason := review.PolicyReason{Reason: tc.reason, Path: "go.mod", Module: "example.org/lib"}
				var blocking, warnings []review.PolicyReason
				if pair.status != 0 {
					blocking = []review.PolicyReason{reason}
				}
				if pair.warn {
					warnings = []review.PolicyReason{reason}
				}
				if !slices.Equal(pair.report.Policy.BlockingReasons, blocking) || !slices.Equal(pair.report.Policy.Warnings, warnings) {
					t.Errorf("policy = %+v, want blocking %+v and warnings %+v", pair.report.Policy, blocking, warnings)
				}
			}
			if tc.required == 3 && !slices.ContainsFunc(advisory.Changes, func(item review.Change) bool {
				return item.Reason == tc.reason && item.Result == "UNKNOWN"
			}) {
				t.Errorf("review did not preserve UNKNOWN for %q: %+v", tc.reason, advisory.Changes)
			}
			advisory.Policy, advisory.Decision = required.Policy, required.Decision
			if !reflect.DeepEqual(required, advisory) {
				t.Fatal("policy changed the evaluation or evidence")
			}
			if !bytes.Equal(index, readPolicyFixture(t, ".git/index")) || !bytes.Equal(manifest, readPolicyFixture(t, "go.mod")) {
				t.Fatal("review changed the index or worktree")
			}
		})
	}
}

func TestVulnerabilityCoverageReportsGapsAlongsideScopeBlockers(t *testing.T) {
	testRepository(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	stageManifests(t, map[string]string{
		"other/go.mod": "module example.org/other\nrequire example.org/replaced v1.0.0\nreplace example.org/replaced => ../replaced\n",
	})

	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	gap := review.PolicyReason{Reason: "evidence_unavailable", Path: "go.mod", Module: "example.org/lib"}
	for _, mode := range []string{"required", "advisory"} {
		t.Run(mode, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			args := []string{"review", "--staged", "--format", "json", "--vulnerability-coverage", mode}
			if status := Run(context.Background(), args, &stdout, &stderr, now); status != 3 || stderr.Len() != 0 {
				t.Fatalf("review = %d, stdout %q, stderr %q", status, &stdout, &stderr)
			}
			var report review.Report
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if report.Decision != "BLOCK" || !slices.ContainsFunc(report.Changes, func(item review.Change) bool {
				return item.Path == gap.Path && item.Module == gap.Module && item.Result == "UNKNOWN" && item.Reason == gap.Reason
			}) {
				t.Fatalf("expected a blocked review with an UNKNOWN coverage gap, got %+v", report)
			}
			blocking := []review.PolicyReason{{Reason: "unsupported_manifest_context: other/go.mod"}}
			var warnings []review.PolicyReason
			if mode == "required" {
				blocking = append(blocking, gap)
			} else {
				warnings = []review.PolicyReason{gap}
			}
			blocking = append(blocking, review.PolicyReason{Reason: "unsupported_target", Path: "other/go.mod", Module: "example.org/replaced"})
			if !slices.Equal(report.Policy.BlockingReasons, blocking) || !slices.Equal(report.Policy.Warnings, warnings) {
				t.Errorf("policy = %+v, want blocking %+v and warnings %+v", report.Policy, blocking, warnings)
			}
		})
	}
}

func TestVulnerabilityCoverageDoesNotWaiveReviewErrors(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, manifest, want string
		status               int
	}{
		{"capture failure", "", "not a git repository", 1},
		{"invalid manifest", "invalid syntax\n", "unknown directive", 1},
		{"unsupported scope", "module example.org/project\nrequire example.org/lib v1.1.0\nreplace example.org/lib => ../lib\n", "unsupported_target", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.manifest == "" {
				t.Chdir(t.TempDir())
			} else {
				testRepository(t)
				writeFile(t, "go.mod", []byte(tc.manifest))
				testGit(t, "add", "go.mod")
			}
			var out, stderr bytes.Buffer
			args := []string{"review", "--staged", "--vulnerability-coverage", "advisory"}
			if status := Run(context.Background(), args, &out, &stderr, now); status != tc.status ||
				!strings.Contains(out.String()+stderr.String(), tc.want) || strings.Contains(out.String(), "ALLOW") {
				t.Fatalf("status %d, stdout %q, stderr %q", status, &out, &stderr)
			}
			if tc.status == 1 && out.Len() != 0 {
				t.Fatalf("fatal capture emitted a report: %q", &out)
			}
		})
	}
}

func TestInvalidVulnerabilityCoverage(t *testing.T) {
	for _, args := range [][]string{
		{"review", "--staged", "--vulnerability-coverage", ""},
		{"review", "--staged", "--vulnerability-coverage", "optional"},
		{"review", "--staged", "--vulnerability-coverage"},
		{"sync", "--from", "input.json", "--vulnerability-coverage", "advisory"},
	} {
		var stdout, stderr bytes.Buffer
		if status := Run(context.Background(), args, &stdout, &stderr, time.Now()); status != 2 || stdout.Len() != 0 {
			t.Errorf("args %v returned %d, stdout %q, stderr %q", args, status, &stdout, &stderr)
		}
	}
}

type failingReviewWriter struct{}

func (failingReviewWriter) Write([]byte) (int, error) {
	return 0, errors.New("output failed")
}

func TestVulnerabilityCoverageOutputFailureAndCancellation(t *testing.T) {
	testRepository(t)
	var stderr bytes.Buffer
	args := []string{"review", "--staged", "--vulnerability-coverage", "advisory"}
	if status := Run(context.Background(), args, failingReviewWriter{}, &stderr, time.Now()); status != 1 ||
		!strings.Contains(stderr.String(), "output failed") {
		t.Fatalf("output failure = %d, stderr %q", status, &stderr)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout bytes.Buffer
	if status := Run(ctx, args, &stdout, &stderr, time.Now()); status != 130 || stdout.Len() != 0 {
		t.Fatalf("cancelled review = %d, stdout %q", status, &stdout)
	}
}

func readPolicyFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
