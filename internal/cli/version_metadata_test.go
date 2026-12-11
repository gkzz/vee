package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/review"
)

func TestVersionAcquisitionEmptyStagedChanges(t *testing.T) {
	testRepository(t)
	testGit(t, "read-tree", "HEAD")
	out := filepath.Join(t.TempDir(), "versions.json")
	var diagnostics bytes.Buffer
	args := []string{"evidence", "version", "--staged", "--allow-module", "golang.org/x/mod", "--out", out}
	if status := Run(context.Background(), args, io.Discard, &diagnostics, time.Now()); status != 0 {
		t.Fatalf("status = %d, want 0: %s", status, &diagnostics)
	}
	if got := string(readAcquisitionFile(t, out)); !strings.Contains(got, `"modules": []`) {
		t.Fatalf("missing empty modules array: %s", got)
	}
}

func TestVersionClassificationWithoutEvidence(t *testing.T) {
	repo := testRepository(t)
	stageManifests(t, map[string]string{"go.mod": "module example.org/project\n\nrequire golang.org/x/mod v0.17.0\n"})
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	stageManifests(t, map[string]string{"go.mod": "module example.org/project\n\nrequire golang.org/x/mod v0.43.0\n"})
	args := []string{"review", "--staged", "--evidence", filepath.Join(repo, "missing"), "--format", "json"}
	var report, diagnostics bytes.Buffer
	if status := Run(context.Background(), args, &report, &diagnostics, time.Now()); status != 3 {
		t.Fatalf("status = %d, want 3: %s", status, &diagnostics)
	}
	for _, want := range []string{`"version_metadata"`, `"change": "minor"`, `"direction": "upgrade"`, `"target_kind": "release"`} {
		if !strings.Contains(report.String(), want) {
			t.Errorf("missing %s in report: %s", want, &report)
		}
	}
}

func TestVersionAcquisitionAndOfflineReview(t *testing.T) {
	const name = "golang.org/x/mod"
	const baseline, target = "v0.17.0", "v0.43.0"
	const source = goModuleProxy + "/" + name + "/@v/" + target + ".info"
	info := readAcquisitionFile(t, filepath.Join("testdata", "version-metadata", target+".info"))
	goFiles := make(map[string][]byte)
	for _, version := range []string{baseline, target} {
		goFiles[version] = readAcquisitionFile(t, filepath.Join("testdata", "go-requirements", version+".mod"))
	}
	repo := testRepository(t)
	t.Setenv("GOPRIVATE", "")
	now := time.Date(2026, 11, 11, 16, 29, 6, 0, time.UTC)

	manifest := func(owner, version string) string {
		return "module example.org/" + owner + "\n\ngo 1.25.0\n\nrequire " + name + " " + version + "\n"
	}
	stageManifests(t, map[string]string{"go.mod": manifest("project", baseline), "nested/go.mod": manifest("nested", baseline)})
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	stageManifests(t, map[string]string{"go.mod": manifest("project", target), "nested/go.mod": manifest("nested", target)})
	unstaged := []byte(manifest("project", "v0.44.0"))
	writeFile(t, "go.mod", unstaged)
	before := readAcquisitionFile(t, filepath.Join(repo, ".git", "index"))

	out := filepath.Join(t.TempDir(), "version.json")
	args := []string{"--staged", "--allow-module", name, "--out", out}
	var diagnostics bytes.Buffer
	requests := 0
	transport := goRoundTripper(func(request *http.Request) (*http.Response, error) {
		requests++
		if request.URL.String() != source || request.Method != http.MethodGet {
			t.Fatalf("unexpected request: %s %s", request.Method, request.URL)
		}
		return goTestResponse(http.StatusOK, string(info)), nil
	})
	if status := runVersionAcquisition(context.Background(), args, &diagnostics, now, transport); status != 0 || requests != 1 {
		t.Fatalf("acquisition status = %d, requests = %d: %s", status, requests, &diagnostics)
	}

	goPath := filepath.Join(t.TempDir(), "go.json")
	if err := evidence.WriteGoRequirements(context.Background(), goPath, []evidence.GoModRecord{
		{Module: name, Version: baseline, AcquiredAt: now, Source: "fixture", GoMod: string(goFiles[baseline])},
		{Module: name, Version: target, AcquiredAt: now, Source: "fixture", GoMod: string(goFiles[target])},
	}); err != nil {
		t.Fatal(err)
	}
	vulnPath := filepath.Join(t.TempDir(), "vuln.json")
	vulns := evidence.Snapshot{
		Schema:     1,
		Provenance: evidence.Provenance{Source: "fixture", Dataset: "fixture", GeneratedAt: now, DatasetUpdatedAt: &now, ProviderVersion: "1"},
		Targets: []evidence.Observation{
			{Module: name, Version: baseline, Findings: []evidence.Finding{{ID: "EXAMPLE-1"}}},
			{Module: name, Version: target, Findings: []evidence.Finding{}},
		},
	}
	writeJSON(t, vulnPath, vulns)

	reviewAt := func(at time.Time, versionFile, format string, status int) []byte {
		t.Helper()
		var output bytes.Buffer
		diagnostics.Reset()
		args := []string{"review", "--staged", "--evidence", vulnPath, "--go-evidence", goPath, "--version-evidence", versionFile, "--format", format}
		if got := Run(context.Background(), args, &output, &diagnostics, at); got != status {
			t.Fatalf("review status = %d, want %d: %s %s", got, status, &output, &diagnostics)
		}
		return output.Bytes()
	}
	verifyJSON := func(output []byte, at time.Time, age int64, decision string) {
		t.Helper()
		var report review.Report
		if err := json.Unmarshal(output, &report); err != nil {
			t.Fatal(err)
		}
		if report.Schema != 1 || report.Decision != decision || !report.EvaluatedAt.Equal(at) || len(report.Changes) != 2 {
			t.Fatalf("unexpected report: %s", output)
		}
		for _, change := range report.Changes {
			metadata := change.VersionMetadata
			obs := metadata.VersionObservation
			if change.Before != baseline || change.After != target || metadata.Change != "minor" || metadata.Direction != "upgrade" ||
				metadata.TargetKind != "release" || !metadata.TargetV0 || metadata.VersionAge == nil || *metadata.VersionAge != age ||
				obs == nil || obs.Source != source || !obs.AcquiredAt.Equal(now) || obs.VersionCreatedAt == nil ||
				!obs.VersionCreatedAt.Equal(now.AddDate(0, 0, -2)) || len(change.Resolved) != 1 ||
				change.GoRequirements == nil || change.GoRequirements.Compatibility != "REVIEW REQUIRED" {
				t.Fatalf("unexpected change: %s", output)
			}
		}
	}
	fixed := reviewAt(now, out, "json", 0)
	verifyJSON(fixed, now, 2, "ALLOW")
	if replay := reviewAt(now, out, "json", 0); !bytes.Equal(fixed, replay) {
		t.Fatalf("fixed-time review changed:\n%s\n%s", fixed, replay)
	}
	nextDay := now.AddDate(0, 0, 1)
	verifyJSON(reviewAt(nextDay, out, "json", 0), nextDay, 3, "ALLOW")
	terminal := string(reviewAt(now, out, "text", 0))
	for _, want := range []string{"minor upgrade", "release (v0)", "2026-11-09T16:29:06Z", "Version age: 2 days", source, "acquired 2026-11-11T16:29:06Z"} {
		if !strings.Contains(terminal, want) {
			t.Errorf("terminal report missing %q: %s", want, terminal)
		}
	}

	invalidTimestamp := filepath.Join(t.TempDir(), "invalid-timestamp.json")
	writeFile(t, invalidTimestamp, []byte(`{"schema":1,"modules":[{"module":"golang.org/x/mod","version":"v0.43.0","source":"fixture","acquired_at":"2026-11-11T16:29:06Z","version_created_at":"2026-11-09T16:29:06+24:00"}]}`))
	var invalidTimestampReport review.Report
	invalidTimestampJSON := reviewAt(now, invalidTimestamp, "json", 0)
	if err := json.Unmarshal(invalidTimestampJSON, &invalidTimestampReport); err != nil {
		t.Fatal(err)
	}
	if invalidTimestampReport.VersionEvidenceError == "" || len(invalidTimestampReport.Changes) != 2 ||
		invalidTimestampReport.Changes[0].VersionMetadata.VersionAge != nil ||
		invalidTimestampReport.Changes[0].VersionMetadata.Reason != "version_evidence_unavailable" {
		t.Fatalf("invalid timestamp should leave policy status intact and age absent: %s", invalidTimestampJSON)
	}
	invalidTimestampText := string(reviewAt(now, invalidTimestamp, "text", 0))
	for _, want := range []string{"Version evidence unavailable", "Version age unavailable", "version_created_at"} {
		if !strings.Contains(invalidTimestampText, want) {
			t.Errorf("text report missing %q: %s", want, invalidTimestampText)
		}
	}

	invalid := filepath.Join(t.TempDir(), "invalid.json")
	writeFile(t, invalid, []byte(`{"schema":2,"modules":[]}`))
	var invalidReport review.Report
	if err := json.Unmarshal(reviewAt(now, invalid, "json", 0), &invalidReport); err != nil {
		t.Fatal(err)
	}
	if invalidReport.VersionEvidenceError == "" || invalidReport.Changes[0].VersionMetadata.Change != "minor" ||
		invalidReport.Changes[0].VersionMetadata.Reason != "version_evidence_unavailable" {
		t.Fatalf("expected an advisory diagnostic: %+v", invalidReport)
	}

	vulns.Targets[1].Findings = []evidence.Finding{{ID: "EXAMPLE-2"}}
	writeJSON(t, vulnPath, vulns)
	verifyJSON(reviewAt(now, out, "json", 4), now, 2, "BLOCK")
	if !bytes.Equal(before, readAcquisitionFile(t, filepath.Join(repo, ".git", "index"))) ||
		!bytes.Equal(unstaged, readAcquisitionFile(t, "go.mod")) {
		t.Fatal("acquisition or review modified Git inputs")
	}
}

func TestVersionAcquisitionPartial(t *testing.T) {
	repo := testRepository(t)
	t.Setenv("GOPRIVATE", "example.org/private")
	stageManifests(t, map[string]string{"go.mod": `module example.org/project
require (
	example.org/MissingTime v1.0.0
	example.org/invalid v1.0.0
	example.org/future v1.0.0
	example.org/mismatch v1.0.0
	example.org/redirect v1.0.0
	example.org/private/key v1.0.0
	example.org/unauthorized v1.0.0
)
`})
	replies := map[string]string{
		"!missing!time": `{"Version":"v1.0.0"}`,
		"invalid":       `{"Version":"v1.0.0","Time":null}`,
		"future":        `{"Version":"v1.0.0","Time":"2026-12-12T00:00:00Z"}`,
		"mismatch":      `{"Version":"v1.1.0"}`,
	}
	transport := goRoundTripper(func(request *http.Request) (*http.Response, error) {
		if request.URL.Host != "proxy.golang.org" || request.URL.Scheme != "https" {
			t.Fatalf("unexpected destination: %s", request.URL)
		}
		for name, reply := range replies {
			if request.URL.Path == "/example.org/"+name+"/@v/v1.0.0.info" {
				return goTestResponse(http.StatusOK, reply), nil
			}
		}
		if request.URL.Path == "/example.org/redirect/@v/v1.0.0.info" {
			response := goTestResponse(http.StatusFound, "")
			response.Header.Set("Location", "https://other.example/forbidden")
			return response, nil
		}
		t.Fatalf("unexpected request: %s", request.URL)
		return nil, nil
	})
	output := filepath.Join(t.TempDir(), "version.json")
	args := []string{"--staged", "--out", output}
	for _, name := range []string{"MissingTime", "invalid", "future", "mismatch", "redirect", "private/key"} {
		args = append(args, "--allow-module", "example.org/"+name)
	}
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	var diagnostics bytes.Buffer
	if status := runVersionAcquisition(context.Background(), args, &diagnostics, now, transport); status != 1 {
		t.Fatalf("acquisition status = %d, want 1: %s", status, &diagnostics)
	}
	for _, reason := range []string{"version_created_at_invalid", "version_created_at_future", "does not match requested version", "HTTP 302", "GOPRIVATE", "module not authorized"} {
		if !strings.Contains(diagnostics.String(), reason) {
			t.Errorf("missing %s in acquisition diagnostics: %s", reason, &diagnostics)
		}
	}

	var reported bytes.Buffer
	args = []string{"review", "--staged", "--version-evidence", output, "--evidence", filepath.Join(repo, "missing"), "--format", "json"}
	if status := Run(context.Background(), args, &reported, io.Discard, now.AddDate(0, 0, 2)); status != 3 {
		t.Fatalf("review status = %d, want 3: %s", status, &reported)
	}
	var report review.Report
	if err := json.Unmarshal(reported.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	wantReasons := map[string]string{
		"example.org/MissingTime": "version_created_at_missing",
		"example.org/invalid":     "version_created_at_invalid",
		"example.org/future":      "version_created_at_future",
	}
	for _, change := range report.Changes {
		if change.After == "" {
			continue
		}
		want, observed := wantReasons[change.Module]
		if !observed {
			want = "target_version_evidence_missing"
		}
		metadata := change.VersionMetadata
		if metadata.Reason != want || metadata.VersionAge != nil || (metadata.VersionObservation != nil) != observed {
			t.Errorf("version metadata for %s: %+v, want no age and reason %s", change.Module, metadata, want)
		}
		delete(wantReasons, change.Module)
	}
	if len(wantReasons) != 0 {
		t.Fatalf("missing observations: %v", wantReasons)
	}
}

func TestVersionAcquisitionRejectsWorktreeOutput(t *testing.T) {
	repo := testRepository(t)
	var diagnostics bytes.Buffer
	args := []string{"--staged", "--out", filepath.Join(repo, "version.json"), "--allow-module", "example.org/lib"}
	transport := goRoundTripper(func(request *http.Request) (*http.Response, error) {
		t.Fatalf("protected output caused request: %s", request.URL)
		return nil, nil
	})
	if status := runVersionAcquisition(context.Background(), args, &diagnostics, time.Now(), transport); status != 1 {
		t.Fatalf("status = %d, want 1: %s", status, &diagnostics)
	}
}
