package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/review"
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
	vulnEvidence := evidence.Snapshot{
		Schema: 1,
		Provenance: evidence.Provenance{
			Source: "fixture", Dataset: "fixture", GeneratedAt: now, DatasetUpdatedAt: &now, ProviderVersion: "1",
		},
		Targets: []evidence.Observation{
			{Module: module, Version: "v0.17.0", Findings: []evidence.Finding{{ID: "EXAMPLE-1"}}},
			{Module: module, Version: "v0.43.0", Findings: []evidence.Finding{}},
		},
	}
	writeJSON(t, vulnFile, vulnEvidence)

	testReview := func(vulnInput, goInput, format string, wantStatus int) string {
		t.Helper()
		args := []string{"review", "--staged", "--evidence", vulnInput, "--go-evidence", goInput, "--format", format}
		var out, diagnostics bytes.Buffer
		if status := Run(context.Background(), args, &out, &diagnostics, now); status != wantStatus {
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
	type endpoint struct {
		Version    string    `json:"go_version"`
		Source     string    `json:"source"`
		AcquiredAt time.Time `json:"acquired_at"`
		ModID      string    `json:"mod_id"`
	}
	assertJSON := func(vulnInput, goInput string, status int, decision, vulnReason, project, movement, compatibility, reason string, wantGoCheck bool) {
		t.Helper()
		var got struct {
			Checklist       []review.ChecklistItem `json:"checklist"`
			Schema          int                    `json:"schema"`
			Decision        string                 `json:"decision"`
			GoEvidenceError string                 `json:"go_evidence_error"`
			Changes         []struct {
				Path       string             `json:"path"`
				Module     string             `json:"module"`
				Before     string             `json:"before"`
				After      string             `json:"after"`
				Reason     string             `json:"reason"`
				Introduced []evidence.Finding `json:"introduced"`
				Resolved   []evidence.Finding `json:"resolved"`
				Go         *struct {
					Before        json.RawMessage `json:"before"`
					After         json.RawMessage `json:"after"`
					Project       string          `json:"project"`
					Change        string          `json:"change"`
					Compatibility string          `json:"compatibility"`
					Reason        string          `json:"reason"`
				} `json:"go_requirements"`
			} `json:"changes"`
		}
		output := testReview(vulnInput, goInput, "json", status)
		if err := json.Unmarshal([]byte(output), &got); err != nil {
			t.Fatal(err)
		}
		if got.Schema != 1 || got.Decision != decision || len(got.Changes) != 1 ||
			(got.GoEvidenceError != "") != (reason == "go_evidence_unavailable") {
			t.Fatalf("unexpected report: %s", output)
		}
		var goChecks int
		for _, suggestion := range got.Checklist {
			if suggestion.Kind == "go_requirement" {
				goChecks++
			}
		}
		if goChecks > 1 || (goChecks == 1) != wantGoCheck {
			t.Fatalf("unexpected Go suggestions: %+v", got.Checklist)
		}
		item := got.Changes[0]
		if item.Path != "go.mod" || item.Module != module || item.Before != "v0.17.0" ||
			item.After != "v0.43.0" || item.Reason != vulnReason {
			t.Fatalf("unexpected change: %s", output)
		}
		check := item.Go
		if check == nil || check.Project != project || check.Change != movement ||
			check.Compatibility != compatibility || check.Reason != reason {
			t.Fatalf("unexpected Go check: %s", output)
		}
		for _, side := range []struct {
			observation        json.RawMessage
			release, directive string
		}{
			{check.Before, "v0.17.0", "1.18"},
			{check.After, "v0.43.0", "1.26.0"},
		} {
			if reason == "go_evidence_unavailable" {
				if side.observation != nil {
					t.Fatalf("unexpected endpoint: %s", output)
				}
				continue
			}
			want := endpoint{side.directive, "https://raw.githubusercontent.com/golang/mod/" + side.release + "/go.mod",
				now.AddDate(0, -2, 0), evidence.ID([]byte(fixtures[side.release]))}
			var observation endpoint
			if err := json.Unmarshal(side.observation, &observation); err != nil {
				t.Fatalf("decode endpoint for %s: %v", side.release, err)
			}
			if observation != want {
				t.Fatalf("endpoint for %s = %+v, want %+v", side.release, observation, want)
			}
		}
		if status == 0 && (len(item.Resolved) != 1 || item.Resolved[0].ID != "EXAMPLE-1") {
			t.Fatalf("unexpected resolved advisories: %s", output)
		}
		if status == 4 && (len(item.Introduced) != 1 || item.Introduced[0].ID != "EXAMPLE-2") {
			t.Fatalf("unexpected introduced advisories: %s", output)
		}
	}
	assertJSON(missing, goFile, 3, "BLOCK", "evidence_unavailable", "1.25.0",
		"go_requirement_increased", "REVIEW REQUIRED", "project_go_too_low", true)
	assertJSON(vulnFile, goFile, 0, "ALLOW", "no_new_advisory", "1.25.0",
		"go_requirement_increased", "REVIEW REQUIRED", "project_go_too_low", true)
	invalid := filepath.Join(repo, "invalid-go-evidence.json")
	writeFile(t, invalid, []byte(`{"schema":1,"modules":[{}]}`))
	assertJSON(vulnFile, invalid, 0, "ALLOW", "no_new_advisory", "1.25.0",
		"go_requirement_change_unknown", "UNKNOWN", "go_evidence_unavailable", false)
	assertJSON(vulnFile, missing, 0, "ALLOW", "no_new_advisory", "1.25.0",
		"go_requirement_change_unknown", "UNKNOWN", "go_evidence_unavailable", false)
	assertReport(testReview(vulnFile, goFile, "text", 0),
		"No longer reported \"EXAMPLE-1\"", "Upstream Go requirement 1.18 → 1.26.0", "Project Go requirement 1.25.0",
		"[REVIEW REQUIRED] Go requirement (advisory) (project_go_too_low)", "Advisory checks do not affect the decision.\nALLOW\n")
	assertReport(testReview(vulnFile, "", "text", 0), "[UNKNOWN] Go requirement (advisory) (target_go_evidence_missing)")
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
	assertReport(testReview(vulnFile, goFile, "text", 0), "[PASS] Go requirement (advisory) (project_go_meets_requirement)")
	vulnEvidence.Targets[1].Findings = []evidence.Finding{{ID: "EXAMPLE-2"}}
	writeJSON(t, vulnFile, vulnEvidence)
	assertJSON(vulnFile, goFile, 4, "BLOCK", "advisory_newly_reported", "1.26.0",
		"go_requirement_increased", "PASS", "project_go_meets_requirement", true)
}

func TestReviewGoRequirementsWithIndependentManifestChanges(t *testing.T) {
	repo := testRepository(t)
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.23.0\n"))
	for _, dir := range []string{"old", "new"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, "old/go.mod", []byte("module example.org/old\n\ngo 1.23.0\n\nrequire example.org/retired v1.0.0\n"))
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
	result, status, err := review.Run(context.Background(), vulnFile, goFile, "", "", "", now)
	if err != nil || status != 0 || result.Decision != "ALLOW" || len(result.Reasons) != 0 || len(result.Changes) != 3 {
		t.Fatalf("review = %+v, %d, %v", result, status, err)
	}
	for _, item := range result.Changes {
		status, reason := "REVIEW REQUIRED", "project_go_too_low"
		if item.Path == "old/go.mod" {
			status, reason = "NOT APPLICABLE", "requirement_removed"
			if item.Result != "PASS" || item.Before != "v1.0.0" || item.After != "" {
				t.Errorf("independent removal = %+v", item)
			}
		}
		if check := item.GoRequirements; check == nil || check.Compatibility != status || check.Reason != reason {
			t.Errorf("%s Go check = %+v, want %s (%s)", item.Path, check, status, reason)
		}
	}
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, data)
}

func TestReviewGoRequirementOwners(t *testing.T) {
	repo := testRepository(t)
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	const requirement = "require example.org/lib v1.0.0\n"
	tests := []struct {
		owner, project, before, after, compatibility, reason string
	}{
		{"older", "1.24.0", "", requirement, "REVIEW REQUIRED", "project_go_too_low"},
		{"current", "1.25.0", "", requirement, "PASS", "project_go_meets_requirement"},
		{"removed", "1.25.0", requirement, "", "NOT APPLICABLE", "requirement_removed"},
		{"missing-directive", "1.25.0", "", "require example.org/lib v1.1.0\n", "UNKNOWN", "target_go_directive_missing"},
		{"replacement", "1.25.0", "", requirement + "replace example.org/lib => ../lib\n", "UNKNOWN", "unsupported_target"},
	}
	for _, tt := range tests {
		if err := os.Mkdir(tt.owner, 0700); err != nil {
			t.Fatal(err)
		}
		path := tt.owner + "/go.mod"
		base := "module example.org/" + tt.owner + "\n\ngo " + tt.project + "\n\n"
		writeFile(t, path, []byte(base+tt.before))
		testGit(t, "add", path)
		writeFile(t, path, []byte(base+tt.after))
	}
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	for _, tt := range tests {
		testGit(t, "add", tt.owner+"/go.mod")
	}
	goFile := filepath.Join(repo, "go-evidence.json")
	writeFile(t, goFile, []byte(`{"schema":1,"modules":[{"module":"example.org/lib","version":"v1.0.0","go_mod":"module example.org/lib\n\ngo 1.25.0\n","source":"fixture","acquired_at":"2026-12-08T00:00:00Z"},{"module":"example.org/lib","version":"v1.1.0","go_mod":"module example.org/lib\n","source":"fixture","acquired_at":"2026-12-08T00:00:00Z"}]}`))
	vulnFile := filepath.Join(repo, "vuln-evidence.json")
	writeFile(t, vulnFile, []byte(`{"schema":1,"source":"fixture","provider_version":"1","dataset":"fixture","dataset_updated_at":"2026-12-08T00:00:00Z","generated_at":"2026-12-08T00:00:00Z","targets":[{"module":"example.org/lib","version":"v1.0.0","findings":[]},{"module":"example.org/lib","version":"v1.1.0","findings":[]}]}`))
	var out, diagnostics bytes.Buffer
	args := []string{"review", "--staged", "--evidence", vulnFile, "--go-evidence", goFile}
	status := Run(context.Background(), args, &out, &diagnostics, now)
	if status != 3 {
		t.Fatalf("status = %d, want 3: %s %s", status, &out, &diagnostics)
	}
	for _, want := range []string{
		"Upstream Go requirement Not applicable → 1.25.0 (go_requirement_change_not_applicable)",
		"Upstream Go requirement 1.25.0 → Not applicable (go_requirement_change_not_applicable)",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("report missing %q: %s", want, &out)
		}
	}
	out.Reset()
	diagnostics.Reset()
	if status := Run(context.Background(), append(args, "--format", "json"), &out, &diagnostics, now); status != 3 {
		t.Fatalf("JSON status = %d, want 3: %s %s", status, &out, &diagnostics)
	}
	var result struct {
		Changes []struct {
			Path   string `json:"path"`
			Module string `json:"module"`
			Go     *struct {
				Project       string          `json:"project"`
				Compatibility string          `json:"compatibility"`
				Reason        string          `json:"reason"`
				Change        string          `json:"change"`
				Before        json.RawMessage `json:"before"`
				After         json.RawMessage `json:"after"`
			} `json:"go_requirements"`
		} `json:"changes"`
	}

	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Changes) != len(tests) {
		t.Fatalf("got %d changes, want %d: %s", len(result.Changes), len(tests), &out)
	}
	for _, tt := range tests {
		path := tt.owner + "/go.mod"
		found := false
		for _, item := range result.Changes {
			if item.Path != path {
				continue
			}
			found = true
			check := item.Go
			if check == nil || item.Module != "example.org/lib" || check.Project != tt.project ||
				check.Compatibility != tt.compatibility || check.Reason != tt.reason {
				t.Fatalf("%s Go check = %+v", path, check)
			}
			if tt.owner == "replacement" {
				break
			}
			if check.Change != "go_requirement_change_not_applicable" ||
				(check.Before != nil) != (tt.before != "") || (check.After != nil) != (tt.after != "") {
				t.Fatalf("%s Go endpoints = before %s, after %s", path, check.Before, check.After)
			}
			if tt.owner == "missing-directive" {
				var observation map[string]json.RawMessage
				if err := json.Unmarshal(check.After, &observation); err != nil || observation == nil {
					t.Fatalf("%s expected an observation object: %s (%v)", path, check.After, err)
				}
				if _, exists := observation["go_version"]; exists {
					t.Errorf("%s unexpected go_version: %s", path, check.After)
				}
			}
			break
		}
		if !found {
			t.Errorf("missing change for %s", path)
		}
	}

}

func TestChecklistUnchangedGoRequirement(t *testing.T) {
	repo := testRepository(t)
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	goFile := filepath.Join(repo, "go-evidence.json")
	var modules []evidence.GoModRecord
	for _, v := range []string{"v1.0.0", "v1.1.0"} {
		modules = append(modules, evidence.GoModRecord{Module: "example.org/lib", Version: v, GoMod: "module example.org/lib\n\ngo 1.25.0\n", Source: "fixture", AcquiredAt: now})
	}
	writeJSON(t, goFile, map[string]any{"schema": 1, "modules": modules})
	vulnFile := filepath.Join(repo, "vuln.json")
	writeJSON(t, vulnFile, evidence.Snapshot{
		Schema: 1, Provenance: evidence.Provenance{Source: "fixture", Dataset: "fixture", GeneratedAt: now, DatasetUpdatedAt: &now, ProviderVersion: "1"},
		Targets: []evidence.Observation{
			{Module: "example.org/lib", Version: "v1.0.0", Findings: []evidence.Finding{}},
			{Module: "example.org/lib", Version: "v1.1.0", Findings: []evidence.Finding{}},
		},
	})
	for _, tc := range []struct {
		directive, reason string
		wantChecks        int
	}{
		{"go 1.25.0", "project_go_meets_requirement", 0},
		{"go 1.24.0", "project_go_too_low", 1},
		{"", "project_go_directive_missing", 0},
	} {
		writeFile(t, "go.mod", []byte("module example.org/project\n"+tc.directive+"\nrequire example.org/lib v1.1.0\n"))
		testGit(t, "add", "go.mod")
		var out bytes.Buffer
		args := []string{"review", "--staged", "--evidence", vulnFile, "--go-evidence", goFile, "--format", "json"}
		if code := Run(context.Background(), args, &out, &out, now); code != 0 {
			t.Fatalf("exit %d: %s", code, out.String())
		}
		var report review.Report
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if report.Decision != "ALLOW" || len(report.Changes) != 1 || report.Changes[0].GoRequirements == nil || report.Changes[0].GoRequirements.Change != "go_requirement_unchanged" || report.Changes[0].GoRequirements.Reason != tc.reason {
			t.Fatal(out.String())
		}
		checks := 0
		local := false
		for _, item := range report.Checklist {
			if item.Kind == "go_requirement" {
				checks++
			}
			if item.Kind == "supporting_gaps" && strings.Contains(item.Message, "staged go.mod") {
				local = true
			}
		}
		if checks != tc.wantChecks || local != (tc.directive == "") {
			t.Errorf("%+v: %+v", tc, report.Checklist)
		}
	}
}
