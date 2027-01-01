package github

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

func TestEmptyCustomGuidanceIncludesRegexCheck(t *testing.T) {
	r := &report.Report{Complete: true, Replay: &report.ReplayScope{Enabled: []string{"gomod.requirements", "npm.dependencies", "mise.tools", "custom.regex"}, CustomNames: []string{"PRIVATE_NAME"}}, Custom: &report.CustomResults{}}
	note := ReviewLog(r, false, "")
	if !strings.Contains(note, "custom regex managers") || strings.Contains(note, "PRIVATE_NAME") {
		t.Errorf("unexpected empty guidance: %q", note)
	}
}

func TestReviewUsesSavedSnapshot(t *testing.T) {
	dir := t.TempDir()
	path, target := filepath.Join(dir, "report.json"), filepath.Join(dir, "summary")
	const empty = `{"schemaVersion":5,"scope":{"miseTaskTools":true,"miseMinVersion":false,"miseLock":"off"},"changes":[],"complete":true,"diagnostics":[]}`
	if err := os.WriteFile(path, []byte(empty), 0600); err != nil {
		t.Fatal(err)
	}
	saved := ReadSavedReport(path)
	log := ReviewLog(saved, false, "true")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := AppendDependencySummary(target, strings.NewReader("No dependency changes."), false, saved, "true"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{log, string(data)} {
		for _, want := range []string{"task tool checks are enabled", "minimum version checks are disabled", "Expected an update?"} {
			if !strings.Contains(text, want) {
				t.Errorf("missing %q in %q", want, text)
			}
		}
	}
}

func TestUnavailableReportLabelsReplay(t *testing.T) {
	for _, name := range []string{"missing", "empty", "invalid", "unsupported", "oversized"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "report.json")
			var input string
			switch name {
			case "invalid":
				input = "invalid"
			case "unsupported":
				input = `{"schemaVersion":99,"complete":true,"changes":[],"diagnostics":[]}`
			case "oversized":
				input = `{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}` + strings.Repeat(" ", 32<<20)
			}
			if name != "missing" {
				if err := os.WriteFile(path, []byte(input), 0600); err != nil {
					t.Fatal(err)
				}
			}
			const replay = "No dependency changes."
			saved := ReadSavedReport(path)
			if got := ReviewLog(saved, false, "true"); !strings.Contains(got, "Review context unavailable") || strings.Contains(got, "No changes") {
				t.Fatal(got)
			}
			got, err := DependencySummary(strings.NewReader(replay), false, saved, "true")
			before, _, found := strings.Cut(got, "    "+replay)
			if err != nil || !found || !strings.Contains(before, "Unverified replay") ||
				!strings.Contains(before, "diagnostics") || strings.Contains(got, "enabled checks") {
				t.Fatalf("summary %q, error %v", got, err)
			}
		})
	}
}

func TestDependencySummary(t *testing.T) {
	const update = "golang.org/x/mod v0.43.0 → v0.44.0"
	for _, failed := range []bool{true, false} {
		got, err := DependencySummary(strings.NewReader(update+"\r# heading"), failed, nil, "")
		if err != nil || !strings.Contains(got, "    "+update+"\n    # heading") ||
			!strings.Contains(got, "Unverified replay") || !strings.Contains(got, "diagnostics") {
			t.Fatalf("summary %q, error %v", got, err)
		}
	}
	got, err := DependencySummary(strings.NewReader(""), true, nil, "")
	if err != nil || !strings.Contains(got, "No report") {
		t.Fatal(got, err)
	}
}

func TestPnpmSummary(t *testing.T) {
	if got := PnpmSummary("private", true); strings.Contains(got, "private") || !strings.Contains(got, "Check the Git diff") {
		t.Fatal(got)
	}
	if got := PnpmSummary("- No changes.", false); !strings.Contains(got, "vee-pnpm-research") || !strings.Contains(got, "- No changes.") {
		t.Fatal(got)
	}
}

func TestEmptyReviewScope(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		want string
	}{
		{"complete", `{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}`, "No changes detected in the enabled checks"},
		{"incomplete", `{"schemaVersion":1,"complete":false,"changes":[],"diagnostics":[{"code":"gap","message":"private","packageFile":"go.mod"}]}`, "No changes confirmed"},
		{"unavailable", `{"schemaVersion":2,"complete":true,"changes":[],"diagnostics":[],"miseLock":{"path":".config/mise/mise.lock","status":"unavailable","updates":[]}}`, "Lock data was unavailable"},
		{"selected", `{"schemaVersion":4,"complete":true,"changes":[],"diagnostics":[],"miseLockDirs":["apps/web"],"misePairs":[]}`, "selected directories"},
		{"expanded", `{"schemaVersion":3,"complete":true,"changes":[],"diagnostics":[],"misePairs":[]}`, "Nested lockfiles"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := report.ReadJSON([]byte(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			got, err := DependencySummary(strings.NewReader(r.Text()), !r.Complete, &r, "")
			log := ReviewLog(&r, !r.Complete, "")
			if !strings.Contains(log, tc.want) || strings.Contains(log, "private") || strings.ContainsAny(log, "*`") {
				t.Errorf("unexpected plain text guidance: %q", log)
			}
			if err != nil || !strings.Contains(got, tc.want) || strings.Contains(got, "private") {
				t.Fatalf("summary %q, error %v", got, err)
			}
			if !r.Complete && strings.Contains(got, "enabled checks") {
				t.Fatal("incomplete review described as complete")
			}
		})
	}
}

func TestGroupedUpdatesAreNotEmpty(t *testing.T) {
	for _, r := range []report.Report{
		{Complete: true, MiseLock: &report.MiseLock{Updates: []report.ToolUpdate{{Name: "node"}}}},
		{Complete: true, MisePairs: []report.MisePair{{Updates: []report.PairUpdate{{Name: "node"}}}}},
	} {
		got, err := DependencySummary(strings.NewReader("1 tool update\n"), false, &r, "")
		if err != nil || strings.Contains(got, "No changes") || ReviewLog(&r, false, "") != "" {
			t.Fatalf("summary %q, error %v", got, err)
		}
	}
}

func TestEmptyReviewOmitsUnknownMinimumSetting(t *testing.T) {
	for _, setting := range []string{"", "yes"} {
		got := emptyReviewNote(&report.Report{SchemaVersion: 1, Complete: true}, false, setting)
		if !strings.Contains(got, "enabled checks") || strings.Contains(got, "minimum version") {
			t.Errorf("setting %q: %s", setting, got)
		}
	}
}

// Exercise the formatter directly. Public JSON cannot carry custom results yet.
func TestCustomOnlyReview(t *testing.T) {
	for _, tc := range []struct {
		name     string
		complete bool
	}{
		{"complete", true},
		{"incomplete", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := report.Report{Complete: tc.complete, Custom: &report.CustomResults{Changes: []report.CustomChange{
				{Path: "tools", Name: "runtime", Before: map[string]int{"1": 1}, After: map[string]int{"2": 1}},
			}}}
			summary, err := DependencySummary(strings.NewReader(r.Text()), !tc.complete, &r, "")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(summary, `custom manager "runtime" (regex)`) {
				t.Error("missing confirmed custom result")
			}
			log := ReviewLog(&r, !tc.complete, "")
			if tc.complete && log != "" {
				t.Errorf("unexpected guidance: %q", log)
			}
			for _, output := range []string{summary, log} {
				if strings.Contains(output, "No changes detected") || strings.Contains(output, "No changes confirmed") {
					t.Errorf("empty guidance contradicts custom result: %q", output)
				}
				if !tc.complete && !strings.Contains(output, "Comparison or replay needs attention") {
					t.Errorf("missing incomplete guidance: %q", output)
				}
			}
		})
	}
}

func TestEmptyCustomReview(t *testing.T) {
	for _, tc := range []struct {
		name        string
		complete    bool
		want, avoid []string
	}{
		{
			name: "complete", complete: true,
			want:  []string{"No changes detected"},
			avoid: []string{"No changes confirmed", "Comparison incomplete", "Comparison or replay needs attention"},
		},
		{
			name: "incomplete", complete: false,
			want:  []string{"Comparison incomplete", "No changes confirmed"},
			avoid: []string{"No changes detected", "No dependency changes", "changed requirement", "tool update", "custom manager result"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := report.Report{Complete: tc.complete, Custom: &report.CustomResults{}}
			if !tc.complete {
				r.Diagnostics = []report.Diagnostic{{PackageFile: "tools", Code: "customManagerIncomplete", Message: "custom manager \"runtime\": input too large"}}
			}
			summary, err := DependencySummary(strings.NewReader(r.Text()), !tc.complete, &r, "")
			if err != nil {
				t.Fatal(err)
			}
			for name, output := range map[string]string{"log": ReviewLog(&r, !tc.complete, ""), "summary": summary} {
				for _, want := range tc.want {
					if !strings.Contains(output, want) {
						t.Errorf("missing %q in %s", want, name)
					}
				}
				for _, avoid := range tc.avoid {
					if strings.Contains(output, avoid) {
						t.Errorf("unexpected %q in %s", avoid, name)
					}
				}
			}
		})
	}
}

func TestV6ReaderSummaryScopeAndFindings(t *testing.T) {
	const defaults = "Enabled checks: Go requirements, npm dependencies and devDependencies, mise tool requests"
	for _, tc := range []struct {
		fixture  string
		want     []string
		avoid    []string
		logNote  string
		logAvoid []string
	}{
		{
			fixture: "complete/defaults",
			want:    []string{"No changes detected", "Go requirements", "npm", "mise tool requests", "minimum version checks are disabled", "excludes mise lockfiles"},
			avoid:   []string{"task tool checks are enabled", "selected directories"},
			logNote: defaults + ".",
		},
		{
			fixture: "complete/expanded-empty",
			want:    []string{"root `mise.lock`", "Nested lockfiles elsewhere are excluded"},
			logNote: defaults + ", mise lockfiles.",
		},
		{
			fixture: "complete/workflow-empty",
			want:    []string{"GitHub Actions steps", "No changes detected"},
			avoid:   []string{".github/workflows/ci.yml"},
			logNote: defaults + ", GitHub Actions steps.",
		},
		{
			fixture: "complete/image-empty",
			want:    []string{"Dockerfile base images", "No changes detected"},
			avoid:   []string{"stage \"build\"", "team/runtime"},
			logNote: defaults + ", Dockerfile base images.",
		},
		{
			fixture: "complete/workflow",
			want:    []string{"github-actions.step", ".github/workflows/ci.yml"},
			avoid:   []string{"No changes detected"},
		},
		{
			fixture: "complete/image",
			want:    []string{"dockerfile.base-image", "Dockerfile"},
			avoid:   []string{"No changes detected"},
		},
		{
			fixture: "complete/mixed",
			want:    []string{"1 tool update", "7 changed requirements"},
			avoid:   []string{"No changes detected"},
		},
		{
			fixture: "incomplete/mixed",
			want: []string{
				"Comparison or replay needs attention",
				"Comparison incomplete",
				`task "build:web" tool "example"  1.0.0 → 2.0.0`,
				`job "lint" action "example/actions/check"  v1 → v2`,
				`stage "build" image "team/runtime"  registry.example.org:5000/team/runtime:1@sha256:` + strings.Repeat("a", 64) +
					" → registry.example.org:5000/team/runtime:2@sha256:" + strings.Repeat("b", 64),
				"requested  1 → 2",
				"locked     1.1.0 → 2.0.0",
			},
			avoid:    []string{"No changes detected", "No changes confirmed", "changed requirement", "tool update"},
			logNote:  "Comparison or replay needs attention.",
			logAvoid: []string{"No changes detected", "No changes confirmed"},
		},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			path := filepath.Join("..", "..", "cli", "testdata", "v6", tc.fixture+".json")
			if public := ReadSavedReport(path); public != nil {
				t.Fatal("production reader accepted v6 before cutover")
			}
			saved := readSavedReport(path, report.ReadV6)
			if saved == nil || saved.SchemaVersion != 6 {
				t.Fatalf("v6 report not read: %#v", saved)
			}
			got, err := DependencySummary(strings.NewReader(saved.Text()), !saved.Complete, saved, "")
			if err != nil {
				t.Fatal(err)
			}
			log := ReviewLog(saved, !saved.Complete, "")
			if tc.logNote == "" {
				if log != "" {
					t.Errorf("expected empty review log, got %q", log)
				}
			} else if !strings.Contains(log, tc.logNote) {
				t.Errorf("review log missing %q: %s", tc.logNote, log)
			}
			for _, avoid := range tc.logAvoid {
				if strings.Contains(log, avoid) {
					t.Errorf("review log unexpectedly contains %q: %s", avoid, log)
				}
			}
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("summary missing %q: %s", want, got)
				}
			}
			for _, avoid := range tc.avoid {
				if strings.Contains(got, avoid) {
					t.Errorf("summary unexpectedly contains %q: %s", avoid, got)
				}
			}
			if tc.fixture == "complete/mixed" && strings.Count(got, "1 tool update") != 1 {
				t.Errorf("grouped update count was not preserved exactly once: %s", got)
			}
		})
	}
}

func TestV6EmptyFixedLockReportsUnavailableOnce(t *testing.T) {
	path := filepath.Join("..", "..", "cli", "testdata", "v6", "complete", "fixed.json")
	saved := readSavedReport(path, report.ReadV6)
	if saved == nil || saved.MiseLock == nil {
		t.Fatalf("v6 fixed lock report not read: %#v", saved)
	}
	saved.MiseLock.Status = "unavailable"
	saved.MiseLock.Updates = nil
	if got := ReviewLog(saved, false, ""); strings.Count(got, "Lock data was unavailable") != 1 || !strings.Contains(got, "Only .config/mise/mise.lock is in scope") {
		t.Fatalf("review log repeated or lost unavailable lock scope: %q", got)
	}
	got, err := DependencySummary(strings.NewReader(saved.Text()), false, saved, "")
	if err != nil || strings.Count(got, "Lock data was unavailable") != 1 || strings.Count(got, "Mise lock data unavailable.") != 1 {
		t.Fatalf("summary repeated or lost unavailable lock guidance: %q, error %v", got, err)
	}
}

func TestEmptyReviewReportsUnavailableLockDataOnce(t *testing.T) {
	r := &report.Report{Complete: true, MiseLock: &report.MiseLock{Status: "unavailable"}}
	for _, scope := range []*report.ReplayScope{nil, {Enabled: []string{"gomod.requirements", "npm.dependencies", "mise.tools", "mise.lockfile"}, LockMode: "fixed"}} {
		r.Replay = scope
		got := ReviewLog(r, false, "")
		if strings.Count(got, "Lock data was unavailable") != 1 || !strings.Contains(got, "devDependencies") {
			t.Error(got)
		}
	}
}

func TestTaskScopeSummary(t *testing.T) {
	const empty = `{"schemaVersion":5,"scope":{"miseTaskTools":true,"miseMinVersion":false,"miseLock":"off"},"changes":[],"complete":true,"diagnostics":[]}`
	const row = `{"manager":"mise","packageFile":"mise.toml","task":"test:install","depName":"node","before":null,"after":{"depType":"taskTools","value":"22"},"changeType":"added","versionChange":null}`
	changed := strings.Replace(empty, `"changes":[]`, `"changes":[`+row+`]`, 1)
	partial := strings.Replace(changed, `"complete":true,"diagnostics":[]`, `"complete":false,"diagnostics":[{"packageFile":"mise.toml","code":"miseTaskToolsUnsupported","message":"unsupported"}]`, 1)
	for _, input := range []string{empty, changed, partial} {
		r, err := report.ReadJSON([]byte(input))
		if err != nil {
			t.Fatal(err)
		}
		got, err := DependencySummary(strings.NewReader(r.Text()), !r.Complete, &r, "true")
		if err != nil || !strings.Contains(got, "task tools enabled") || strings.Contains(got, "minimum version checks are enabled") {
			t.Fatal(got, err)
		}
		if input == empty && (!strings.Contains(got, "minimum version checks are disabled") || !strings.Contains(got, "excludes mise lockfiles")) {
			t.Error(got)
		}
		if input != empty && (!strings.Contains(got, `"test:install"`) || strings.Contains(got, "No changes")) {
			t.Error(got)
		}
		if !r.Complete && !strings.Contains(got, "needs attention") {
			t.Error(got)
		}
	}
}

// Exercise the formatter directly until custom results can pass through v6 replay.
func TestMixedCustomReview(t *testing.T) {
	const image = `stage "build" image "team/runtime"`
	for _, tc := range []struct {
		fixture  string
		complete bool
		want     []string
	}{
		{fixture: "complete/image", complete: true, want: []string{image}},
		{
			fixture: "incomplete/mixed", complete: false,
			want: []string{
				image,
				`job "lint" action "example/actions/check"  v1 → v2`,
				`task "build:web" tool "example"  1.0.0 → 2.0.0`,
				"tools:example\n        requested  1 → 2\n        locked     1.1.0 → 2.0.0",
			},
		},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			path := filepath.Join("..", "..", "cli", "testdata", "v6", tc.fixture+".json")
			r := readSavedReport(path, report.ReadV6)
			if r == nil || r.Complete != tc.complete {
				t.Fatal("unexpected base report")
			}
			r.Custom = &report.CustomResults{Changes: []report.CustomChange{
				{Path: "tools", Name: "runtime", Before: map[string]int{"1": 2}, After: map[string]int{"2": 2}},
				{Path: "tools", Name: "alias", Before: map[string]int{"1": 2}, After: map[string]int{"2\n## PRIVATE": 2}},
			}}
			summary, err := DependencySummary(strings.NewReader(r.Text()), !tc.complete, r, "")
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if n := strings.Count(summary, want); n != 1 {
					t.Errorf("built-in finding %q occurred %d times, want 1", want, n)
				}
			}
			for _, want := range []string{
				"    tools\n      custom manager \"runtime\" (regex)\n        before: \"1\" × 2\n        after: \"2\" × 2",
				"    tools\n      custom manager \"alias\" (regex)\n        before: \"1\" × 2\n        after: \"2\\n## PRIVATE\" × 2",
			} {
				if strings.Count(summary, want) != 1 {
					t.Error("expected each escaped custom finding exactly once")
				}
			}
			log := ReviewLog(r, !tc.complete, "")
			if tc.complete {
				if log != "" || !strings.Contains(summary, "1 changed requirement, 2 custom manager results") {
					t.Error("expected separate totals and no review guidance")
				}
			} else {
				if !strings.Contains(log, "Comparison or replay needs attention.") || !strings.Contains(summary, "Comparison incomplete") {
					t.Error("missing incomplete review guidance")
				}
				for _, total := range []string{"changed requirement", "tool update", "custom manager result"} {
					if strings.Contains(summary, total) {
						t.Errorf("unexpected %q total", total)
					}
				}
			}
			if strings.Contains(log, "PRIVATE") || strings.Contains(summary, "\n## PRIVATE") {
				t.Error("custom value escaped the summary code block or entered review guidance")
			}
		})
	}
}

func TestSummaryPreservesCustomWarningOnce(t *testing.T) {
	const warning = "    warning: possible match loss\n"
	var replay strings.Builder
	r := report.Report{Custom: &report.CustomResults{}, Diagnostics: []report.Diagnostic{
		{PackageFile: "b/tools", Code: "customManagerIncomplete", Message: `custom manager "runtime": possible match loss`},
	}}
	for _, path := range []string{"a/tools", "b/tools", "c/tools"} {
		before := 1
		if path == "b/tools" {
			before = 2
		}
		r.Custom.Changes = append(r.Custom.Changes, report.CustomChange{Path: path, Name: "runtime", Before: map[string]int{"1": before}, After: map[string]int{"2": 1}})
		replay.WriteString(path + "\n  custom manager \"runtime\" (regex)\n    before: \"1\" × " + strconv.Itoa(before) + "\n    after: \"2\" × 1\n")
		if path == "b/tools" {
			replay.WriteString(warning)
		}
	}
	summary, err := DependencySummary(strings.NewReader(replay.String()), true, &r, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "    " + strings.ReplaceAll(strings.TrimSuffix(replay.String(), "\n"), "\n", "\n    ") + "\n"
	if !strings.HasSuffix(summary, want) || strings.Count(summary, "possible match loss") != 1 || strings.Contains(summary, "custom manager results") {
		t.Error("summary must preserve the literal replay and its single warning without totals")
	}
}

func TestSummaryDoesNotRenderUntrustedDiagnostic(t *testing.T) {
	r := report.Report{Custom: &report.CustomResults{Changes: []report.CustomChange{
		{Path: "tools", Name: "runtime", Before: map[string]int{"1": 2}, After: map[string]int{"2": 1}},
	}}, Diagnostics: []report.Diagnostic{
		{PackageFile: "tools", Code: "customManagerIncomplete", Message: `custom manager "runtime": PRIVATE_SOURCE_LINE`},
	}}
	summary, err := DependencySummary(strings.NewReader(r.Text()), true, &r, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, `custom manager "runtime"`) || strings.Contains(summary, "PRIVATE_SOURCE_LINE") || strings.Contains(summary, "possible match loss") {
		t.Error("invalid diagnostic affected the finding")
	}
}
