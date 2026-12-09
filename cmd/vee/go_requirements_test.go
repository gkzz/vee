package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReviewGoRequirements(t *testing.T) {
	fixtures := make(map[string]string)
	for _, version := range []string{"v0.17.0", "v0.43.0"} {
		data, err := os.ReadFile(filepath.Join("testdata", "go-requirements", version+".mod"))
		if err != nil {
			t.Fatal(err)
		}
		fixtures[version] = string(data)
	}
	repo := testRepository(t)
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	const module = "golang.org/x/mod"
	manifest := func(goVersion, version string) []byte {
		return []byte("module example.org/project\n\ngo " + goVersion + "\n\nrequire " + module + " " + version + "\n")
	}
	writeFile(t, "go.mod", manifest("1.23.0", "v0.17.0"))
	testGit(t, "add", "go.mod")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "upstream baseline")
	writeFile(t, "go.mod", manifest("1.25.0", "v0.43.0"))
	testGit(t, "add", "go.mod")
	writeFile(t, "go.mod", manifest("1.27.0", "v0.43.0"))
	var modules []map[string]any
	for _, version := range []string{"v0.17.0", "v0.43.0"} {
		modules = append(modules, map[string]any{
			"module": module, "version": version, "go_mod": fixtures[version],
			"source": "https://raw.githubusercontent.com/golang/mod/" + version + "/go.mod", "acquired_at": now.AddDate(0, -2, 0),
		})
	}
	goFile := filepath.Join(repo, "go-evidence.json")
	input, err := json.Marshal(map[string]any{"schema": 1, "modules": modules})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, goFile, input)
	vulnFile := filepath.Join(repo, "vuln-evidence.json")
	evidenceData, err := json.Marshal(evidence{
		Schema: 1,
		provenance: provenance{
			Source: "fixture", Dataset: "fixture", GeneratedAt: now, DatasetUpdatedAt: &now, ProviderVersion: "1",
		},
		Targets: []observation{
			{Module: module, Version: "v0.17.0", Findings: []finding{{ID: "EXAMPLE-1"}}},
			{Module: module, Version: "v0.43.0", Findings: []finding{}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, vulnFile, evidenceData)

	testReview := func(vulnInput, goInput, format string, wantStatus int) string {
		t.Helper()
		args := []string{"review", "--staged", "--evidence", vulnInput, "--go-evidence", goInput, "--format", format}
		var out, diagnostics bytes.Buffer
		if status := run(context.Background(), args, &out, &diagnostics, now); status != wantStatus {
			t.Fatalf("status = %d, want %d: %s %s", status, wantStatus, &out, &diagnostics)
		}
		return out.String()
	}
	assertReport := func(output string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(output, want) {
				t.Errorf("report missing %q: %s", want, output)
			}
		}
	}
	indexBefore, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("GOSUMDB", "off")
	missing := filepath.Join(repo, "missing")
	assertReport(testReview(missing, goFile, "json", 3),
		"evidence_unavailable", "REVIEW REQUIRED", "project_go_too_low", "go_requirement_increased", "1.25.0", "1.26.0", "sha256:")
	assertReport(testReview(vulnFile, goFile, "text", 0),
		"No longer reported \"EXAMPLE-1\"", "Upstream Go requirement 1.18 → 1.26.0", "Project Go requirement 1.25.0", "Go compatibility REVIEW REQUIRED")
	assertReport(testReview(vulnFile, missing, "json", 0), "go_evidence_unavailable", "go_evidence_error", "EXAMPLE-1")
	assertReport(testReview(vulnFile, "", "text", 0), "Go compatibility UNKNOWN (target_go_evidence_missing)")
	current, err := os.ReadFile("go.mod")
	if err != nil || !bytes.Equal(current, manifest("1.27.0", "v0.43.0")) {
		t.Fatalf("review changed the worktree: %s, %v", current, err)
	}
	indexAfter, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
	if err != nil || !bytes.Equal(indexBefore, indexAfter) {
		t.Fatalf("review changed the index: %v", err)
	}
	writeFile(t, "go.mod", manifest("1.26.0", "v0.43.0"))
	testGit(t, "add", "go.mod")
	assertReport(testReview(vulnFile, goFile, "text", 0), "Go compatibility PASS (project_go_meets_requirement)")
}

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
			item := change{Module: module, Before: "v1.0.0", After: "v1.1.0", GoRequirements: &goRequirementReview{Project: tt.project}}
			requirements := make(map[coordinate]goRequirement)
			if tt.before != "" {
				requirements[coordinate{module, item.Before}] = goRequirement{GoVersion: tt.before}
			}
			if tt.after != "" {
				requirements[coordinate{module, item.After}] = goRequirement{GoVersion: tt.after}
			}
			evaluateGoRequirements(&item, requirements, false)
			got := item.GoRequirements
			if got.Change != "go_requirement_"+tt.movement || got.Compatibility != tt.compatibility || got.Reason != tt.reason {
				t.Fatalf("Go check = %+v", got)
			}
		})
	}
}

func TestReviewGoRequirementsWithUnrelatedManifestCorrespondence(t *testing.T) {
	repo := testRepository(t)
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.23.0\n"))
	for _, dir := range []string{"old", "new"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, "old/go.mod", []byte("module example.org/old\n\ngo 1.23.0\n"))
	testGit(t, "add", "go.mod", "old/go.mod")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline manifests")
	writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.23.0\n\nrequire example.org/lib v1.0.0\n"))
	writeFile(t, "new/go.mod", []byte("module example.org/new\n\ngo 1.23.0\n\nrequire example.org/lib v1.0.0\n"))
	testGit(t, "rm", "old/go.mod")
	testGit(t, "add", "go.mod", "new/go.mod")

	goFile := filepath.Join(repo, "go-evidence.json")
	writeFile(t, goFile, []byte(`{"schema":1,"modules":[{"module":"example.org/lib","version":"v1.0.0","go_mod":"module example.org/lib\n\ngo 1.25.0\n","source":"fixture","acquired_at":"2026-12-08T00:00:00Z"}]}`))
	vulnFile := filepath.Join(repo, "vuln-evidence.json")
	writeFile(t, vulnFile, []byte(`{"schema":1,"source":"fixture","provider_version":"1","dataset":"fixture","dataset_updated_at":"2026-12-08T00:00:00Z","generated_at":"2026-12-08T00:00:00Z","targets":[{"module":"example.org/lib","version":"v1.0.0","findings":[]}]}`))
	result, status, err := review(context.Background(), vulnFile, goFile, now)
	if err != nil || status != 3 || result.Decision != "BLOCK" || len(result.Reasons) != 1 ||
		result.Reasons[0] != "unsupported_manifest_correspondence" || len(result.Changes) != 2 {
		t.Fatalf("review = %+v, %d, %v", result, status, err)
	}
	for _, item := range result.Changes {
		status, reason := "UNKNOWN", "unsupported_target"
		if item.Path == "go.mod" {
			status, reason = "REVIEW REQUIRED", "project_go_too_low"
		}
		if check := item.GoRequirements; check == nil || check.Compatibility != status || check.Reason != reason {
			t.Errorf("%s Go check = %+v, want %s (%s)", item.Path, check, status, reason)
		}
	}
}

func TestReadGoRequirementsUsesDependencyDirectives(t *testing.T) {
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	file := filepath.Join(t.TempDir(), "go-evidence.json")
	for _, tt := range []struct {
		name, directive string
		wantError       bool
	}{
		{"ignores main and unknown directives", "1.25.0", false},
		{"rejects a version that lax parsing would rewrite", "v1.25.0", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			raw := "module example.org/lib\n\ngo " + tt.directive + " // upstream minimum\n\n" +
				"replace example.org/local => ..\\local\nfutureDirective enabled\n"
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
			writeFile(t, file, input)
			requirements, err := readGoRequirements(file, now)
			if tt.wantError {
				if err == nil {
					t.Fatal("invalid version was accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := requirements[coordinate{"example.org/lib", "v1.0.0"}]
			if got.GoVersion != tt.directive || got.ModID != evidenceID([]byte(raw)) {
				t.Fatalf("Go observation = %+v", got)
			}
		})
	}
}
